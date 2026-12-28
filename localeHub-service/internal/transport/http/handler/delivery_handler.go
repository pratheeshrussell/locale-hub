package handler

import (
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"

	"locale-hub/internal/domain"
	"locale-hub/internal/repository"
	"locale-hub/internal/service"
	httptransport "locale-hub/internal/transport/http"
)

type DeliveryHandler struct {
	delivery *service.DeliveryService
	logger   *slog.Logger
}

func NewDeliveryHandler(delivery *service.DeliveryService, logger *slog.Logger) *DeliveryHandler {
	return &DeliveryHandler{delivery: delivery, logger: logger}
}

// GetLatestMetadata serves GET /api/v1/:project/latest.json
func (h *DeliveryHandler) GetLatestMetadata(c fiber.Ctx) error {
	payload, err := h.delivery.GetLatestMetadata(c.Context(), c.Params("project"), extractDeliveryAPIKey(c))
	if err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}

	etag := fmt.Sprintf(`"sha256:%s"`, payload.MetadataHash)
	lastMod := payload.Metadata.PublishedAt.UTC().Truncate(time.Second)

	setDeliveryCacheHeaders(c, payload.IsPublicDelivery, false, etag, lastMod)
	c.Set("X-LocaleHub-Version", strconv.Itoa(payload.Metadata.Version))

	if isNotModified(c, etag, lastMod) {
		return c.SendStatus(fiber.StatusNotModified)
	}

	c.Set("Content-Type", "application/json; charset=utf-8")
	return c.JSON(payload.Metadata)
}

// GetLatestTranslation serves GET /api/v1/:project/latest/:file (where file ends in .json)
func (h *DeliveryHandler) GetLatestTranslation(c fiber.Ctx) error {
	file := c.Params("file")
	if !strings.HasSuffix(file, ".json") {
		return c.Status(fiber.StatusNotFound).JSON(httptransport.ErrorResponse{Error: "not found", Code: "not_found"})
	}
	locale := strings.TrimSuffix(file, ".json")
	format, err := parseDeliveryFormat(c)
	if err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}

	payload, err := h.delivery.GetLatestTranslation(c.Context(), c.Params("project"), locale, extractDeliveryAPIKey(c))
	if err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}
	return h.serveDeliveryPayload(c, payload, format, false)
}

// GetVersionTranslation serves GET /api/v1/:project/releases/:version/:file (where file ends in .json)
func (h *DeliveryHandler) GetVersionTranslation(c fiber.Ctx) error {
	file := c.Params("file")
	if !strings.HasSuffix(file, ".json") {
		return c.Status(fiber.StatusNotFound).JSON(httptransport.ErrorResponse{Error: "not found", Code: "not_found"})
	}
	locale := strings.TrimSuffix(file, ".json")
	format, err := parseDeliveryFormat(c)
	if err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}

	version, err := strconv.Atoi(c.Params("version"))
	if err != nil || version < 1 {
		return c.Status(fiber.StatusBadRequest).JSON(httptransport.ErrorResponse{
			Error: "release version must be a positive integer",
			Code:  "bad_request",
		})
	}

	payload, err := h.delivery.GetVersionTranslation(c.Context(), c.Params("project"), version, locale, extractDeliveryAPIKey(c))
	if err != nil {
		return httptransport.WriteError(c, h.logger, err)
	}
	return h.serveDeliveryPayload(c, payload, format, true)
}

func (h *DeliveryHandler) serveDeliveryPayload(c fiber.Ctx, payload *repository.DeliveryPayload, format string, immutable bool) error {
	body := payload.JSONContent
	hash := payload.ContentHash

	if format == "flat" {
		flat, err := domain.ParseAndFlattenJSON([]byte(payload.JSONContent), 0, 64, 0)
		if err != nil {
			return httptransport.WriteError(c, h.logger, err)
		}
		flatBody, flatHash, err := domain.BuildFlatJSON(flat, false)
		if err != nil {
			return httptransport.WriteError(c, h.logger, err)
		}
		body = flatBody
		hash = flatHash
	}

	etag := fmt.Sprintf(`"sha256:%s"`, hash)
	lastMod := payload.PublishedAt.UTC().Truncate(time.Second)

	setDeliveryCacheHeaders(c, payload.IsPublicDelivery, immutable, etag, lastMod)
	c.Set("X-LocaleHub-Version", strconv.Itoa(payload.Version))

	if isNotModified(c, etag, lastMod) {
		return c.SendStatus(fiber.StatusNotModified)
	}

	c.Set("Content-Type", "application/json; charset=utf-8")
	return c.SendString(body)
}

func parseDeliveryFormat(c fiber.Ctx) (string, error) {
	format := strings.ToLower(strings.TrimSpace(c.Query("format", "nested")))
	if format == "" {
		format = "nested"
	}
	if format != "nested" && format != "flat" {
		return "", domain.NewValidationError("format query parameter must be 'nested' or 'flat'", map[string]string{"format": "invalid"})
	}
	return format, nil
}

func extractDeliveryAPIKey(c fiber.Ctx) string {
	if key := strings.TrimSpace(c.Get("X-API-Key")); key != "" {
		return key
	}
	auth := strings.TrimSpace(c.Get("Authorization"))
	if strings.HasPrefix(strings.ToLower(auth), "bearer ") {
		return strings.TrimSpace(auth[7:])
	}
	return ""
}

func setDeliveryCacheHeaders(c fiber.Ctx, isPublic, immutable bool, etag string, lastMod time.Time) {
	c.Set("ETag", etag)
	c.Set("Last-Modified", lastMod.Format(http.TimeFormat))

	visibility := "public"
	vary := "Origin"
	if !isPublic {
		visibility = "private"
		vary = "Origin, X-API-Key, Authorization"
	}
	c.Set("Vary", vary)

	if immutable {
		c.Set("Cache-Control", visibility+", max-age=31536000, immutable")
	} else {
		if isPublic {
			c.Set("Cache-Control", "public, max-age=60, stale-while-revalidate=30")
		} else {
			c.Set("Cache-Control", "private, max-age=60")
		}
	}
}

func isNotModified(c fiber.Ctx, currentETag string, lastMod time.Time) bool {
	if inm := strings.TrimSpace(c.Get("If-None-Match")); inm != "" {
		return matchesETag(inm, currentETag)
	}
	if ims := strings.TrimSpace(c.Get("If-Modified-Since")); ims != "" {
		if t, err := http.ParseTime(ims); err == nil {
			if !lastMod.After(t.UTC()) {
				return true
			}
		}
	}
	return false
}

func matchesETag(header, current string) bool {
	cleanCurrent := strings.TrimPrefix(current, "W/")
	for _, part := range strings.Split(header, ",") {
		tag := strings.TrimSpace(part)
		if tag == "*" {
			return true
		}
		if strings.TrimPrefix(tag, "W/") == cleanCurrent {
			return true
		}
	}
	return false
}
