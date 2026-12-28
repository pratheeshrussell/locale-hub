package middleware

import (
	"strings"

	"github.com/gofiber/fiber/v3"

	"locale-hub/internal/domain"
	"locale-hub/internal/security"
)

const actorLocalKey = "localehub_actor"

// RequireJWT validates Bearer JWT access tokens and stores domain.Actor in Fiber locals.
func RequireJWT(jwtMgr *security.JWTManager) fiber.Handler {
	return func(c fiber.Ctx) error {
		authHeader := strings.TrimSpace(c.Get("Authorization"))
		if !strings.HasPrefix(strings.ToLower(authHeader), "bearer ") {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"error": "missing or invalid authorization header",
				"code":  "unauthorized",
			})
		}
		tokenStr := strings.TrimSpace(authHeader[7:])
		if tokenStr == "" {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"error": "empty access token",
				"code":  "unauthorized",
			})
		}

		claims, err := jwtMgr.Verify(tokenStr)
		if err != nil {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"error": "invalid or expired access token",
				"code":  "unauthorized",
			})
		}

		c.Locals(actorLocalKey, domain.Actor{
			UserID:     claims.UserID,
			Email:      claims.Email,
			Name:       claims.Name,
			GlobalRole: claims.GlobalRole,
			IPAddress:  c.IP(),
		})
		return c.Next()
	}
}

// ActorFromCtx extracts the authenticated domain.Actor from Fiber locals.
func ActorFromCtx(c fiber.Ctx) (domain.Actor, bool) {
	actor, ok := c.Locals(actorLocalKey).(domain.Actor)
	return actor, ok
}
