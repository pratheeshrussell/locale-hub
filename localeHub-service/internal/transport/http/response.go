package httptransport

import (
	"errors"
	"log/slog"

	"github.com/gofiber/fiber/v3"

	"locale-hub/internal/domain"
)

type ErrorResponse struct {
	Error   string            `json:"error"`
	Code    string            `json:"code,omitempty"`
	Details map[string]string `json:"details,omitempty"`
	Current any               `json:"current,omitempty"`
}

// WriteError maps domain errors cleanly to HTTP status codes and structured JSON responses.
func WriteError(c fiber.Ctx, logger *slog.Logger, err error) error {
	if err == nil {
		return nil
	}

	var valErr *domain.ValidationError
	if errors.As(err, &valErr) {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{
			Error:   valErr.Message,
			Code:    "validation_error",
			Details: valErr.Details,
		})
	}

	var confErr *domain.ConflictError
	if errors.As(err, &confErr) {
		return c.Status(fiber.StatusConflict).JSON(ErrorResponse{
			Error:   confErr.Error(),
			Code:    confErr.Code,
			Current: confErr.Current,
		})
	}

	switch {
	case errors.Is(err, domain.ErrUnauthorized):
		return c.Status(fiber.StatusUnauthorized).JSON(ErrorResponse{
			Error: "authentication required or invalid credentials",
			Code:  "unauthorized",
		})
	case errors.Is(err, domain.ErrForbidden):
		return c.Status(fiber.StatusForbidden).JSON(ErrorResponse{
			Error: "you do not have permission to access this resource",
			Code:  "forbidden",
		})
	case errors.Is(err, domain.ErrNotFound):
		return c.Status(fiber.StatusNotFound).JSON(ErrorResponse{
			Error: "resource not found",
			Code:  "not_found",
		})
	case errors.Is(err, domain.ErrValidation):
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{
			Error: err.Error(),
			Code:  "validation_error",
		})
	case errors.Is(err, domain.ErrConflict):
		return c.Status(fiber.StatusConflict).JSON(ErrorResponse{
			Error: err.Error(),
			Code:  "conflict",
		})
	default:
		if logger != nil {
			logger.Error("unhandled server error", "path", c.Path(), "method", c.Method(), "error", err)
		}
		return c.Status(fiber.StatusInternalServerError).JSON(ErrorResponse{
			Error: "internal server error",
			Code:  "internal_error",
		})
	}
}
