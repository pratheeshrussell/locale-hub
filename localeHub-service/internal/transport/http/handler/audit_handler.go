package handler

import (
	"log/slog"
	"strconv"

	"github.com/gofiber/fiber/v3"

	"locale-hub/internal/service"
	httptransport "locale-hub/internal/transport/http"
	"locale-hub/internal/transport/http/middleware"
)

type AuditHandler struct {
	audits *service.AuditService
	logger *slog.Logger
}

func NewAuditHandler(audits *service.AuditService, logger *slog.Logger) *AuditHandler {
	return &AuditHandler{audits: audits, logger: logger}
}

func (h *AuditHandler) ListProject(c fiber.Ctx) error {
	actor, _ := middleware.ActorFromCtx(c)
	page, _ := strconv.Atoi(c.Query("page", "1"))
	limit, _ := strconv.Atoi(c.Query("limit", "50"))
	items, total, err := h.audits.ListForProject(c.Context(), actor, c.Params("slug"), c.Query("action"), page, limit)
	if err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}
	return c.JSON(fiber.Map{"items": items, "total": total, "page": page, "limit": limit})
}

func (h *AuditHandler) ListGlobal(c fiber.Ctx) error {
	actor, _ := middleware.ActorFromCtx(c)
	page, _ := strconv.Atoi(c.Query("page", "1"))
	limit, _ := strconv.Atoi(c.Query("limit", "50"))
	items, total, err := h.audits.ListGlobal(c.Context(), actor, c.Query("action"), page, limit)
	if err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}
	return c.JSON(fiber.Map{"items": items, "total": total, "page": page, "limit": limit})
}
