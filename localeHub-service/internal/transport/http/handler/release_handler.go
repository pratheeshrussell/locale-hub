package handler

import (
	"encoding/json"
	"log/slog"
	"strconv"

	"github.com/gofiber/fiber/v3"

	"locale-hub/internal/service"
	httptransport "locale-hub/internal/transport/http"
	"locale-hub/internal/transport/http/middleware"
)

type ReleaseHandler struct {
	releases *service.ReleaseService
	logger   *slog.Logger
}

func NewReleaseHandler(releases *service.ReleaseService, logger *slog.Logger) *ReleaseHandler {
	return &ReleaseHandler{releases: releases, logger: logger}
}

func (h *ReleaseHandler) List(c fiber.Ctx) error {
	actor, _ := middleware.ActorFromCtx(c)
	page, _ := strconv.Atoi(c.Query("page", "1"))
	limit, _ := strconv.Atoi(c.Query("limit", "25"))
	items, total, err := h.releases.List(c.Context(), actor, c.Params("slug"), page, limit)
	if err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}
	return c.JSON(fiber.Map{"items": items, "total": total, "page": page, "limit": limit})
}

func (h *ReleaseHandler) PreviewPublish(c fiber.Ctx) error {
	actor, _ := middleware.ActorFromCtx(c)
	preview, err := h.releases.PreviewPublish(c.Context(), actor, c.Params("slug"))
	if err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}
	return c.JSON(preview)
}

func (h *ReleaseHandler) Publish(c fiber.Ctx) error {
	actor, _ := middleware.ActorFromCtx(c)
	var req struct {
		Description string `json:"description"`
		Changelog   string `json:"changelog"`
	}
	if len(c.Body()) > 0 {
		if err := json.Unmarshal(c.Body(), &req); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(httptransport.ErrorResponse{Error: "invalid JSON body", Code: "bad_request"})
		}
	}
	rel, err := h.releases.Publish(c.Context(), actor, c.Params("slug"), req.Description, req.Changelog)
	if err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}
	return c.Status(fiber.StatusCreated).JSON(rel)
}

func (h *ReleaseHandler) Compare(c fiber.Ctx) error {
	actor, _ := middleware.ActorFromCtx(c)
	fromVer, err1 := strconv.Atoi(c.Query("from"))
	toVer, err2 := strconv.Atoi(c.Query("to"))
	if err1 != nil || err2 != nil {
		return c.Status(fiber.StatusBadRequest).JSON(httptransport.ErrorResponse{
			Error: "query parameters 'from' and 'to' must be valid integer release versions",
			Code:  "bad_request",
		})
	}
	diff, err := h.releases.Compare(c.Context(), actor, c.Params("slug"), fromVer, toVer, c.Query("locale"))
	if err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}
	return c.JSON(diff)
}

func (h *ReleaseHandler) GetDetail(c fiber.Ctx) error {
	actor, _ := middleware.ActorFromCtx(c)
	version, err := strconv.Atoi(c.Params("version"))
	if err != nil || version < 1 {
		return c.Status(fiber.StatusBadRequest).JSON(httptransport.ErrorResponse{Error: "invalid release version", Code: "bad_request"})
	}
	detail, err := h.releases.GetDetail(c.Context(), actor, c.Params("slug"), version)
	if err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}
	return c.JSON(detail)
}

func (h *ReleaseHandler) GetLocaleSnapshot(c fiber.Ctx) error {
	actor, _ := middleware.ActorFromCtx(c)
	version, err := strconv.Atoi(c.Params("version"))
	if err != nil || version < 1 {
		return c.Status(fiber.StatusBadRequest).JSON(httptransport.ErrorResponse{Error: "invalid release version", Code: "bad_request"})
	}
	rt, err := h.releases.GetLocaleSnapshot(c.Context(), actor, c.Params("slug"), version, c.Params("locale"))
	if err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}
	return c.JSON(rt)
}

func (h *ReleaseHandler) Restore(c fiber.Ctx) error {
	actor, _ := middleware.ActorFromCtx(c)
	version, err := strconv.Atoi(c.Params("version"))
	if err != nil || version < 1 {
		return c.Status(fiber.StatusBadRequest).JSON(httptransport.ErrorResponse{Error: "invalid release version", Code: "bad_request"})
	}
	req := struct {
		Description string `json:"description"`
		SyncDraft   *bool  `json:"syncDraft"`
	}{}
	if len(c.Body()) > 0 {
		if err := json.Unmarshal(c.Body(), &req); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(httptransport.ErrorResponse{Error: "invalid JSON body", Code: "bad_request"})
		}
	}
	syncDraft := true
	if req.SyncDraft != nil {
		syncDraft = *req.SyncDraft
	}
	rel, err := h.releases.Restore(c.Context(), actor, c.Params("slug"), version, req.Description, syncDraft)
	if err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}
	return c.Status(fiber.StatusCreated).JSON(rel)
}
