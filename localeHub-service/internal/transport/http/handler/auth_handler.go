package handler

import (
	"encoding/json"
	"log/slog"
	"time"

	"github.com/gofiber/fiber/v3"

	"locale-hub/internal/service"
	httptransport "locale-hub/internal/transport/http"
	"locale-hub/internal/transport/http/middleware"
)

const refreshCookieName = "localehub_refresh"

type AuthHandler struct {
	auth         *service.AuthService
	cookieSecure bool
	logger       *slog.Logger
}

func NewAuthHandler(auth *service.AuthService, cookieSecure bool, logger *slog.Logger) *AuthHandler {
	return &AuthHandler{auth: auth, cookieSecure: cookieSecure, logger: logger}
}

func (h *AuthHandler) SetupStatus(c fiber.Ctx) error {
	needs, err := h.auth.NeedsSetup(c.Context())
	if err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}
	return c.JSON(fiber.Map{"needsSetup": needs})
}

func (h *AuthHandler) Setup(c fiber.Ctx) error {
	var req struct {
		Email    string `json:"email"`
		Name     string `json:"name"`
		Password string `json:"password"`
	}
	if err := json.Unmarshal(c.Body(), &req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(httptransport.ErrorResponse{Error: "invalid JSON body", Code: "bad_request"})
	}
	tokens, err := h.auth.SetupInitialAdmin(c.Context(), req.Email, req.Name, req.Password, c.Get("User-Agent"), c.IP())
	if err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}
	h.setRefreshCookie(c, tokens.RefreshToken, tokens.RefreshExpiresAt)
	return c.Status(fiber.StatusCreated).JSON(tokens)
}

func (h *AuthHandler) Login(c fiber.Ctx) error {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := json.Unmarshal(c.Body(), &req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(httptransport.ErrorResponse{Error: "invalid JSON body", Code: "bad_request"})
	}
	tokens, err := h.auth.Login(c.Context(), req.Email, req.Password, c.Get("User-Agent"), c.IP())
	if err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}
	h.setRefreshCookie(c, tokens.RefreshToken, tokens.RefreshExpiresAt)
	return c.JSON(tokens)
}

func (h *AuthHandler) Refresh(c fiber.Ctx) error {
	rawToken := c.Cookies(refreshCookieName)
	if rawToken == "" {
		// Allow fallback JSON body for non-browser clients/tests.
		var req struct {
			RefreshToken string `json:"refreshToken"`
		}
		_ = json.Unmarshal(c.Body(), &req)
		rawToken = req.RefreshToken
	}
	tokens, err := h.auth.Refresh(c.Context(), rawToken, c.Get("User-Agent"), c.IP())
	if err != nil {
		h.clearRefreshCookie(c)
		return httptransport.WriteError(c, h.logger, err)
	}
	h.setRefreshCookie(c, tokens.RefreshToken, tokens.RefreshExpiresAt)
	return c.JSON(tokens)
}

func (h *AuthHandler) Logout(c fiber.Ctx) error {
	rawToken := c.Cookies(refreshCookieName)
	if err := h.auth.Logout(c.Context(), rawToken); err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}
	h.clearRefreshCookie(c)
	return c.SendStatus(fiber.StatusNoContent)
}

func (h *AuthHandler) Me(c fiber.Ctx) error {
	actor, ok := middleware.ActorFromCtx(c)
	if !ok {
		return c.SendStatus(fiber.StatusUnauthorized)
	}
	user, err := h.auth.GetMe(c.Context(), actor.UserID)
	if err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}
	return c.JSON(user)
}

func (h *AuthHandler) ChangePassword(c fiber.Ctx) error {
	actor, ok := middleware.ActorFromCtx(c)
	if !ok {
		return c.SendStatus(fiber.StatusUnauthorized)
	}
	var req struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
	}
	if err := json.Unmarshal(c.Body(), &req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(httptransport.ErrorResponse{Error: "invalid JSON body", Code: "bad_request"})
	}
	if err := h.auth.ChangePassword(c.Context(), actor, req.CurrentPassword, req.NewPassword); err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}
	h.clearRefreshCookie(c)
	return c.SendStatus(fiber.StatusNoContent)
}

func (h *AuthHandler) setRefreshCookie(c fiber.Ctx, token string, expires time.Time) {
	c.Cookie(&fiber.Cookie{
		Name:     refreshCookieName,
		Value:    token,
		Path:     "/api/admin/auth",
		Expires:  expires,
		HTTPOnly: true,
		Secure:   h.cookieSecure,
		SameSite: fiber.CookieSameSiteLaxMode,
	})
}

func (h *AuthHandler) clearRefreshCookie(c fiber.Ctx) {
	c.Cookie(&fiber.Cookie{
		Name:     refreshCookieName,
		Value:    "",
		Path:     "/api/admin/auth",
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		HTTPOnly: true,
		Secure:   h.cookieSecure,
		SameSite: fiber.CookieSameSiteLaxMode,
	})
}
