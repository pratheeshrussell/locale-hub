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

type UserHandler struct {
	users  *service.UserService
	logger *slog.Logger
}

func NewUserHandler(users *service.UserService, logger *slog.Logger) *UserHandler {
	return &UserHandler{users: users, logger: logger}
}

func (h *UserHandler) List(c fiber.Ctx) error {
	actor, _ := middleware.ActorFromCtx(c)
	items, err := h.users.List(c.Context(), actor)
	if err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}
	return c.JSON(fiber.Map{"items": items})
}

func (h *UserHandler) Create(c fiber.Ctx) error {
	actor, _ := middleware.ActorFromCtx(c)
	var req struct {
		Email      string `json:"email"`
		Name       string `json:"name"`
		Password   string `json:"password"`
		GlobalRole string `json:"globalRole"`
	}
	if err := json.Unmarshal(c.Body(), &req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(httptransport.ErrorResponse{Error: "invalid JSON body", Code: "bad_request"})
	}
	u, err := h.users.Create(c.Context(), actor, req.Email, req.Name, req.Password, req.GlobalRole)
	if err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}
	return c.Status(fiber.StatusCreated).JSON(u)
}

func (h *UserHandler) Update(c fiber.Ctx) error {
	actor, _ := middleware.ActorFromCtx(c)
	targetID, err := uuid.Parse(c.Params("userId"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(httptransport.ErrorResponse{Error: "invalid userId", Code: "bad_request"})
	}
	var req struct {
		Name       string `json:"name"`
		GlobalRole string `json:"globalRole"`
		IsActive   bool   `json:"isActive"`
	}
	if err := json.Unmarshal(c.Body(), &req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(httptransport.ErrorResponse{Error: "invalid JSON body", Code: "bad_request"})
	}
	u, err := h.users.Update(c.Context(), actor, targetID, req.Name, req.GlobalRole, req.IsActive)
	if err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}
	return c.JSON(u)
}

func (h *UserHandler) Delete(c fiber.Ctx) error {
	actor, _ := middleware.ActorFromCtx(c)
	targetID, err := uuid.Parse(c.Params("userId"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(httptransport.ErrorResponse{Error: "invalid userId", Code: "bad_request"})
	}
	if err := h.users.Delete(c.Context(), actor, targetID); err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}
