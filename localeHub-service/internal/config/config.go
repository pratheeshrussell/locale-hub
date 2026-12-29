package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds all runtime configuration loaded from environment variables.
type Config struct {
	AppPort   string
	AppEnv    string
	LogLevel  string
	StaticDir string

	DatabaseURL string

	JWTSecret       string
	JWTAccessTTL    time.Duration
	RefreshTokenTTL time.Duration
	CookieSecure    bool

	BootstrapAdminEmail    string
	BootstrapAdminPassword string
	BootstrapAdminName     string

	AdminCORSOrigins    []string
	DeliveryCORSOrigins []string

	MaxImportBytes int
	MaxJSONDepth   int
	MaxImportKeys  int

	RateLimitAuthMax     int
	RateLimitAdminMax    int
	RateLimitDeliveryMax int
}

// Load reads and validates configuration from environment variables.
func Load() (*Config, error) {
	cfg := &Config{
		AppPort:                getEnv("APP_PORT", "8080"),
		AppEnv:                 getEnv("APP_ENV", "development"),
		LogLevel:               strings.ToLower(getEnv("LOG_LEVEL", "info")),
		StaticDir:              strings.TrimSpace(os.Getenv("STATIC_DIR")),
		DatabaseURL:            os.Getenv("DATABASE_URL"),
		JWTSecret:              os.Getenv("JWT_SECRET"),
		JWTAccessTTL:           getDuration("JWT_ACCESS_TTL", 15*time.Minute),
		RefreshTokenTTL:        getDuration("REFRESH_TOKEN_TTL", 7*24*time.Hour),
		CookieSecure:           getBool("COOKIE_SECURE", false),
		BootstrapAdminEmail:    strings.TrimSpace(os.Getenv("BOOTSTRAP_ADMIN_EMAIL")),
		BootstrapAdminPassword: os.Getenv("BOOTSTRAP_ADMIN_PASSWORD"),
		BootstrapAdminName:     getEnv("BOOTSTRAP_ADMIN_NAME", "Admin"),
		AdminCORSOrigins:       getCSV("ADMIN_CORS_ORIGINS", []string{"http://localhost:5173", "http://localhost:8088"}),
		DeliveryCORSOrigins:    getCSV("DELIVERY_CORS_ORIGINS", []string{"*"}),
		MaxImportBytes:         getInt("MAX_IMPORT_BYTES", 5*1024*1024),
		MaxJSONDepth:           getInt("MAX_JSON_DEPTH", 16),
		MaxImportKeys:          getInt("MAX_IMPORT_KEYS", 25000),
		RateLimitAuthMax:       getInt("RATE_LIMIT_AUTH_MAX", 15),
		RateLimitAdminMax:      getInt("RATE_LIMIT_ADMIN_MAX", 300),
		RateLimitDeliveryMax:   getInt("RATE_LIMIT_DELIVERY_MAX", 1000),
	}

	if cfg.DatabaseURL == "" {
		return nil, errors.New("DATABASE_URL is required")
	}
	if len(cfg.JWTSecret) < 32 {
		return nil, errors.New("JWT_SECRET must be at least 32 characters")
	}
	if cfg.MaxImportBytes <= 0 {
		return nil, fmt.Errorf("MAX_IMPORT_BYTES must be positive, got %d", cfg.MaxImportBytes)
	}
	if cfg.MaxJSONDepth < 1 || cfg.MaxJSONDepth > 64 {
		return nil, fmt.Errorf("MAX_JSON_DEPTH must be between 1 and 64, got %d", cfg.MaxJSONDepth)
	}
	if cfg.MaxImportKeys <= 0 {
		return nil, fmt.Errorf("MAX_IMPORT_KEYS must be positive, got %d", cfg.MaxImportKeys)
	}

	return cfg, nil
}

func getEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func getInt(key string, fallback int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return n
}

func getBool(key string, fallback bool) bool {
	raw := strings.TrimSpace(strings.ToLower(os.Getenv(key)))
	if raw == "" {
		return fallback
	}
	b, err := strconv.ParseBool(raw)
	if err != nil {
		return fallback
	}
	return b
}

func getDuration(key string, fallback time.Duration) time.Duration {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		return fallback
	}
	return d
}

func getCSV(key string, fallback []string) []string {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	if len(out) == 0 {
		return fallback
	}
	return out
}
