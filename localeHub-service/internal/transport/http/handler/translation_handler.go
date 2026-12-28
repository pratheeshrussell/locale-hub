package handler

import (
	"encoding/json"
	"log/slog"
	"strconv"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"locale-hub/internal/domain"
	"locale-hub/internal/service"
	httptransport "locale-hub/internal/transport/http"
	"locale-hub/internal/transport/http/middleware"
)

type TranslationHandler struct {
	translations *service.TranslationService
	logger       *slog.Logger
}

func NewTranslationHandler(translations *service.TranslationService, logger *slog.Logger) *TranslationHandler {
	return &TranslationHandler{translations: translations, logger: logger}
}

func (h *TranslationHandler) ListNamespaces(c fiber.Ctx) error {
	actor, _ := middleware.ActorFromCtx(c)
	items, err := h.translations.ListNamespaces(c.Context(), actor, c.Params("slug"))
	if err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}
	return c.JSON(fiber.Map{"items": items})
}

func (h *TranslationHandler) ListKeys(c fiber.Ctx) error {
	actor, _ := middleware.ActorFromCtx(c)
	page, _ := strconv.Atoi(c.Query("page", "1"))
	limit, _ := strconv.Atoi(c.Query("limit", "50"))
	missingOnly := c.Query("missingOnly") == "true" || c.Query("missingOnly") == "1"

	res, err := h.translations.ListKeys(c.Context(), actor, c.Params("slug"), domain.KeyListFilter{
		Search:        c.Query("search"),
		Namespace:     c.Query("namespace"),
		MissingOnly:   missingOnly,
		MissingLocale: c.Query("missingLocale"),
		Page:          page,
		Limit:         limit,
	})
	if err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}
	return c.JSON(res)
}

func (h *TranslationHandler) CreateKey(c fiber.Ctx) error {
	actor, _ := middleware.ActorFromCtx(c)
	var req struct {
		Key         string                     `json:"key"`
		Description string                     `json:"description"`
		Values      map[string]json.RawMessage `json:"values"`
	}
	if err := json.Unmarshal(c.Body(), &req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(httptransport.ErrorResponse{Error: "invalid JSON body", Code: "bad_request"})
	}
	row, err := h.translations.CreateKey(c.Context(), actor, c.Params("slug"), req.Key, req.Description, req.Values)
	if err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}
	return c.Status(fiber.StatusCreated).JSON(row)
}

func (h *TranslationHandler) UpdateKey(c fiber.Ctx) error {
	actor, _ := middleware.ActorFromCtx(c)
	keyID, err := uuid.Parse(c.Params("keyId"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(httptransport.ErrorResponse{Error: "invalid keyId", Code: "bad_request"})
	}
	var req struct {
		Key             *string `json:"key"`
		Description     *string `json:"description"`
		ExpectedVersion int     `json:"expectedVersion"`
	}
	if err := json.Unmarshal(c.Body(), &req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(httptransport.ErrorResponse{Error: "invalid JSON body", Code: "bad_request"})
	}
	updated, err := h.translations.UpdateKey(c.Context(), actor, c.Params("slug"), keyID, req.Key, req.Description, req.ExpectedVersion)
	if err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}
	return c.JSON(updated)
}

func (h *TranslationHandler) DeleteKey(c fiber.Ctx) error {
	actor, _ := middleware.ActorFromCtx(c)
	keyID, err := uuid.Parse(c.Params("keyId"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(httptransport.ErrorResponse{Error: "invalid keyId", Code: "bad_request"})
	}
	if err := h.translations.DeleteKey(c.Context(), actor, c.Params("slug"), keyID); err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (h *TranslationHandler) UpsertTranslation(c fiber.Ctx) error {
	actor, _ := middleware.ActorFromCtx(c)
	keyID, err := uuid.Parse(c.Params("keyId"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(httptransport.ErrorResponse{Error: "invalid keyId", Code: "bad_request"})
	}
	var req struct {
		Value           json.RawMessage `json:"value"`
		ExpectedVersion int             `json:"expectedVersion"`
	}
	if err := json.Unmarshal(c.Body(), &req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(httptransport.ErrorResponse{Error: "invalid JSON body", Code: "bad_request"})
	}
	tv, err := h.translations.UpsertTranslation(c.Context(), actor, c.Params("slug"), keyID, c.Params("locale"), req.Value, req.ExpectedVersion)
	if err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}
	return c.JSON(tv)
}

func (h *TranslationHandler) DeleteTranslation(c fiber.Ctx) error {
	actor, _ := middleware.ActorFromCtx(c)
	keyID, err := uuid.Parse(c.Params("keyId"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(httptransport.ErrorResponse{Error: "invalid keyId", Code: "bad_request"})
	}
	expectedVersion, _ := strconv.Atoi(c.Query("expectedVersion", "0"))
	if err := h.translations.DeleteTranslation(c.Context(), actor, c.Params("slug"), keyID, c.Params("locale"), expectedVersion); err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (h *TranslationHandler) BulkSave(c fiber.Ctx) error {
	actor, _ := middleware.ActorFromCtx(c)
	var req struct {
		Items []domain.BulkTranslationItem `json:"items"`
	}
	if err := json.Unmarshal(c.Body(), &req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(httptransport.ErrorResponse{Error: "invalid JSON body", Code: "bad_request"})
	}
	updated, err := h.translations.BulkSave(c.Context(), actor, c.Params("slug"), req.Items)
	if err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}
	return c.JSON(fiber.Map{"items": updated})
}
