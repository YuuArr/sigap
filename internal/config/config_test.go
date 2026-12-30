package config_test

import (
	"strings"
	"testing"

	"github.com/YuuArr/sigap/internal/config"
)

const testKey = "0123456789abcdef0123456789abcdef"

func setEnv(t *testing.T, env map[string]string) {
	t.Helper()
	for _, k := range []string{"PORT", "DATABASE_URL", "SESSION_KEY", "BASE_URL", "DEMO_ENABLED", "COOKIE_SECURE", "TRUST_PROXY"} {
		t.Setenv(k, env[k])
	}
}

func TestLoadRequiresDatabaseURL(t *testing.T) {
	setEnv(t, map[string]string{"SESSION_KEY": testKey})

	_, err := config.Load()

	if err == nil || !strings.Contains(err.Error(), "DATABASE_URL") {
		t.Fatalf("want DATABASE_URL error, got %v", err)
	}
}

func TestLoadRejectsShortSessionKey(t *testing.T) {
	for _, key := range []string{"", testKey[:31]} {
		setEnv(t, map[string]string{"DATABASE_URL": "postgres://x", "SESSION_KEY": key})

		_, err := config.Load()

		if err == nil || !strings.Contains(err.Error(), "SESSION_KEY") {
			t.Fatalf("key length %d: want SESSION_KEY error, got %v", len(key), err)
		}
	}
}

func TestLoadDefaults(t *testing.T) {
	setEnv(t, map[string]string{"DATABASE_URL": "postgres://x", "SESSION_KEY": testKey})

	c, err := config.Load()

	if err != nil {
		t.Fatal(err)
	}
	if c.Port != "8080" || c.BaseURL != "http://localhost:8080" || c.DemoEnabled || !c.CookieSecure || c.TrustProxy {
		t.Fatalf("unexpected defaults: port=%q base=%q demo=%v secure=%v", c.Port, c.BaseURL, c.DemoEnabled, c.CookieSecure)
	}
	if c.DatabaseURL != "postgres://x" || string(c.SessionKey) != testKey {
		t.Fatal("DATABASE_URL or SESSION_KEY not loaded")
	}
}

func TestLoadReadsOverrides(t *testing.T) {
	setEnv(t, map[string]string{
		"DATABASE_URL": "postgres://x", "SESSION_KEY": testKey, "PORT": "9000",
		"BASE_URL": "https://example.test", "DEMO_ENABLED": "true", "COOKIE_SECURE": "false",
		"TRUST_PROXY": "true",
	})

	c, err := config.Load()

	if err != nil {
		t.Fatal(err)
	}
	if c.Port != "9000" || c.BaseURL != "https://example.test" || !c.DemoEnabled || c.CookieSecure || !c.TrustProxy {
		t.Fatalf("overrides ignored: port=%q base=%q demo=%v secure=%v", c.Port, c.BaseURL, c.DemoEnabled, c.CookieSecure)
	}
}

func TestLoadRejectsInvalidBool(t *testing.T) {
	setEnv(t, map[string]string{"DATABASE_URL": "postgres://x", "SESSION_KEY": testKey, "DEMO_ENABLED": "ya"})

	_, err := config.Load()

	if err == nil || !strings.Contains(err.Error(), "DEMO_ENABLED") {
		t.Fatalf("want DEMO_ENABLED error, got %v", err)
	}
}

func TestProxyHops(t *testing.T) {
	setEnv(t, map[string]string{"DATABASE_URL": "postgres://x", "SESSION_KEY": testKey})
	t.Setenv("PROXY_HOPS", "")
	cfg, err := config.Load()
	if err != nil || cfg.ProxyHops != 1 {
		t.Fatalf("default: %v %d", err, cfg.ProxyHops)
	}
	t.Setenv("PROXY_HOPS", "2")
	if cfg, err = config.Load(); err != nil || cfg.ProxyHops != 2 {
		t.Fatalf("two: %v %d", err, cfg.ProxyHops)
	}
	for _, bad := range []string{"0", "6", "dua"} {
		t.Setenv("PROXY_HOPS", bad)
		if _, err := config.Load(); err == nil {
			t.Fatalf("PROXY_HOPS=%s accepted", bad)
		}
	}
}
