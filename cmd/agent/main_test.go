package main

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/YuuArr/meja-bantu/agent/client"
)

func runCLI(t *testing.T, args ...string) (int, string) {
	t.Helper()
	var out bytes.Buffer
	code := run(context.Background(), args, &out)
	return code, out.String()
}

func enrollServer(t *testing.T, status int) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"deviceId":5,"agentKey":"kunci","error":"x"}`))
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func loadSaved(t *testing.T) (client.Config, error) {
	t.Helper()
	path, err := client.ConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	return client.LoadConfig(path)
}

func TestEnrollSavesConfigWithRandomAlias(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	server := enrollServer(t, http.StatusCreated)

	code, out := runCLI(t, "enroll", "--server", server, "--token", "t", "--division", "Operasional")

	cfg, err := loadSaved(t)
	if code != 0 || err != nil || cfg.DeviceID != 5 || cfg.AgentKey != "kunci" || cfg.Server != server {
		t.Fatalf("code %d, cfg %+v, %v: %s", code, cfg, err, out)
	}
	if !regexp.MustCompile(`^PC-[0-9A-F]{6}$`).MatchString(cfg.Alias) {
		t.Errorf("alias = %q", cfg.Alias)
	}
	if strings.Contains(out, "kunci") {
		t.Error("agent key printed")
	}
}

func TestEnrollKeepsGivenAlias(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	runCLI(t, "enroll", "--server", enrollServer(t, 201), "--token", "t", "--alias", "Laptop Yudis")

	if cfg, err := loadSaved(t); err != nil || cfg.Alias != "Laptop Yudis" {
		t.Errorf("alias = %q, %v", cfg.Alias, err)
	}
}

func TestEnrollFailures(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	for name, tc := range map[string]struct {
		args []string
		want string
	}{
		"bad token":    {[]string{"--server", enrollServer(t, 401), "--token", "t"}, "Token pendaftaran tidak valid atau kedaluwarsa"},
		"server error": {[]string{"--server", enrollServer(t, 500), "--token", "t"}, "500"},
		"plain http":   {[]string{"--server", "http://example.com", "--token", "t"}, "https://"},
		"no token":     {[]string{"--server", "https://example.com"}, "--token"},
	} {
		code, out := runCLI(t, append([]string{"enroll"}, tc.args...)...)
		if code == 0 || !strings.Contains(out, tc.want) {
			t.Errorf("%s: code %d: %s", name, code, out)
		}
	}
	if _, err := loadSaved(t); err == nil {
		t.Error("config saved after a failed enrollment")
	}
}

func TestRunWithoutEnrollment(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	code, out := runCLI(t, "run")

	if code == 0 || !strings.Contains(out, "enroll") {
		t.Errorf("code %d: %s", code, out)
	}
}
