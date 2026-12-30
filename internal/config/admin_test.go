package config_test

import (
	"testing"

	"github.com/YuuArr/meja-bantu/internal/config"
)

func TestLoadAdminBootstrap(t *testing.T) {
	for name, tc := range map[string]struct {
		email, password string
		ok              bool
	}{
		"unset":          {"", "", true},
		"both":           {"a@contoh.test", "kata-sandi-panjang", true},
		"no password":    {"a@contoh.test", "", false},
		"no email":       {"", "kata-sandi-panjang", false},
		"short password": {"a@contoh.test", "pendek", false},
		"not an email":   {"pemilik", "kata-sandi-panjang", false},
		// The nightly reset owns this domain.
		"demo domain": {"admin@demo.mejabantu", "kata-sandi-panjang", false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("DATABASE_URL", "postgres://localhost/x")
			t.Setenv("SESSION_KEY", "0123456789012345678901234567890123456789")
			t.Setenv("ADMIN_EMAIL", tc.email)
			t.Setenv("ADMIN_PASSWORD", tc.password)

			cfg, err := config.Load()

			if (err == nil) != tc.ok {
				t.Fatalf("Load error = %v, want ok %v", err, tc.ok)
			}
			if tc.ok && (cfg.AdminEmail != tc.email || cfg.AdminPassword != tc.password) {
				t.Fatalf("admin = %q, %q", cfg.AdminEmail, cfg.AdminPassword)
			}
		})
	}
}
