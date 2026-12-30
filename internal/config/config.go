// Package config reads server settings from environment variables.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

const (
	defaultPort      = "8080"
	minSessionKeyLen = 32
	minAdminPassLen  = 12
	demoEmailDomain  = "@demo.sigap"
)

type Config struct {
	Port         string
	DatabaseURL  string
	SessionKey   []byte
	BaseURL      string
	DemoEnabled  bool
	CookieSecure bool
	TrustProxy   bool
	// ProxyHops is how many proxies in front of the server append to
	// X-Forwarded-For (PROXY_HOPS, 1 to 5, default 1).
	ProxyHops int
	// AdminEmail and AdminPassword create the owner's admin account at startup;
	// both are empty when it is not wanted.
	AdminEmail    string
	AdminPassword string
}

// Load reads the environment. DATABASE_URL and SESSION_KEY are required.
// CookieSecure is on unless COOKIE_SECURE=false (plain-HTTP local development).
// TRUST_PROXY=true makes the client address come from X-Forwarded-For.
// ADMIN_EMAIL and ADMIN_PASSWORD are optional but go together.
func Load() (Config, error) {
	c := Config{
		Port:        os.Getenv("PORT"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
		SessionKey:  []byte(os.Getenv("SESSION_KEY")),
		BaseURL:     os.Getenv("BASE_URL"),

		AdminEmail:    strings.TrimSpace(os.Getenv("ADMIN_EMAIL")),
		AdminPassword: os.Getenv("ADMIN_PASSWORD"),
	}
	if c.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is required")
	}
	if len(c.SessionKey) < minSessionKeyLen {
		return Config{}, fmt.Errorf("SESSION_KEY must be at least %d bytes", minSessionKeyLen)
	}
	if err := checkAdmin(c.AdminEmail, c.AdminPassword); err != nil {
		return Config{}, err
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
	if c.ProxyHops, err = envProxyHops(); err != nil {
		return Config{}, err
	}
	return c, nil
}

func checkAdmin(email, password string) error {
	switch {
	case email == "" && password == "":
		return nil
	case email == "" || password == "":
		return errors.New("ADMIN_EMAIL and ADMIN_PASSWORD must be set together")
	case !strings.Contains(email, "@"):
		return errors.New("ADMIN_EMAIL must be an email address")
	case strings.HasSuffix(strings.ToLower(email), demoEmailDomain):
		return fmt.Errorf("ADMIN_EMAIL must not end in %s", demoEmailDomain)
	case len(password) < minAdminPassLen:
		return fmt.Errorf("ADMIN_PASSWORD must be at least %d characters", minAdminPassLen)
	}
	return nil
}

func envProxyHops() (int, error) {
	raw := os.Getenv("PROXY_HOPS")
	if raw == "" {
		return 1, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 || n > maxProxyHops {
		return 0, fmt.Errorf("PROXY_HOPS must be a number from 1 to %d, got %q", maxProxyHops, raw)
	}
	return n, nil
}

const maxProxyHops = 5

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
