// Package config reads server settings from environment variables.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
)

const (
	defaultPort      = "8080"
	minSessionKeyLen = 32
)

type Config struct {
	Port         string
	DatabaseURL  string
	SessionKey   []byte
	BaseURL      string
	DemoEnabled  bool
	CookieSecure bool
	TrustProxy   bool
}

// Load reads the environment. DATABASE_URL and SESSION_KEY are required.
// CookieSecure is on unless COOKIE_SECURE=false (plain-HTTP local development).
// TRUST_PROXY=true makes the client address come from X-Forwarded-For.
func Load() (Config, error) {
	c := Config{
		Port:        os.Getenv("PORT"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
		SessionKey:  []byte(os.Getenv("SESSION_KEY")),
		BaseURL:     os.Getenv("BASE_URL"),
	}
	if c.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is required")
	}
	if len(c.SessionKey) < minSessionKeyLen {
		return Config{}, fmt.Errorf("SESSION_KEY must be at least %d bytes", minSessionKeyLen)
	}
	if c.Port == "" {
		c.Port = defaultPort
	}
	if c.BaseURL == "" {
		c.BaseURL = "http://localhost:" + c.Port
	}

	var err error
	if c.DemoEnabled, err = envBool("DEMO_ENABLED", false); err != nil {
		return Config{}, err
	}
	if c.CookieSecure, err = envBool("COOKIE_SECURE", true); err != nil {
		return Config{}, err
	}
	if c.TrustProxy, err = envBool("TRUST_PROXY", false); err != nil {
		return Config{}, err
	}
	return c, nil
}

func envBool(name string, fallback bool) (bool, error) {
	raw := os.Getenv(name)
	if raw == "" {
		return fallback, nil
	}
	v, err := strconv.ParseBool(raw)
	if err != nil {
		return false, fmt.Errorf("%s must be true or false, got %q", name, raw)
	}
	return v, nil
}
