package handler

import (
	"encoding/json"
	"log/slog"

	"github.com/gofiber/fiber/v3"

	"locale-hub/internal/service"
	httptransport "locale-hub/internal/transport/http"
	"locale-hub/internal/transport/http/middleware"
)

type LocaleHandler struct {
	locales *service.LocaleService
	logger  *slog.Logger
}

func NewLocaleHandler(locales *service.LocaleService, logger *slog.Logger) *LocaleHandler {
	return &LocaleHandler{locales: locales, logger: logger}
}

func (h *LocaleHandler) List(c fiber.Ctx) error {
	actor, _ := middleware.ActorFromCtx(c)
	items, err := h.locales.List(c.Context(), actor, c.Params("slug"))
	if err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}
	return c.JSON(fiber.Map{"items": items})
}

func (h *LocaleHandler) Add(c fiber.Ctx) error {
	actor, _ := middleware.ActorFromCtx(c)
	var req struct {
		Code        string `json:"code"`
		DisplayName string `json:"displayName"`
		BCP47Tag    string `json:"bcp47Tag"`
		IsDefault   bool   `json:"isDefault"`
	}
	if err := json.Unmarshal(c.Body(), &req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(httptransport.ErrorResponse{Error: "invalid JSON body", Code: "bad_request"})
	}
	locale, err := h.locales.Add(c.Context(), actor, c.Params("slug"), req.Code, req.DisplayName, req.BCP47Tag, req.IsDefault)
	if err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}
	return c.Status(fiber.StatusCreated).JSON(locale)
}

func (h *LocaleHandler) Update(c fiber.Ctx) error {
	actor, _ := middleware.ActorFromCtx(c)
	var req struct {
		DisplayName string `json:"displayName"`
		BCP47Tag    string `json:"bcp47Tag"`
		IsDefault   *bool  `json:"isDefault"`
	}
	if err := json.Unmarshal(c.Body(), &req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(httptransport.ErrorResponse{Error: "invalid JSON body", Code: "bad_request"})
	}
	locale, err := h.locales.Update(c.Context(), actor, c.Params("slug"), c.Params("code"), req.DisplayName, req.BCP47Tag, req.IsDefault)
	if err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}
	return c.JSON(locale)
}

func (h *LocaleHandler) Delete(c fiber.Ctx) error {
	actor, _ := middleware.ActorFromCtx(c)
	if err := h.locales.Delete(c.Context(), actor, c.Params("slug"), c.Params("code")); err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}
