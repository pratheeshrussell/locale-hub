package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"locale-hub/internal/config"
	"locale-hub/internal/repository"
	"locale-hub/internal/security"
	"locale-hub/internal/service"
	httptransport "locale-hub/internal/transport/http"
	"locale-hub/internal/transport/http/handler"
)

type testEnv struct {
	app        *fiber.App
	pool       *pgxpool.Pool
	releaseSvc *service.ReleaseService
}

func setupTestEnv(t *testing.T) *testEnv {
	t.Helper()

	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping PostgreSQL integration suite")
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		t.Fatalf("connect test db: %v", err)
	}
	t.Cleanup(func() { pool.Close() })

	// Reset schema cleanly and apply the real migration SQL from localeHub-migration.
	if _, err := pool.Exec(ctx, `DROP SCHEMA public CASCADE; CREATE SCHEMA public;`); err != nil {
		t.Fatalf("reset public schema: %v", err)
	}
	migPath := filepath.Join("..", "..", "localeHub-migration", "migrations", "000001_init.sql")
	sqlBytes, err := os.ReadFile(migPath)
	if err != nil {
		t.Fatalf("read migration %s: %v", migPath, err)
	}
	if _, err := pool.Exec(ctx, string(sqlBytes)); err != nil {
		t.Fatalf("apply migration: %v", err)
	}

	cfg := &config.Config{
		AppPort:              "8080",
		AppEnv:               "test",
		LogLevel:             "error",
		DatabaseURL:          dbURL,
		JWTSecret:            "test-jwt-secret-must-be-at-least-32-characters-long",
		JWTAccessTTL:         15 * time.Minute,
		RefreshTokenTTL:      24 * time.Hour,
		CookieSecure:         false,
		AdminCORSOrigins:     []string{"http://localhost:5173"},
		DeliveryCORSOrigins:  []string{"*"},
		MaxImportBytes:       5 * 1024 * 1024,
		MaxJSONDepth:         16,
		MaxImportKeys:        25000,
		RateLimitAuthMax:     0,
		RateLimitAdminMax:    0,
		RateLimitDeliveryMax: 0,
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	userRepo := repository.NewUserRepo()
	projectRepo := repository.NewProjectRepo()
	localeRepo := repository.NewLocaleRepo()
	translationRepo := repository.NewTranslationRepo()
	releaseRepo := repository.NewReleaseRepo()
	apiKeyRepo := repository.NewAPIKeyRepo()
	auditRepo := repository.NewAuditRepo()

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

	app := httptransport.NewApp(cfg, jwtMgr, httptransport.Handlers{
		System:       handler.NewSystemHandler(pool, "", []byte("openapi: 3.1.0\n")),
		Auth:         handler.NewAuthHandler(authSvc, false, logger),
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

	return &testEnv{app: app, pool: pool, releaseSvc: releaseSvc}
}

func (e *testEnv) req(t *testing.T, method, path string, body any, headers map[string]string) *http.Response {
	t.Helper()
	var reader io.Reader
	if body != nil {
		switch v := body.(type) {
		case string:
			reader = strings.NewReader(v)
		case []byte:
			reader = bytes.NewReader(v)
		default:
			b, err := json.Marshal(v)
			if err != nil {
				t.Fatalf("marshal body: %v", err)
			}
			reader = bytes.NewReader(b)
		}
	}
	r := httptest.NewRequest(method, path, reader)
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	resp, err := e.app.Test(r)
	if err != nil {
		t.Fatalf("app.Test %s %s: %v", method, path, err)
	}
	return resp
}

func decodeBody(t *testing.T, resp *http.Response, out any) string {
	t.Helper()
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response body: %v", err)
	}
	if out != nil && len(b) > 0 {
		if err := json.Unmarshal(b, out); err != nil {
			t.Fatalf("unmarshal response (%d): %v; raw=%s", resp.StatusCode, err, string(b))
		}
	}
	return string(b)
}

func TestAllFifteenLocaleHubScenarios(t *testing.T) {
	env := setupTestEnv(t)

	// Setup initial super_admin
	resp := env.req(t, "POST", "/api/admin/auth/setup", map[string]any{
		"email":    "admin@localehub.dev",
		"name":     "Super Admin",
		"password": "AdminPassword123!",
	}, nil)
	if resp.StatusCode != 201 {
		t.Fatalf("setup failed: status=%d body=%s", resp.StatusCode, decodeBody(t, resp, nil))
	}
	var adminAuth struct {
		AccessToken string `json:"accessToken"`
	}
	decodeBody(t, resp, &adminAuth)
	adminHeaders := map[string]string{"Authorization": "Bearer " + adminAuth.AccessToken}

	// =========================================================================
	// Scenario 1: Create a project and add languages
	// =========================================================================
	resp = env.req(t, "POST", "/api/admin/projects", map[string]any{
		"name":              "Banking Portal",
		"slug":              "banking",
		"description":       "Retail banking web app",
		"defaultLocale":     "en",
		"defaultLocaleName": "English",
		"isPublicDelivery":  true,
	}, adminHeaders)
	if resp.StatusCode != 201 {
		t.Fatalf("create project failed: %d %s", resp.StatusCode, decodeBody(t, resp, nil))
	}
	decodeBody(t, resp, nil)

	for _, lc := range []map[string]any{
		{"code": "ta", "displayName": "Tamil", "bcp47Tag": "ta-IN"},
		{"code": "de", "displayName": "German", "bcp47Tag": "de-DE"},
	} {
		resp = env.req(t, "POST", "/api/admin/projects/banking/locales", lc, adminHeaders)
		if resp.StatusCode != 201 {
			t.Fatalf("add locale failed: %d %s", resp.StatusCode, decodeBody(t, resp, nil))
		}
		decodeBody(t, resp, nil)
	}

	// =========================================================================
	// Scenario 2: Add and modify individual translation keys
	// =========================================================================
	resp = env.req(t, "POST", "/api/admin/projects/banking/keys", map[string]any{
		"key":         "common.save",
		"description": "Primary save button label",
		"values": map[string]any{
			"en": "Save",
			"ta": "சேமி",
		},
	}, adminHeaders)
	if resp.StatusCode != 201 {
		t.Fatalf("create key failed: %d %s", resp.StatusCode, decodeBody(t, resp, nil))
	}
	var saveKey struct {
		ID           string `json:"id"`
		Version      int    `json:"version"`
		Translations map[string]struct {
			Version int             `json:"version"`
			Value   json.RawMessage `json:"value"`
		} `json:"translations"`
	}
	decodeBody(t, resp, &saveKey)
	if saveKey.Translations["en"].Version != 1 {
		t.Fatalf("expected en translation version 1")
	}

	// Modify individual translation value
	resp = env.req(t, "PUT", "/api/admin/projects/banking/keys/"+saveKey.ID+"/translations/en", map[string]any{
		"value":           "Save changes",
		"expectedVersion": 1,
	}, adminHeaders)
	if resp.StatusCode != 200 {
		t.Fatalf("update translation failed: %d %s", resp.StatusCode, decodeBody(t, resp, nil))
	}
	var updatedEn struct {
		Version int `json:"version"`
	}
	decodeBody(t, resp, &updatedEn)
	if updatedEn.Version != 2 {
		t.Fatalf("expected version 2 after update, got %d", updatedEn.Version)
	}

	// =========================================================================
	// Scenario 12 (part 1): Verify drafts are NOT publicly accessible before publish
	// =========================================================================
	resp = env.req(t, "GET", "/api/v1/banking/latest/en.json", nil, nil)
	if resp.StatusCode != 404 {
		t.Fatalf("expected 404 for unpublished project draft, got %d", resp.StatusCode)
	}
	decodeBody(t, resp, nil)

	// =========================================================================
	// Scenario 3 & 4: Import JSON (preview + apply) & Reject malformed JSON
	// =========================================================================
	resp = env.req(t, "POST", "/api/admin/projects/banking/import/preview", map[string]any{
		"locale":  "en",
		"mode":    "merge",
		"content": `{"common":{"save":"Save", "broken":`,
	}, adminHeaders)
	if resp.StatusCode != 400 {
		t.Fatalf("expected 400 for malformed JSON import, got %d", resp.StatusCode)
	}
	decodeBody(t, resp, nil)

	// Duplicate keys must also be rejected
	resp = env.req(t, "POST", "/api/admin/projects/banking/import/apply", map[string]any{
		"locale":  "en",
		"mode":    "merge",
		"content": `{"common":{"dup":"A","dup":"B"}}`,
	}, adminHeaders)
	if resp.StatusCode != 400 {
		t.Fatalf("expected 400 for duplicate JSON keys, got %d", resp.StatusCode)
	}
	decodeBody(t, resp, nil)

	// Valid import preview containing existing modified key + new nested keys + array + explicit null
	importPayload := `{
		"common": {
			"save": "Save",
			"cancel": "Cancel",
			"nullable": null,
			"steps": ["One", "Two"]
		},
		"authentication": {
			"login": "Login",
			"logout": "Logout"
		}
	}`
	resp = env.req(t, "POST", "/api/admin/projects/banking/import/preview", map[string]any{
		"locale":  "en",
		"mode":    "merge",
		"content": importPayload,
	}, adminHeaders)
	if resp.StatusCode != 200 {
		t.Fatalf("import preview failed: %d %s", resp.StatusCode, decodeBody(t, resp, nil))
	}
	var preview struct {
		Added    []any `json:"added"`
		Modified []any `json:"modified"`
	}
	decodeBody(t, resp, &preview)
	if len(preview.Added) != 5 || len(preview.Modified) != 1 {
		t.Fatalf("expected 5 added and 1 modified, got added=%d modified=%d", len(preview.Added), len(preview.Modified))
	}

	// Apply import transactionally
	resp = env.req(t, "POST", "/api/admin/projects/banking/import/apply", map[string]any{
		"locale":  "en",
		"mode":    "merge",
		"content": importPayload,
	}, adminHeaders)
	if resp.StatusCode != 200 {
		t.Fatalf("import apply failed: %d %s", resp.StatusCode, decodeBody(t, resp, nil))
	}
	decodeBody(t, resp, nil)

	// =========================================================================
	// Scenario 5: Export valid nested JSON preserving nested objects, arrays, null
	// =========================================================================
	resp = env.req(t, "GET", "/api/admin/projects/banking/export/en.json", nil, adminHeaders)
	if resp.StatusCode != 200 {
		t.Fatalf("export failed: %d", resp.StatusCode)
	}
	var exported map[string]any
	decodeBody(t, resp, &exported)
	commonObj, ok := exported["common"].(map[string]any)
	if !ok || commonObj["save"] != "Save" || commonObj["cancel"] != "Cancel" {
		t.Fatalf("unexpected exported JSON: %+v", exported)
	}
	if _, hasNull := commonObj["nullable"]; !hasNull || commonObj["nullable"] != nil {
		t.Fatalf("expected explicit null preserved in export, got %+v", commonObj["nullable"])
	}

	// =========================================================================
	// Scenario 6: Publish release v1 (all locales snapshotted including unchanged 'de')
	// =========================================================================
	resp = env.req(t, "POST", "/api/admin/projects/banking/releases", map[string]any{
		"description": "Initial production release",
		"changelog":   "Added common and authentication strings",
	}, adminHeaders)
	if resp.StatusCode != 201 {
		t.Fatalf("publish v1 failed: %d %s", resp.StatusCode, decodeBody(t, resp, nil))
	}
	var relV1 struct {
		ID      string   `json:"id"`
		Version int      `json:"version"`
		Locales []string `json:"locales"`
	}
	decodeBody(t, resp, &relV1)
	if relV1.Version != 1 || len(relV1.Locales) != 3 {
		t.Fatalf("unexpected v1 release: %+v", relV1)
	}

	// =========================================================================
	// Scenario 7: Verify release immutability at PostgreSQL engine level
	// =========================================================================
	_, err := env.pool.Exec(context.Background(), `UPDATE releases SET description = 'tampered' WHERE id = $1`, relV1.ID)
	if err == nil || !repository.IsRestrictViolation(err) {
		t.Fatalf("expected PostgreSQL restrict_violation preventing release UPDATE, got: %v", err)
	}
	_, err = env.pool.Exec(context.Background(), `UPDATE release_translations SET json_content = '{}' WHERE release_id = $1`, relV1.ID)
	if err == nil || !repository.IsRestrictViolation(err) {
		t.Fatalf("expected PostgreSQL restrict_violation preventing release_translations UPDATE, got: %v", err)
	}

	// =========================================================================
	// Scenario 10 & 11: Retrieve latest, version-specific, metadata + ETag/304
	// =========================================================================
	resp = env.req(t, "GET", "/api/v1/banking/latest.json", nil, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("GET latest.json failed: %d", resp.StatusCode)
	}
	metaETag := resp.Header.Get("ETag")
	if metaETag == "" || !strings.Contains(resp.Header.Get("Cache-Control"), "public") {
		t.Fatalf("missing ETag or public Cache-Control on latest.json: etag=%q cc=%q", metaETag, resp.Header.Get("Cache-Control"))
	}
	var meta struct {
		Project       string   `json:"project"`
		Version       int      `json:"version"`
		DefaultLocale string   `json:"defaultLocale"`
		Locales       []string `json:"locales"`
	}
	decodeBody(t, resp, &meta)
	if meta.Project != "banking" || meta.Version != 1 || meta.DefaultLocale != "en" || len(meta.Locales) != 3 {
		t.Fatalf("unexpected latest.json metadata: %+v", meta)
	}

	// Conditional 304 on latest.json
	resp = env.req(t, "GET", "/api/v1/banking/latest.json", nil, map[string]string{"If-None-Match": metaETag})
	if resp.StatusCode != 304 {
		t.Fatalf("expected 304 for matching ETag on latest.json, got %d", resp.StatusCode)
	}
	decodeBody(t, resp, nil)

	// Retrieve latest en.json & verify ETag + 304
	resp = env.req(t, "GET", "/api/v1/banking/latest/en.json", nil, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("GET latest/en.json failed: %d", resp.StatusCode)
	}
	enETag := resp.Header.Get("ETag")
	decodeBody(t, resp, nil)

	resp = env.req(t, "GET", "/api/v1/banking/latest/en.json", nil, map[string]string{"If-None-Match": enETag})
	if resp.StatusCode != 304 {
		t.Fatalf("expected 304 on latest/en.json, got %d", resp.StatusCode)
	}
	decodeBody(t, resp, nil)

	// Retrieve flattened JSON via ?format=flat (distinct ETag + 304 support)
	resp = env.req(t, "GET", "/api/v1/banking/latest/en.json?format=flat", nil, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("GET latest/en.json?format=flat failed: %d", resp.StatusCode)
	}
	flatETag := resp.Header.Get("ETag")
	if flatETag == "" || flatETag == enETag {
		t.Fatalf("expected distinct ETag for flat format: flat=%q nested=%q", flatETag, enETag)
	}
	var flatMap map[string]any
	decodeBody(t, resp, &flatMap)
	if flatMap["common.save"] != "Save" || flatMap["authentication.login"] != "Login" {
		t.Fatalf("expected dotted keys in flat delivery output, got %+v", flatMap)
	}
	resp = env.req(t, "GET", "/api/v1/banking/latest/en.json?format=flat", nil, map[string]string{"If-None-Match": flatETag})
	if resp.StatusCode != 304 {
		t.Fatalf("expected 304 on latest/en.json?format=flat, got %d", resp.StatusCode)
	}
	decodeBody(t, resp, nil)

	// Invalid format query parameter must return 400
	resp = env.req(t, "GET", "/api/v1/banking/latest/en.json?format=xml", nil, nil)
	if resp.StatusCode != 400 {
		t.Fatalf("expected 400 for invalid format query param, got %d", resp.StatusCode)
	}
	decodeBody(t, resp, nil)

	// Versioned release with ?format=flat must keep immutable caching
	resp = env.req(t, "GET", "/api/v1/banking/releases/1/en.json?format=flat", nil, nil)
	if resp.StatusCode != 200 || !strings.Contains(resp.Header.Get("Cache-Control"), "immutable") {
		t.Fatalf("expected 200 + immutable on releases/1/en.json?format=flat, got %d", resp.StatusCode)
	}
	decodeBody(t, resp, nil)

	// Retrieve unchanged locale 'de' from specific immutable version v1
	resp = env.req(t, "GET", "/api/v1/banking/releases/1/de.json", nil, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("GET releases/1/de.json failed: %d", resp.StatusCode)
	}
	if !strings.Contains(resp.Header.Get("Cache-Control"), "immutable") {
		t.Fatalf("expected immutable Cache-Control on versioned release, got %q", resp.Header.Get("Cache-Control"))
	}
	if body := decodeBody(t, resp, nil); body != "{}" {
		t.Fatalf("expected {} for empty unchanged locale de, got %q", body)
	}

	// =========================================================================
	// Scenario 12 (part 2): Modify draft after v1 -> public latest MUST still return v1
	// =========================================================================
	// Save key's en value was updated by import to "Save" (version is now 3). Look up key to get current version.
	resp = env.req(t, "GET", "/api/admin/projects/banking/keys?search=common.save", nil, adminHeaders)
	var keysList struct {
		Items []struct {
			ID           string `json:"id"`
			Key          string `json:"key"`
			Translations map[string]struct {
				Version int `json:"version"`
			} `json:"translations"`
		} `json:"items"`
	}
	decodeBody(t, resp, &keysList)
	curVer := keysList.Items[0].Translations["en"].Version

	resp = env.req(t, "PUT", "/api/admin/projects/banking/keys/"+saveKey.ID+"/translations/en", map[string]any{
		"value":           "DRAFT ONLY VALUE",
		"expectedVersion": curVer,
	}, adminHeaders)
	if resp.StatusCode != 200 {
		t.Fatalf("draft edit failed: %d %s", resp.StatusCode, decodeBody(t, resp, nil))
	}
	decodeBody(t, resp, nil)

	resp = env.req(t, "GET", "/api/v1/banking/latest/en.json", nil, nil)
	body := decodeBody(t, resp, nil)
	if strings.Contains(body, "DRAFT ONLY VALUE") {
		t.Fatalf("draft translation leaked to public delivery API: %s", body)
	}

	// =========================================================================
	// Scenario 8: Publish v2 and Compare v1 vs v2
	// =========================================================================
	resp = env.req(t, "POST", "/api/admin/projects/banking/releases", map[string]any{
		"description": "v2 broken copy",
	}, adminHeaders)
	if resp.StatusCode != 201 {
		t.Fatalf("publish v2 failed: %d", resp.StatusCode)
	}
	decodeBody(t, resp, nil)

	resp = env.req(t, "GET", "/api/admin/projects/banking/releases/compare?from=1&to=2&locale=en", nil, adminHeaders)
	if resp.StatusCode != 200 {
		t.Fatalf("compare v1 vs v2 failed: %d %s", resp.StatusCode, decodeBody(t, resp, nil))
	}
	var cmp struct {
		TotalModified int `json:"totalModified"`
	}
	decodeBody(t, resp, &cmp)
	if cmp.TotalModified != 1 {
		t.Fatalf("expected 1 modified key between v1 and v2, got %d", cmp.TotalModified)
	}

	// =========================================================================
	// Scenario 9: Restore v1 -> creates v3 (never mutates v1 or v2)
	// =========================================================================
	resp = env.req(t, "POST", "/api/admin/projects/banking/releases/1/restore", map[string]any{
		"description": "Rollback to v1",
		"syncDraft":   true,
	}, adminHeaders)
	if resp.StatusCode != 201 {
		t.Fatalf("restore v1 failed: %d %s", resp.StatusCode, decodeBody(t, resp, nil))
	}
	var relV3 struct {
		Version             int  `json:"version"`
		RestoredFromVersion *int `json:"restoredFromVersion"`
	}
	decodeBody(t, resp, &relV3)
	if relV3.Version != 3 || relV3.RestoredFromVersion == nil || *relV3.RestoredFromVersion != 1 {
		t.Fatalf("expected restored release v3 referencing v1, got %+v", relV3)
	}

	// Verify latest en.json now matches v1 ("Save"), while v2 still has "DRAFT ONLY VALUE"
	resp = env.req(t, "GET", "/api/v1/banking/latest/en.json", nil, nil)
	if b := decodeBody(t, resp, nil); !strings.Contains(b, `"save":"Save"`) {
		t.Fatalf("expected v3 latest to contain restored v1 value, got %s", b)
	}
	resp = env.req(t, "GET", "/api/v1/banking/releases/2/en.json", nil, nil)
	if b := decodeBody(t, resp, nil); !strings.Contains(b, "DRAFT ONLY VALUE") {
		t.Fatalf("expected historical v2 to remain untouched, got %s", b)
	}

	// =========================================================================
	// Scenario 13: Cross-project API key & RBAC isolation
	// =========================================================================
	// Create private project B (isPublicDelivery=false)
	resp = env.req(t, "POST", "/api/admin/projects", map[string]any{
		"name":             "Secret Admin Portal",
		"slug":             "secret-portal",
		"defaultLocale":    "en",
		"isPublicDelivery": false,
	}, adminHeaders)
	if resp.StatusCode != 201 {
		t.Fatalf("create project B failed: %d", resp.StatusCode)
	}
	decodeBody(t, resp, nil)

	resp = env.req(t, "POST", "/api/admin/projects/secret-portal/keys", map[string]any{
		"key":    "title",
		"values": map[string]any{"en": "Top Secret"},
	}, adminHeaders)
	decodeBody(t, resp, nil)
	resp = env.req(t, "POST", "/api/admin/projects/secret-portal/releases", map[string]any{"description": "v1"}, adminHeaders)
	decodeBody(t, resp, nil)

	// Without API key -> 401
	resp = env.req(t, "GET", "/api/v1/secret-portal/latest/en.json", nil, nil)
	if resp.StatusCode != 401 {
		t.Fatalf("expected 401 on private delivery without API key, got %d", resp.StatusCode)
	}
	decodeBody(t, resp, nil)

	// Create API key for Project A ("banking") and Project B ("secret-portal")
	resp = env.req(t, "POST", "/api/admin/projects/banking/api-keys", map[string]any{"name": "Banking Key"}, adminHeaders)
	var keyA struct{ Secret string `json:"secret"` }
	decodeBody(t, resp, &keyA)

	resp = env.req(t, "POST", "/api/admin/projects/secret-portal/api-keys", map[string]any{"name": "Secret Key"}, adminHeaders)
	var keyB struct{ Secret string `json:"secret"` }
	decodeBody(t, resp, &keyB)

	// Using Project A's key on Project B -> MUST return 403 Forbidden
	resp = env.req(t, "GET", "/api/v1/secret-portal/latest/en.json", nil, map[string]string{"X-API-Key": keyA.Secret})
	if resp.StatusCode != 403 {
		t.Fatalf("expected 403 when Project A API key accesses Project B, got %d", resp.StatusCode)
	}
	decodeBody(t, resp, nil)

	// Using Project B's key on Project B -> 200 OK with private Cache-Control
	resp = env.req(t, "GET", "/api/v1/secret-portal/latest/en.json", nil, map[string]string{"X-API-Key": keyB.Secret})
	if resp.StatusCode != 200 || !strings.Contains(resp.Header.Get("Cache-Control"), "private") {
		t.Fatalf("expected 200 + private Cache-Control with valid Project B key, got %d cc=%q", resp.StatusCode, resp.Header.Get("Cache-Control"))
	}
	decodeBody(t, resp, nil)

	// RBAC isolation: create regular user, grant membership ONLY to "banking", verify 403 on "secret-portal"
	resp = env.req(t, "POST", "/api/admin/users", map[string]any{
		"email":      "editor@localehub.dev",
		"name":       "Banking Editor",
		"password":   "EditorPass123!",
		"globalRole": "user",
	}, adminHeaders)
	decodeBody(t, resp, nil)
	resp = env.req(t, "POST", "/api/admin/projects/banking/members", map[string]any{
		"email": "editor@localehub.dev",
		"role":  "editor",
	}, adminHeaders)
	decodeBody(t, resp, nil)

	resp = env.req(t, "POST", "/api/admin/auth/login", map[string]any{
		"email":    "editor@localehub.dev",
		"password": "EditorPass123!",
	}, nil)
	var editorAuth struct{ AccessToken string `json:"accessToken"` }
	decodeBody(t, resp, &editorAuth)
	editorHeaders := map[string]string{"Authorization": "Bearer " + editorAuth.AccessToken}

	resp = env.req(t, "GET", "/api/admin/projects/secret-portal/keys", nil, editorHeaders)
	if resp.StatusCode != 403 {
		t.Fatalf("expected 403 when Banking editor accesses Secret Portal admin API, got %d", resp.StatusCode)
	}
	decodeBody(t, resp, nil)

	// =========================================================================
	// Scenario 14: Atomic publication rollback on mid-transaction failure
	// =========================================================================
	env.releaseSvc.BeforeCommitHook = func(ctx context.Context, tx pgx.Tx) error {
		return errors.New("simulated failure before commit")
	}
	resp = env.req(t, "POST", "/api/admin/projects/banking/releases", map[string]any{"description": "should rollback"}, adminHeaders)
	env.releaseSvc.BeforeCommitHook = nil
	if resp.StatusCode != 500 {
		t.Fatalf("expected 500 on injected publish failure, got %d", resp.StatusCode)
	}
	decodeBody(t, resp, nil)

	var relCount int
	if err := env.pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM releases r JOIN projects p ON p.id = r.project_id WHERE p.slug = 'banking'`).Scan(&relCount); err != nil {
		t.Fatalf("query release count: %v", err)
	}
	if relCount != 3 {
		t.Fatalf("expected release count to stay 3 after rolled-back publish, got %d", relCount)
	}

	// =========================================================================
	// Scenario 15: Concurrent translation edits must NOT silently overwrite
	// =========================================================================
	resp = env.req(t, "GET", "/api/admin/projects/banking/keys?search=common.save", nil, adminHeaders)
	decodeBody(t, resp, &keysList)
	concKeyID := keysList.Items[0].ID
	concVer := keysList.Items[0].Translations["en"].Version

	var wg sync.WaitGroup
	statuses := make([]int, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			val := "Concurrent Edit A"
			if idx == 1 {
				val = "Concurrent Edit B"
			}
			r := env.req(t, "PUT", "/api/admin/projects/banking/keys/"+concKeyID+"/translations/en", map[string]any{
				"value":           val,
				"expectedVersion": concVer,
			}, adminHeaders)
			statuses[idx] = r.StatusCode
			_ = r.Body.Close()
		}(i)
	}
	wg.Wait()

	okCount, conflictCount := 0, 0
	for _, st := range statuses {
		if st == 200 {
			okCount++
		} else if st == 409 {
			conflictCount++
		}
	}
	if okCount != 1 || conflictCount != 1 {
		t.Fatalf("expected exactly one 200 and one 409 on concurrent edits, got statuses=%v", statuses)
	}
}
