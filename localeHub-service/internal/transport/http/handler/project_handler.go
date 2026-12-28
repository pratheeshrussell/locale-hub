package handler

import (
	"encoding/json"
	"log/slog"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"locale-hub/internal/service"
	httptransport "locale-hub/internal/transport/http"
	"locale-hub/internal/transport/http/middleware"
)

type ProjectHandler struct {
	projects *service.ProjectService
	logger   *slog.Logger
}

func NewProjectHandler(projects *service.ProjectService, logger *slog.Logger) *ProjectHandler {
	return &ProjectHandler{projects: projects, logger: logger}
}

func (h *ProjectHandler) List(c fiber.Ctx) error {
	actor, _ := middleware.ActorFromCtx(c)
	items, err := h.projects.List(c.Context(), actor)
	if err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}
	return c.JSON(fiber.Map{"items": items})
}

func (h *ProjectHandler) Create(c fiber.Ctx) error {
	actor, _ := middleware.ActorFromCtx(c)
	var req struct {
		Name              string `json:"name"`
		Slug              string `json:"slug"`
		Description       string `json:"description"`
		DefaultLocale     string `json:"defaultLocale"`
		DefaultLocaleName string `json:"defaultLocaleName"`
		IsPublicDelivery  *bool  `json:"isPublicDelivery"`
	}
	if err := json.Unmarshal(c.Body(), &req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(httptransport.ErrorResponse{Error: "invalid JSON body", Code: "bad_request"})
	}
	project, err := h.projects.Create(c.Context(), actor, req.Name, req.Slug, req.Description, req.DefaultLocale, req.DefaultLocaleName, req.IsPublicDelivery)
	if err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}
	return c.Status(fiber.StatusCreated).JSON(project)
}

func (h *ProjectHandler) Get(c fiber.Ctx) error {
	actor, _ := middleware.ActorFromCtx(c)
	summary, err := h.projects.GetSummary(c.Context(), actor, c.Params("slug"))
	if err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}
	return c.JSON(summary)
}

func (h *ProjectHandler) Update(c fiber.Ctx) error {
	actor, _ := middleware.ActorFromCtx(c)
	var req struct {
		Name             string `json:"name"`
		Description      string `json:"description"`
		IsPublicDelivery *bool  `json:"isPublicDelivery"`
	}
	if err := json.Unmarshal(c.Body(), &req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(httptransport.ErrorResponse{Error: "invalid JSON body", Code: "bad_request"})
	}
	project, err := h.projects.Update(c.Context(), actor, c.Params("slug"), req.Name, req.Description, req.IsPublicDelivery)
	if err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}
	return c.JSON(project)
}

func (h *ProjectHandler) Delete(c fiber.Ctx) error {
	actor, _ := middleware.ActorFromCtx(c)
	if err := h.projects.Delete(c.Context(), actor, c.Params("slug")); err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (h *ProjectHandler) ListMembers(c fiber.Ctx) error {
	actor, _ := middleware.ActorFromCtx(c)
	items, err := h.projects.ListMembers(c.Context(), actor, c.Params("slug"))
	if err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}
	return c.JSON(fiber.Map{"items": items})
}

func (h *ProjectHandler) UpsertMember(c fiber.Ctx) error {
	actor, _ := middleware.ActorFromCtx(c)
	var req struct {
		Email string `json:"email"`
		Role  string `json:"role"`
	}
	if err := json.Unmarshal(c.Body(), &req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(httptransport.ErrorResponse{Error: "invalid JSON body", Code: "bad_request"})
	}
	member, err := h.projects.AddOrUpdateMember(c.Context(), actor, c.Params("slug"), req.Email, req.Role)
	if err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}
	return c.JSON(member)
}

func (h *ProjectHandler) RemoveMember(c fiber.Ctx) error {
	actor, _ := middleware.ActorFromCtx(c)
	userID, err := uuid.Parse(c.Params("userId"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(httptransport.ErrorResponse{Error: "invalid userId", Code: "bad_request"})
	}
	if err := h.projects.RemoveMember(c.Context(), actor, c.Params("slug"), userID); err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}
