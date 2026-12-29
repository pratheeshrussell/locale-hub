package httptransport

import (
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/gofiber/fiber/v3"
)

// registerSPA serves built frontend assets from staticDir and falls back to index.html
// for client-side Vue Router paths. Requests under /api, /healthz, or /readyz are never intercepted.
func registerSPA(app *fiber.App, staticDir string) {
	absRoot, err := filepath.Abs(staticDir)
	if err != nil {
		return
	}
	info, err := os.Stat(absRoot)
	if err != nil || !info.IsDir() {
		return
	}
	indexPath := filepath.Join(absRoot, "index.html")
	if _, err := os.Stat(indexPath); err != nil {
		return
	}

	rootPrefix := absRoot + string(filepath.Separator)

	app.Get("/*", func(c fiber.Ctx) error {
		reqPath := c.Path()
		if reqPath == "/api" || strings.HasPrefix(reqPath, "/api/") || reqPath == "/healthz" || reqPath == "/readyz" {
			return c.Status(fiber.StatusNotFound).JSON(ErrorResponse{
				Error: "resource not found",
				Code:  "not_found",
			})
		}

		// Clean URL path (prevents traversal like /../../etc/passwd)
		cleanRel := strings.TrimPrefix(path.Clean("/"+reqPath), "/")
		if cleanRel != "" {
			candidate := filepath.Join(absRoot, filepath.FromSlash(cleanRel))
			if strings.HasPrefix(candidate, rootPrefix) {
				if st, err := os.Stat(candidate); err == nil && !st.IsDir() {
					if strings.HasPrefix(cleanRel, "assets/") {
						c.Set("Cache-Control", "public, max-age=31536000, immutable")
					} else {
						c.Set("Cache-Control", "public, max-age=300")
					}
					return c.SendFile(candidate)
				}
			}
		}

		// SPA fallback for client-side routes
		c.Set("Cache-Control", "no-cache")
		return c.SendFile(indexPath)
	})
}
