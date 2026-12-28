package handler

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v3"

	"locale-hub/internal/domain"
	"locale-hub/internal/service"
	httptransport "locale-hub/internal/transport/http"
	"locale-hub/internal/transport/http/middleware"
)

type ImportExportHandler struct {
	svc            *service.ImportExportService
	maxImportBytes int
	logger         *slog.Logger
}

func NewImportExportHandler(svc *service.ImportExportService, maxImportBytes int, logger *slog.Logger) *ImportExportHandler {
	return &ImportExportHandler{svc: svc, maxImportBytes: maxImportBytes, logger: logger}
}

func (h *ImportExportHandler) PreviewImport(c fiber.Ctx) error {
	actor, _ := middleware.ActorFromCtx(c)
	locale, mode, rawJSON, err := h.extractImportPayload(c)
	if err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}
	preview, err := h.svc.PreviewImport(c.Context(), actor, c.Params("slug"), locale, rawJSON, mode)
	if err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}
	return c.JSON(preview)
}

func (h *ImportExportHandler) ApplyImport(c fiber.Ctx) error {
	actor, _ := middleware.ActorFromCtx(c)
	locale, mode, rawJSON, err := h.extractImportPayload(c)
	if err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}
	result, err := h.svc.ApplyImport(c.Context(), actor, c.Params("slug"), locale, rawJSON, mode)
	if err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}
	return c.JSON(result)
}

func (h *ImportExportHandler) SaveRawLocale(c fiber.Ctx) error {
	actor, _ := middleware.ActorFromCtx(c)
	mode := domain.ImportMode(c.Query("mode", string(domain.ImportModeReplace)))
	raw := c.Body()
	if len(raw) > h.maxImportBytes {
		return httptransport.WriteError(c, h.logger, domain.NewValidationError(
			fmt.Sprintf("JSON payload exceeds maximum size of %d bytes", h.maxImportBytes), nil,
		))
	}
	result, err := h.svc.ApplyImport(c.Context(), actor, c.Params("slug"), c.Params("locale"), raw, mode)
	if err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}
	return c.JSON(result)
}

func (h *ImportExportHandler) ExportLocale(c fiber.Ctx) error {
	actor, _ := middleware.ActorFromCtx(c)
	fileParam := c.Params("file")
	if !strings.HasSuffix(fileParam, ".json") {
		return c.Status(fiber.StatusNotFound).JSON(httptransport.ErrorResponse{Error: "not found", Code: "not_found"})
	}
	locale := strings.TrimSuffix(fileParam, ".json")

	releaseVersion := 0
	if rawVer := c.Query("release"); rawVer != "" {
		v, err := strconv.Atoi(rawVer)
		if err != nil || v < 1 {
			return c.Status(fiber.StatusBadRequest).JSON(httptransport.ErrorResponse{Error: "invalid release version", Code: "bad_request"})
		}
		releaseVersion = v
	}

	format := strings.ToLower(strings.TrimSpace(c.Query("format", "nested")))
	content, err := h.svc.ExportLocale(c.Context(), actor, c.Params("slug"), locale, releaseVersion, format)
	if err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}

	label := "draft"
	if releaseVersion > 0 {
		label = fmt.Sprintf("v%d", releaseVersion)
	}
	if format == "flat" {
		label += "-flat"
	}
	c.Set("Content-Type", "application/json; charset=utf-8")
	if c.Query("download") != "false" {
		c.Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-%s-%s.json"`, c.Params("slug"), locale, label))
	}
	return c.SendString(content)
}

func (h *ImportExportHandler) extractImportPayload(c fiber.Ctx) (string, domain.ImportMode, []byte, error) {
	ct := strings.ToLower(c.Get("Content-Type"))
	if strings.HasPrefix(ct, "multipart/form-data") {
		locale := strings.TrimSpace(c.FormValue("locale"))
		mode := domain.ImportMode(strings.TrimSpace(c.FormValue("mode", string(domain.ImportModeMerge))))
		fh, err := c.FormFile("file")
		if err != nil {
			return "", "", nil, domain.NewValidationError("multipart form field 'file' is required", map[string]string{"file": "required"})
		}
		if fh.Size > int64(h.maxImportBytes) {
			return "", "", nil, domain.NewValidationError(fmt.Sprintf("uploaded file exceeds maximum size of %d bytes", h.maxImportBytes), nil)
		}
		f, err := fh.Open()
		if err != nil {
			return "", "", nil, domain.NewValidationError("failed to read uploaded file", nil)
		}
		defer f.Close()
		raw, err := io.ReadAll(io.LimitReader(f, int64(h.maxImportBytes)+1))
		if err != nil {
			return "", "", nil, domain.NewValidationError("failed to read uploaded file", nil)
		}
		if len(raw) > h.maxImportBytes {
			return "", "", nil, domain.NewValidationError(fmt.Sprintf("uploaded file exceeds maximum size of %d bytes", h.maxImportBytes), nil)
		}
		if locale == "" {
			return "", "", nil, domain.NewValidationError("locale is required", map[string]string{"locale": "required"})
		}
		return locale, mode, raw, nil
	}

	// JSON envelope: { "locale": "en", "mode": "merge", "content": "{...}" } or { "locale": "en", "mode": "merge", "data": {...} }
	var envelope struct {
		Locale  string          `json:"locale"`
		Mode    string          `json:"mode"`
		Content *string         `json:"content"`
		Data    json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(c.Body(), &envelope); err != nil {
		return "", "", nil, domain.NewValidationError("invalid JSON request body", nil)
	}
	locale := strings.TrimSpace(envelope.Locale)
	if locale == "" {
		locale = strings.TrimSpace(c.Query("locale"))
	}
	if locale == "" {
		return "", "", nil, domain.NewValidationError("locale is required", map[string]string{"locale": "required"})
	}
	mode := domain.ImportMode(strings.TrimSpace(envelope.Mode))
	if mode == "" {
		mode = domain.ImportMode(c.Query("mode", string(domain.ImportModeMerge)))
	}

	var raw []byte
	switch {
	case envelope.Content != nil:
		raw = []byte(*envelope.Content)
	case len(envelope.Data) > 0:
		raw = envelope.Data
	default:
		return "", "", nil, domain.NewValidationError("either 'content' (raw JSON string) or 'data' (JSON object) is required", nil)
	}
	return locale, mode, raw, nil
}
