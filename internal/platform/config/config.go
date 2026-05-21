// Package config loads runtime configuration from environment variables.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Port                string
	Env                 string
	DatabaseURL         string
	SessionCookieSecure bool
}

func (c *Config) IsDev() bool { return c.Env == "development" }

func Load() (*Config, error) {
	c := &Config{
		Port:        getenv("PORT", "8080"),
		Env:         getenv("ENV", "development"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
	}
	if c.DatabaseURL == "" {
		return nil, fmt.Errorf("config: DATABASE_URL is required")
	}
	secure, err := strconv.ParseBool(getenv("SESSION_COOKIE_SECURE", "false"))
	if err != nil {
		return nil, fmt.Errorf("config: invalid SESSION_COOKIE_SECURE: %w", err)
	}
	c.SessionCookieSecure = secure
	c.Env = strings.ToLower(c.Env)
	return c, nil
}

func getenv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}
