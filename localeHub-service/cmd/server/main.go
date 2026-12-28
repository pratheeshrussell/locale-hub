package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"locale-hub/internal/config"
	"locale-hub/internal/database"
	"locale-hub/internal/repository"
	"locale-hub/internal/security"
	"locale-hub/internal/service"
	httptransport "locale-hub/internal/transport/http"
	"locale-hub/internal/transport/http/handler"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("invalid configuration", "error", err)
		os.Exit(1)
	}

	level := slog.LevelInfo
	switch cfg.LogLevel {
	case "debug":
		level = slog.LevelDebug
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level}))

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := database.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("failed to connect to PostgreSQL", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	// Repositories
	userRepo := repository.NewUserRepo()
	projectRepo := repository.NewProjectRepo()
	localeRepo := repository.NewLocaleRepo()
	translationRepo := repository.NewTranslationRepo()
	releaseRepo := repository.NewReleaseRepo()
	apiKeyRepo := repository.NewAPIKeyRepo()
	auditRepo := repository.NewAuditRepo()

	// Security & Services
	jwtMgr := security.NewJWTManager(cfg.JWTSecret, cfg.JWTAccessTTL)
	authSvc := service.NewAuthService(pool, userRepo, auditRepo, jwtMgr, cfg.RefreshTokenTTL)
	userSvc := service.NewUserService(pool, userRepo, auditRepo)
	projectSvc := service.NewProjectService(pool, projectRepo, localeRepo, userRepo, auditRepo)
	localeSvc := service.NewLocaleService(pool, projectSvc, projectRepo, localeRepo, auditRepo)
	translationSvc := service.NewTranslationService(pool, projectSvc, localeRepo, translationRepo, auditRepo, cfg.MaxJSONDepth)
	importExportSvc := service.NewImportExportService(pool, projectSvc, localeRepo, translationRepo, releaseRepo, auditRepo, cfg.MaxImportBytes, cfg.MaxJSONDepth, cfg.MaxImportKeys)
	releaseSvc := service.NewReleaseService(pool, projectSvc, projectRepo, localeRepo, translationRepo, releaseRepo, auditRepo, cfg.MaxJSONDepth)
	apiKeySvc := service.NewAPIKeyService(pool, projectSvc, apiKeyRepo, auditRepo)
	deliverySvc := service.NewDeliveryService(pool, projectRepo, releaseRepo, apiKeySvc)
	auditSvc := service.NewAuditService(pool, projectSvc, auditRepo)

	if created, err := authSvc.BootstrapAdminIfConfigured(ctx, cfg.BootstrapAdminEmail, cfg.BootstrapAdminName, cfg.BootstrapAdminPassword); err != nil {
		logger.Error("bootstrap admin failed", "error", err)
		os.Exit(1)
	} else if created {
		logger.Info("bootstrapped initial super_admin user", "email", cfg.BootstrapAdminEmail)
	}

	openAPIPath := os.Getenv("OPENAPI_SPEC_PATH")
	if openAPIPath == "" {
		openAPIPath = "./docs/openapi.yaml"
	}

	app := httptransport.NewApp(cfg, jwtMgr, httptransport.Handlers{
		System:       handler.NewSystemHandler(pool, openAPIPath, []byte("openapi: 3.1.0\ninfo:\n  title: LocaleHub API\n  version: 1.0.0\n")),
		Auth:         handler.NewAuthHandler(authSvc, cfg.CookieSecure, logger),
		Users:        handler.NewUserHandler(userSvc, logger),
		Projects:     handler.NewProjectHandler(projectSvc, logger),
		Locales:      handler.NewLocaleHandler(localeSvc, logger),
		Translations: handler.NewTranslationHandler(translationSvc, logger),
		ImportExport: handler.NewImportExportHandler(importExportSvc, cfg.MaxImportBytes, logger),
		Releases:     handler.NewReleaseHandler(releaseSvc, logger),
		APIKeys:      handler.NewAPIKeyHandler(apiKeySvc, logger),
		Audits:       handler.NewAuditHandler(auditSvc, logger),
		Delivery:     handler.NewDeliveryHandler(deliverySvc, logger),
	}, logger)

	go func() {
		<-ctx.Done()
		logger.Info("shutting down HTTP server")
		shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := app.ShutdownWithContext(shutCtx); err != nil {
			logger.Error("graceful shutdown error", "error", err)
		}
	}()

	addr := ":" + cfg.AppPort
	logger.Info("LocaleHub server listening", "addr", addr, "env", cfg.AppEnv)
	if err := app.Listen(addr); err != nil {
		logger.Error("server stopped with error", "error", err)
		os.Exit(1)
	}
}
