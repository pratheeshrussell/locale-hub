package httptransport

import (
	"log/slog"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/cors"
	"github.com/gofiber/fiber/v3/middleware/limiter"
	"github.com/gofiber/fiber/v3/middleware/recover"

	"locale-hub/internal/config"
	"locale-hub/internal/security"
	"locale-hub/internal/transport/http/middleware"
)

type Handlers struct {
	System       SystemController
	Auth         AuthController
	Users        UserController
	Projects     ProjectController
	Locales      LocaleController
	Translations TranslationController
	ImportExport ImportExportController
	Releases     ReleaseController
	APIKeys      APIKeyController
	Audits       AuditController
	Delivery     DeliveryController
}

type SystemController interface {
	Healthz(c fiber.Ctx) error
	Readyz(c fiber.Ctx) error
	OpenAPIYAML(c fiber.Ctx) error
	DocsHTML(c fiber.Ctx) error
}

type AuthController interface {
	SetupStatus(c fiber.Ctx) error
	Setup(c fiber.Ctx) error
	Login(c fiber.Ctx) error
	Refresh(c fiber.Ctx) error
	Logout(c fiber.Ctx) error
	Me(c fiber.Ctx) error
	ChangePassword(c fiber.Ctx) error
}

type UserController interface {
	List(c fiber.Ctx) error
	Create(c fiber.Ctx) error
	Update(c fiber.Ctx) error
	Delete(c fiber.Ctx) error
}

type ProjectController interface {
	List(c fiber.Ctx) error
	Create(c fiber.Ctx) error
	Get(c fiber.Ctx) error
	Update(c fiber.Ctx) error
	Delete(c fiber.Ctx) error
	ListMembers(c fiber.Ctx) error
	UpsertMember(c fiber.Ctx) error
	RemoveMember(c fiber.Ctx) error
}

type LocaleController interface {
	List(c fiber.Ctx) error
	Add(c fiber.Ctx) error
	Update(c fiber.Ctx) error
	Delete(c fiber.Ctx) error
}

type TranslationController interface {
	ListNamespaces(c fiber.Ctx) error
	ListKeys(c fiber.Ctx) error
	CreateKey(c fiber.Ctx) error
	UpdateKey(c fiber.Ctx) error
	DeleteKey(c fiber.Ctx) error
	UpsertTranslation(c fiber.Ctx) error
	DeleteTranslation(c fiber.Ctx) error
	BulkSave(c fiber.Ctx) error
}

type ImportExportController interface {
	PreviewImport(c fiber.Ctx) error
	ApplyImport(c fiber.Ctx) error
	SaveRawLocale(c fiber.Ctx) error
	ExportLocale(c fiber.Ctx) error
}

type ReleaseController interface {
	List(c fiber.Ctx) error
	PreviewPublish(c fiber.Ctx) error
	Publish(c fiber.Ctx) error
	Compare(c fiber.Ctx) error
	GetDetail(c fiber.Ctx) error
	GetLocaleSnapshot(c fiber.Ctx) error
	Restore(c fiber.Ctx) error
}

type APIKeyController interface {
	List(c fiber.Ctx) error
	Create(c fiber.Ctx) error
	Revoke(c fiber.Ctx) error
}

type AuditController interface {
	ListProject(c fiber.Ctx) error
	ListGlobal(c fiber.Ctx) error
}

type DeliveryController interface {
	GetLatestMetadata(c fiber.Ctx) error
	GetLatestTranslation(c fiber.Ctx) error
	GetVersionTranslation(c fiber.Ctx) error
}

// NewApp constructs and configures the Fiber v3 application with all routes and middlewares.
func NewApp(cfg *config.Config, jwtMgr *security.JWTManager, h Handlers, logger *slog.Logger) *fiber.App {
	bodyLimit := cfg.MaxImportBytes + 1024*1024
	if bodyLimit < 2*1024*1024 {
		bodyLimit = 2 * 1024 * 1024
	}

	app := fiber.New(fiber.Config{
		AppName:      "LocaleHub",
		BodyLimit:    bodyLimit,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	})

	app.Use(recover.New())
	app.Use(middleware.SecurityHeaders())
	app.Use(middleware.RequestLogger(logger))

	// System & Documentation
	app.Get("/healthz", h.System.Healthz)
	app.Get("/readyz", h.System.Readyz)
	app.Get("/api/openapi.yaml", h.System.OpenAPIYAML)
	app.Get("/api/docs", h.System.DocsHTML)

	// =========================================================================
	// Public / API-Key-Protected Translation Delivery API (/api/v1/*)
	// =========================================================================
	deliveryGroup := app.Group("/api/v1")
	deliveryGroup.Use(cors.New(cors.Config{
		AllowOrigins:     cfg.DeliveryCORSOrigins,
		AllowMethods:     []string{"GET", "HEAD", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Accept", "Content-Type", "If-None-Match", "If-Modified-Since", "X-API-Key", "Authorization"},
		ExposeHeaders:    []string{"ETag", "Last-Modified", "Cache-Control", "X-LocaleHub-Version"},
		AllowCredentials: false,
	}))
	if cfg.RateLimitDeliveryMax > 0 {
		deliveryGroup.Use(limiter.New(limiter.Config{
			Max:        cfg.RateLimitDeliveryMax,
			Expiration: time.Minute,
		}))
	}
	deliveryGroup.Get("/:project/latest.json", h.Delivery.GetLatestMetadata)
	deliveryGroup.Get("/:project/latest/:file", h.Delivery.GetLatestTranslation)
	deliveryGroup.Get("/:project/releases/:version/:file", h.Delivery.GetVersionTranslation)

	// =========================================================================
	// Administrative API (/api/admin/*)
	// =========================================================================
	adminGroup := app.Group("/api/admin")
	adminGroup.Use(cors.New(cors.Config{
		AllowOrigins:     cfg.AdminCORSOrigins,
		AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Accept", "Content-Type", "Authorization"},
		AllowCredentials: true,
	}))

	// Unauthenticated Auth Routes (stricter rate limit)
	authPublic := adminGroup.Group("/auth")
	if cfg.RateLimitAuthMax > 0 {
		authPublic.Use(limiter.New(limiter.Config{
			Max:        cfg.RateLimitAuthMax,
			Expiration: time.Minute,
			Next: func(c fiber.Ctx) bool {
				return c.Path() == "/api/admin/auth/setup-status" || c.Path() == "/api/admin/auth/refresh"
			},
		}))
	}
	authPublic.Get("/setup-status", h.Auth.SetupStatus)
	authPublic.Post("/setup", h.Auth.Setup)
	authPublic.Post("/login", h.Auth.Login)
	authPublic.Post("/refresh", h.Auth.Refresh)
	authPublic.Post("/logout", h.Auth.Logout)

	// Protected Admin Routes
	protected := adminGroup.Group("", middleware.RequireJWT(jwtMgr))
	if cfg.RateLimitAdminMax > 0 {
		protected.Use(limiter.New(limiter.Config{
			Max:        cfg.RateLimitAdminMax,
			Expiration: time.Minute,
		}))
	}

	// Self
	protected.Get("/auth/me", h.Auth.Me)
	protected.Patch("/auth/me/password", h.Auth.ChangePassword)

	// Global User Management (super_admin) & Global Audit Logs
	protected.Get("/users", h.Users.List)
	protected.Post("/users", h.Users.Create)
	protected.Patch("/users/:userId", h.Users.Update)
	protected.Delete("/users/:userId", h.Users.Delete)
	protected.Get("/audit-logs", h.Audits.ListGlobal)

	// Projects
	protected.Get("/projects", h.Projects.List)
	protected.Post("/projects", h.Projects.Create)
	protected.Get("/projects/:slug", h.Projects.Get)
	protected.Patch("/projects/:slug", h.Projects.Update)
	protected.Delete("/projects/:slug", h.Projects.Delete)

	// Project Members
	protected.Get("/projects/:slug/members", h.Projects.ListMembers)
	protected.Post("/projects/:slug/members", h.Projects.UpsertMember)
	protected.Delete("/projects/:slug/members/:userId", h.Projects.RemoveMember)

	// Project Locales
	protected.Get("/projects/:slug/locales", h.Locales.List)
	protected.Post("/projects/:slug/locales", h.Locales.Add)
	protected.Patch("/projects/:slug/locales/:code", h.Locales.Update)
	protected.Delete("/projects/:slug/locales/:code", h.Locales.Delete)

	// Translation Keys & Draft Values
	protected.Get("/projects/:slug/namespaces", h.Translations.ListNamespaces)
	protected.Get("/projects/:slug/keys", h.Translations.ListKeys)
	protected.Post("/projects/:slug/keys", h.Translations.CreateKey)
	protected.Patch("/projects/:slug/keys/:keyId", h.Translations.UpdateKey)
	protected.Delete("/projects/:slug/keys/:keyId", h.Translations.DeleteKey)
	protected.Put("/projects/:slug/keys/:keyId/translations/:locale", h.Translations.UpsertTranslation)
	protected.Delete("/projects/:slug/keys/:keyId/translations/:locale", h.Translations.DeleteTranslation)
	protected.Post("/projects/:slug/translations/bulk", h.Translations.BulkSave)

	// Import / Export & Raw JSON Editor
	protected.Post("/projects/:slug/import/preview", h.ImportExport.PreviewImport)
	protected.Post("/projects/:slug/import/apply", h.ImportExport.ApplyImport)
	protected.Put("/projects/:slug/raw/:locale", h.ImportExport.SaveRawLocale)
	protected.Get("/projects/:slug/export/:file", h.ImportExport.ExportLocale)

	// Releases & Versioning
	protected.Get("/projects/:slug/releases", h.Releases.List)
	protected.Get("/projects/:slug/releases/preview", h.Releases.PreviewPublish)
	protected.Get("/projects/:slug/releases/compare", h.Releases.Compare)
	protected.Post("/projects/:slug/releases", h.Releases.Publish)
	protected.Get("/projects/:slug/releases/:version", h.Releases.GetDetail)
	protected.Get("/projects/:slug/releases/:version/translations/:locale", h.Releases.GetLocaleSnapshot)
	protected.Post("/projects/:slug/releases/:version/restore", h.Releases.Restore)

	// Delivery API Keys & Project Audit Logs
	protected.Get("/projects/:slug/api-keys", h.APIKeys.List)
	protected.Post("/projects/:slug/api-keys", h.APIKeys.Create)
	protected.Delete("/projects/:slug/api-keys/:keyId", h.APIKeys.Revoke)
	protected.Get("/projects/:slug/audit-logs", h.Audits.ListProject)

	// Optional static SPA serving (enabled in single-image deployments via STATIC_DIR)
	if cfg.StaticDir != "" {
		registerSPA(app, cfg.StaticDir)
	}

	return app
}
