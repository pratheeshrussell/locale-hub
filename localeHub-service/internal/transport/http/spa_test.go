package httptransport

import (
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
)

func TestRegisterSPA(t *testing.T) {
	dir := t.TempDir()
	assetsDir := filepath.Join(dir, "assets")
	if err := os.MkdirAll(assetsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<html>SPA_INDEX</html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(assetsDir, "app.js"), []byte("console.log('ok')"), 0o644); err != nil {
		t.Fatal(err)
	}

	app := fiber.New()
	app.Get("/api/ping", func(c fiber.Ctx) error { return c.SendString("pong") })
	registerSPA(app, dir)

	// 1. Existing API route works normally
	resp, err := app.Test(httptest.NewRequest("GET", "/api/ping", nil))
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("expected 200 for /api/ping, got %d err=%v", resp.StatusCode, err)
	}

	// 2. Unknown /api route returns 404 JSON (never index.html)
	resp, err = app.Test(httptest.NewRequest("GET", "/api/does-not-exist", nil))
	if err != nil || resp.StatusCode != 404 {
		t.Fatalf("expected 404 for unknown /api route, got %d err=%v", resp.StatusCode, err)
	}

	// 3. Static asset under /assets/ gets immutable caching
	resp, err = app.Test(httptest.NewRequest("GET", "/assets/app.js", nil))
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("expected 200 for /assets/app.js, got %d err=%v", resp.StatusCode, err)
	}
	if !strings.Contains(resp.Header.Get("Cache-Control"), "immutable") {
		t.Fatalf("expected immutable Cache-Control on asset, got %q", resp.Header.Get("Cache-Control"))
	}

	// 4. Client-side Vue route falls back to index.html with no-cache
	resp, err = app.Test(httptest.NewRequest("GET", "/projects/banking/translations", nil))
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("expected 200 SPA fallback, got %d err=%v", resp.StatusCode, err)
	}
	body, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(body), "SPA_INDEX") || resp.Header.Get("Cache-Control") != "no-cache" {
		t.Fatalf("unexpected SPA fallback body=%q cc=%q", string(body), resp.Header.Get("Cache-Control"))
	}

	// 5. Path traversal attempt cannot escape staticDir
	resp, err = app.Test(httptest.NewRequest("GET", "/../../etc/passwd", nil))
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("expected safe SPA fallback on traversal, got %d err=%v", resp.StatusCode, err)
	}
	body, _ = io.ReadAll(resp.Body)
	if !strings.Contains(string(body), "SPA_INDEX") {
		t.Fatalf("traversal must not read outside staticDir, got %q", string(body))
	}
}
