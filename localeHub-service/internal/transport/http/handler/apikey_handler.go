package handler

import (
	"encoding/json"
	"log/slog"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"locale-hub/internal/service"
	httptransport "locale-hub/internal/transport/http"
	"locale-hub/internal/transport/http/middleware"
)

type APIKeyHandler struct {
	keys   *service.APIKeyService
	logger *slog.Logger
}

func NewAPIKeyHandler(keys *service.APIKeyService, logger *slog.Logger) *APIKeyHandler {
	return &APIKeyHandler{keys: keys, logger: logger}
}

func (h *APIKeyHandler) List(c fiber.Ctx) error {
	actor, _ := middleware.ActorFromCtx(c)
	items, err := h.keys.List(c.Context(), actor, c.Params("slug"))
	if err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}
	return c.JSON(fiber.Map{"items": items})
}

func (h *APIKeyHandler) Create(c fiber.Ctx) error {
	actor, _ := middleware.ActorFromCtx(c)
	var req struct {
		Name      string     `json:"name"`
		ExpiresAt *time.Time `json:"expiresAt"`
	}
	if err := json.Unmarshal(c.Body(), &req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(httptransport.ErrorResponse{Error: "invalid JSON body", Code: "bad_request"})
	}
	created, err := h.keys.Create(c.Context(), actor, c.Params("slug"), req.Name, req.ExpiresAt)
	if err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}
	return c.Status(fiber.StatusCreated).JSON(created)
}

func (h *APIKeyHandler) Revoke(c fiber.Ctx) error {
	actor, _ := middleware.ActorFromCtx(c)
	keyID, err := uuid.Parse(c.Params("keyId"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(httptransport.ErrorResponse{Error: "invalid keyId", Code: "bad_request"})
	}
	if err := h.keys.Revoke(c.Context(), actor, c.Params("slug"), keyID); err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}
