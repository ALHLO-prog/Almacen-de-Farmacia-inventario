package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds runtime settings loaded from environment variables.
type Config struct {
	BindAddr            string
	Port                string
	DBPath              string
	StaticDir           string
	CookieName          string
	CookieSecure        bool
	SessionTTL          time.Duration
	SessionRefreshAfter time.Duration
	AllowedOrigin       string
	BootstrapAdminCI    int64
	BootstrapAdminName  string
}

// Load reads environment variables and applies safe defaults for low-resource servers.
func Load() (Config, error) {
	cfg := Config{
		BindAddr:            strings.TrimSpace(os.Getenv("BIND_ADDR")),
		Port:                envOrDefault("PORT", "8080"),
		DBPath:              envOrDefault("DB_PATH", "./data/farmacia.db"),
		StaticDir:           envOrDefault("STATIC_DIR", "../frontend/dist"),
		CookieName:          envOrDefault("COOKIE_NAME", "farmacia_session"),
		CookieSecure:        false,
		SessionTTL:          30 * 24 * time.Hour,
		SessionRefreshAfter: 24 * time.Hour,
		AllowedOrigin:       strings.TrimSpace(os.Getenv("ALLOWED_ORIGIN")),
		BootstrapAdminName:  strings.TrimSpace(os.Getenv("BOOTSTRAP_ADMIN_NAME")),
	}

	if raw := strings.TrimSpace(os.Getenv("COOKIE_SECURE")); raw != "" {
		val, err := strconv.ParseBool(raw)
		if err != nil {
			return Config{}, fmt.Errorf("invalid COOKIE_SECURE %q: %w", raw, err)
		}
		cfg.CookieSecure = val
	}

	if raw := strings.TrimSpace(os.Getenv("SESSION_TTL")); raw != "" {
		dur, err := time.ParseDuration(raw)
		if err != nil || dur <= 0 {
			return Config{}, fmt.Errorf("invalid SESSION_TTL %q: expected positive Go duration", raw)
		}
		cfg.SessionTTL = dur
	}

	if raw := strings.TrimSpace(os.Getenv("BOOTSTRAP_ADMIN_CI")); raw != "" {
		ci, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || ci <= 0 {
			return Config{}, fmt.Errorf("invalid BOOTSTRAP_ADMIN_CI %q: expected positive integer", raw)
		}
		cfg.BootstrapAdminCI = ci
		if cfg.BootstrapAdminName == "" {
			return Config{}, errors.New("BOOTSTRAP_ADMIN_NAME is required when BOOTSTRAP_ADMIN_CI is set")
		}
	}

	if cfg.SessionRefreshAfter > cfg.SessionTTL/2 {
		cfg.SessionRefreshAfter = cfg.SessionTTL / 2
	}

	return cfg, nil
}

func envOrDefault(key, fallback string) string {
	if val := strings.TrimSpace(os.Getenv(key)); val != "" {
		return val
	}
	return fallback
}
