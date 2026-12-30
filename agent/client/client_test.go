package client_test

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/YuuArr/meja-bantu/agent/client"
	"github.com/YuuArr/meja-bantu/agent/collect"
	"github.com/YuuArr/meja-bantu/agent/privacy"
	"github.com/YuuArr/meja-bantu/internal/devices"
)

func newServer(t *testing.T, h http.HandlerFunc) *client.Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return client.New(srv.URL, "secret-key")
}

func reply(status int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}
}

func TestClientSendsBearerKey(t *testing.T) {
	c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/agent/heartbeat" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer secret-key" {
			t.Errorf("Authorization = %q", got)
		}
		if got := r.Header.Get("User-Agent"); got != "agent/0.1.0" {
			t.Errorf("User-Agent = %q", got)
		}
		w.WriteHeader(http.StatusNoContent)
	})

	if err := c.SendHeartbeat(context.Background(), client.Heartbeat{}); err != nil {
		t.Fatal(err)
	}
}

func TestClientEnroll(t *testing.T) {
	c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		var got map[string]string
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Error(err)
		}
		want := map[string]string{"token": "tok", "hostnameAlias": "PC-1", "division": "SDM"}
		if r.URL.Path != "/agent/enroll" || !reflect.DeepEqual(got, want) {
			t.Errorf("%s %v", r.URL.Path, got)
		}
		reply(http.StatusCreated, `{"deviceId":7,"agentKey":"k"}`)(w, r)
	})

	got, err := c.Enroll(context.Background(), "tok", "PC-1", "SDM")

	if err != nil || got != (client.Enrollment{DeviceID: 7, AgentKey: "k"}) {
		t.Fatalf("got %+v, err %v", got, err)
	}
}

func TestClientReportsServerStatus(t *testing.T) {
	c := newServer(t, reply(http.StatusUnauthorized, `{"error":"Token salah."}`))

	_, err := c.Enroll(context.Background(), "tok", "PC-1", "")

	var se *client.StatusError
	if !errors.As(err, &se) || se.Code != 401 || se.Message != "Token salah." {
		t.Fatalf("err = %v", err)
	}
}

func TestClientDoesNotFollowRedirects(t *testing.T) {
	c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/agent/heartbeat" {
			t.Errorf("redirect followed to %s", r.URL.Path)
		}
		http.Redirect(w, r, "/elsewhere", http.StatusTemporaryRedirect)
	})

	if err := c.SendHeartbeat(context.Background(), client.Heartbeat{}); err == nil {
		t.Fatal("no error for a redirect")
	}
}

// runLoop answers heartbeats with statuses in turn and returns the waits.
func runLoop(t *testing.T, statuses []int) ([]time.Duration, []string) {
	t.Helper()
	call := 0
	c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		reply(statuses[call], `{"error":"pesan server"}`)(w, r)
		call++
	})
	var delays []time.Duration
	var logs []string
	c.Loop(context.Background(), client.LoopOptions{
		Collect: func() (client.Heartbeat, error) { return client.Heartbeat{}, nil },
		Wait: func(_ context.Context, d time.Duration) bool {
			delays = append(delays, d)
			return len(delays) < len(statuses)
		},
		Logf: func(format string, args ...any) { logs = append(logs, format) },
	})
	return delays, logs
}

func TestClientBacksOffOnError(t *testing.T) {
	delays, _ := runLoop(t, []int{500, 502, 503, 500, 500, 204, 500})

	m := time.Minute
	want := []time.Duration{m, 2 * m, 4 * m, 5 * m, 5 * m, m, m}
	if !slices.Equal(delays, want) {
		t.Errorf("delays = %v, want %v", delays, want)
	}
}

func TestClientDelaysPerStatus(t *testing.T) {
	m := time.Minute
	for status, want := range map[int][]time.Duration{
		401: {5 * m, 5 * m},
		400: {m, m},
		429: {2 * m, 4 * m},
	} {
		delays, logs := runLoop(t, []int{status, status})
		if !slices.Equal(delays, want) || len(logs) == 0 {
			t.Errorf("status %d: delays = %v, want %v, logs = %v", status, delays, want, logs)
		}
	}
}

func TestLoopBacksOffWhenServerUnreachable(t *testing.T) {
	srv := httptest.NewServer(reply(204, ""))
	srv.Close()
	var delays []time.Duration

	client.New(srv.URL, "k").Loop(context.Background(), client.LoopOptions{
		Collect: func() (client.Heartbeat, error) { return client.Heartbeat{}, nil },
		Wait: func(_ context.Context, d time.Duration) bool {
			delays = append(delays, d)
			return len(delays) < 3
		},
		Logf: func(string, ...any) {},
	})

	if want := []time.Duration{time.Minute, 2 * time.Minute, 4 * time.Minute}; !slices.Equal(delays, want) {
		t.Errorf("delays = %v, want %v", delays, want)
	}
}

func jsonKeys(t *testing.T, v any) []string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var m any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	var keys []string
	var walk func(prefix string, v any)
	walk = func(prefix string, v any) {
		switch x := v.(type) {
		case map[string]any:
			for k, child := range x {
				keys = append(keys, prefix+k)
				walk(prefix+k+".", child)
			}
		case []any:
			for _, child := range x {
				walk(prefix, child)
			}
		}
	}
	walk("", m)
	slices.Sort(keys)
	return slices.Compact(keys)
}

func TestHeartbeatJSONKeysMatchServer(t *testing.T) {
	services := map[string]string{"Spooler": "running"}
	agent := client.Heartbeat{Hostname: "h", Disks: []client.Disk{{}}, Services: services}
	server := devices.Heartbeat{Disks: []devices.Disk{{}}, Services: services}

	if got, want := jsonKeys(t, agent), jsonKeys(t, server); !slices.Equal(got, want) {
		t.Errorf("agent keys %v, server keys %v", got, want)
	}
}

// validate decodes what the agent would send and runs the server's checks.
func validate(t *testing.T, hb client.Heartbeat) devices.Heartbeat {
	t.Helper()
	var got devices.Heartbeat
	c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.ContentLength > 64<<10 {
			t.Errorf("body = %d bytes", r.ContentLength)
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Error(err)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	if err := c.SendHeartbeat(context.Background(), hb); err != nil {
		t.Fatal(err)
	}
	if err := got.Validate(); err != nil {
		t.Errorf("server would refuse: %v", err)
	}
	return got
}

func TestCollectedHeartbeatPassesServerValidation(t *testing.T) {
	hb, err := collect.Collect()
	if err != nil {
		t.Fatal(err)
	}
	validate(t, privacy.Scrub(hb, "PC-1"))
}

func TestOversizedHeartbeatIsClamped(t *testing.T) {
	long := strings.Repeat("é\x00\xff", 300)
	hb := client.Heartbeat{
		OSVersion: long, IPLocal: long,
		CPUPct: math.NaN(), RAMPct: 140, RAMTotalMB: -1, UptimeS: -5, StartupCount: -1,
		Services: map[string]string{},
	}
	for i := range 100 {
		hb.Disks = append(hb.Disks, client.Disk{Mount: long, TotalGB: math.Inf(1), UsedPct: -3})
		hb.Services[strconv.Itoa(i)+long] = long
	}

	got := validate(t, hb)

	if len(got.Disks) != 32 || len(got.Services) != 64 || got.RAMPct != 100 {
		t.Errorf("disks %d, services %d, ram %v", len(got.Disks), len(got.Services), got.RAMPct)
	}
}

func TestParseServerURL(t *testing.T) {
	for in, want := range map[string]string{
		"https://meja.example.com/": "https://meja.example.com",
		"http://localhost:8080":     "http://localhost:8080",
		"http://127.0.0.1:8080":     "http://127.0.0.1:8080",
	} {
		if got, err := client.ParseServerURL(in); err != nil || got != want {
			t.Errorf("%s: %q, %v", in, got, err)
		}
	}
	for _, in := range []string{"", "meja.example.com", "http://meja.example.com", "http://localhost.evil.com",
		"ftp://localhost", "https://u:p@example.com", "https://example.com/?a=1", "https://"} {
		if _, err := client.ParseServerURL(in); err == nil {
			t.Errorf("%q accepted", in)
		}
	}
}

func TestConfigRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	path, err := client.ConfigPath()
	if err != nil || path != filepath.Join(dir, "meja-bantu", "agent.json") {
		t.Fatalf("path = %q, %v", path, err)
	}
	// An older, readable file must not keep its permissions.
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	want := client.Config{Server: "https://x.example", DeviceID: 3, AgentKey: "k", Alias: "PC-1"}

	if err := client.SaveConfig(path, want); err != nil {
		t.Fatal(err)
	}
	got, err := client.LoadConfig(path)

	if err != nil || got != want {
		t.Fatalf("got %+v, %v", got, err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v, %v", info.Mode(), err)
	}
}
