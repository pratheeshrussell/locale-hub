package handler

import (
	"context"
	"os"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5/pgxpool"
)

type SystemHandler struct {
	pool        *pgxpool.Pool
	openAPIYAML []byte
}

func NewSystemHandler(pool *pgxpool.Pool, openAPIPath string, fallbackYAML []byte) *SystemHandler {
	spec := fallbackYAML
	if openAPIPath != "" {
		if b, err := os.ReadFile(openAPIPath); err == nil && len(b) > 0 {
			spec = b
		}
	}
	return &SystemHandler{pool: pool, openAPIYAML: spec}
}

func (h *SystemHandler) Healthz(c fiber.Ctx) error {
	return c.JSON(fiber.Map{"status": "ok"})
}

func (h *SystemHandler) Readyz(c fiber.Ctx) error {
	ctx, cancel := context.WithTimeout(c.Context(), 2*time.Second)
	defer cancel()
	if err := h.pool.Ping(ctx); err != nil {
		return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{
			"status": "unavailable",
			"error":  "database unreachable",
		})
	}
	return c.JSON(fiber.Map{"status": "ready"})
}

func (h *SystemHandler) OpenAPIYAML(c fiber.Ctx) error {
	c.Set("Content-Type", "application/yaml; charset=utf-8")
	c.Set("Cache-Control", "public, max-age=300")
	return c.Send(h.openAPIYAML)
}

func (h *SystemHandler) DocsHTML(c fiber.Ctx) error {
	c.Set("Content-Type", "text/html; charset=utf-8")
	return c.SendString(`<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>LocaleHub API Documentation</title>
  <link rel="stylesheet" href="https://cdn.jsdelivr.net/npm/swagger-ui-dist@5/swagger-ui.css" />
  <style>
    body { margin: 0; background: #fafafa; }
    .swagger-ui .topbar { display: none; }
  </style>
</head>
<body>
  <div id="swagger-ui"></div>
  <script src="https://cdn.jsdelivr.net/npm/swagger-ui-dist@5/swagger-ui-bundle.js"></script>
  <script>
    window.onload = function () {
      SwaggerUIBundle({
        url: '/api/openapi.yaml',
        dom_id: '#swagger-ui',
        deepLinking: true,
        displayRequestDuration: true,
        filter: true,
        tryItOutEnabled: true
      });
    };
  </script>
</body>
</html>`)
}
