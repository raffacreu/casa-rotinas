package config

import (
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config is the full runtime configuration, validated once at startup.
type Config struct {
	DatabaseURL   string
	BaseURL       string
	Port          string
	SessionSecret []byte
	InviteTTL     time.Duration
	Env           string
	LogLevel      string
}

const exampleSecret = "change-me-change-me-change-me-change-me"

// Load reads the environment and fails fast on anything unusable.
func Load() (Config, error) {
	cfg := Config{
		DatabaseURL:   strings.TrimSpace(os.Getenv("DATABASE_URL")),
		BaseURL:       strings.TrimRight(strings.TrimSpace(os.Getenv("APP_BASE_URL")), "/"),
		Port:          getenv("APP_PORT", "8080"),
		Env:           getenv("APP_ENV", "development"),
		LogLevel:      strings.ToLower(getenv("LOG_LEVEL", "info")),
		SessionSecret: []byte(os.Getenv("SESSION_SECRET")),
	}

	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}

	u, err := url.Parse(cfg.BaseURL)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return Config{}, fmt.Errorf("APP_BASE_URL must be an absolute URL, got %q", cfg.BaseURL)
	}

	if len(cfg.SessionSecret) < 32 {
		return Config{}, fmt.Errorf("SESSION_SECRET must be at least 32 bytes, got %d", len(cfg.SessionSecret))
	}
	if cfg.Env == "production" && string(cfg.SessionSecret) == exampleSecret {
		return Config{}, fmt.Errorf("SESSION_SECRET is still the example value; refusing to start in production")
	}

	hours, err := strconv.Atoi(getenv("INVITE_TTL_HOURS", "168"))
	if err != nil || hours <= 0 {
		return Config{}, fmt.Errorf("INVITE_TTL_HOURS must be a positive integer")
	}
	cfg.InviteTTL = time.Duration(hours) * time.Hour

	switch cfg.LogLevel {
	case "debug", "info", "warn", "error":
	default:
		return Config{}, fmt.Errorf("LOG_LEVEL must be one of debug|info|warn|error, got %q", cfg.LogLevel)
	}

	return cfg, nil
}

// SecureCookies reports whether the public origin is HTTPS.
func (c Config) SecureCookies() bool { return strings.HasPrefix(c.BaseURL, "https://") }

// SlogLevel maps the configured level name to slog.
func (c Config) SlogLevel() slog.Level {
	switch c.LogLevel {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

func getenv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
