package activity

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type clients int

func (c *clients) ClientCount() int { return int(*c) }

func TestActive(t *testing.T) {
	var n clients
	tr := NewTracker(&n)
	start := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	tr.now = func() time.Time { return start }

	if tr.Active(start) {
		t.Fatal("active before any request")
	}
	n = 1
	if !tr.Active(start) {
		t.Fatal("inactive with a connected client")
	}
	n = 0
	tr.Touch()
	if !tr.Active(start.Add(IdleAfter)) {
		t.Fatal("inactive 15 minutes after a request")
	}
	if tr.Active(start.Add(IdleAfter + time.Second)) {
		t.Fatal("active after the idle window")
	}
}

func TestMiddlewareTouchesOnlyAPIRequests(t *testing.T) {
	var n clients
	for path, want := range map[string]bool{
		"/api/me": true, "/api/ws": true, "/healthz": false, "/agent/heartbeat": false, "/": false,
	} {
		tr := NewTracker(&n)
		served := false
		h := tr.Middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { served = true }))
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, path, nil))
		if !served {
			t.Fatalf("%s: request not passed on", path)
		}
		if got := tr.Active(time.Now()); got != want {
			t.Errorf("%s: active = %v, want %v", path, got, want)
		}
	}
}
