package httpapi_test

import (
	"bytes"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/YuuArr/meja-bantu/internal/config"
	"github.com/YuuArr/meja-bantu/internal/httpapi"
)

func serveReq(h http.Handler, req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestSecurityHeaders(t *testing.T) {
	for _, secure := range []bool{false, true} {
		h := httpapi.NewRouter(httpapi.Deps{Config: config.Config{CookieSecure: secure}})
		for _, path := range []string{"/livez", "/", "/api/tidak-ada"} {
			rec := serveReq(h, httptest.NewRequest(http.MethodGet, path, nil))
			if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
				t.Errorf("%s: X-Content-Type-Options = %q", path, got)
			}
			hsts := rec.Header().Get("Strict-Transport-Security")
			if secure && hsts != "max-age=15552000" || !secure && hsts != "" {
				t.Errorf("%s secure=%v: Strict-Transport-Security = %q", path, secure, hsts)
			}
		}
	}
}

// A cross-site form can send text/plain without a preflight; JSON endpoints
// must refuse it.
func TestJSONEndpointsRefuseOtherContentTypes(t *testing.T) {
	// A nil pool panics if a refused request reaches a handler.
	h := httpapi.NewRouter(httpapi.Deps{Config: config.Config{DemoEnabled: true}})
	for _, tc := range []struct{ method, path, contentType string }{
		{http.MethodPost, "/api/login", "text/plain"},
		{http.MethodPost, "/api/login", ""},
		{http.MethodPost, "/api/login/demo", "application/x-www-form-urlencoded"},
		{http.MethodPost, "/api/logout", "multipart/form-data; boundary=x"},
		{http.MethodPatch, "/api/tickets/1", "text/plain;charset=UTF-8"},
		{http.MethodPost, "/agent/heartbeat", "text/plain"},
	} {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(`{"email":"a@b","password":"x"}`))
		if tc.contentType != "" {
			req.Header.Set("Content-Type", tc.contentType)
		}
		rec := serveReq(h, req)
		if rec.Code != http.StatusUnsupportedMediaType {
			t.Errorf("%s %s (%q): status = %d, want 415", tc.method, tc.path, tc.contentType, rec.Code)
		}
	}
}

func TestJSONContentTypeWithCharsetAccepted(t *testing.T) {
	h := httpapi.NewRouter(httpapi.Deps{Config: config.Config{DemoEnabled: true}})
	req := httptest.NewRequest(http.MethodPost, "/api/login/demo", strings.NewReader(`{"role":"root"}`))
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	if rec := serveReq(h, req); rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 from the handler", rec.Code)
	}
}

// The owner checks in the log once that the proxy adds one entry, so that
// rate limits key on the real client; addresses are never logged.
func TestForwardedForLoggedOnce(t *testing.T) {
	var logged bytes.Buffer
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	h := httpapi.NewRouter(httpapi.Deps{Config: config.Config{TrustProxy: true}})
	serveReq(h, httptest.NewRequest(http.MethodGet, "/livez", nil))
	for range 3 {
		req := httptest.NewRequest(http.MethodGet, "/livez", nil)
		req.Header.Set("X-Forwarded-For", "203.0.113.5, 198.51.100.9")
		serveReq(h, req)
	}

	out := logged.String()
	if strings.Count(out, "X-Forwarded-For") != 1 || !strings.Contains(out, "2 entries") {
		t.Fatalf("log = %q, want one line counting 2 entries", out)
	}
	if strings.Contains(out, "203.0.113.5") || strings.Contains(out, "198.51.100.9") {
		t.Fatalf("log leaks an address: %q", out)
	}
}

func TestForwardedForNotLoggedWithoutTrustProxy(t *testing.T) {
	var logged bytes.Buffer
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	h := httpapi.NewRouter(httpapi.Deps{})
	req := httptest.NewRequest(http.MethodGet, "/livez", nil)
	req.Header.Set("X-Forwarded-For", "203.0.113.5")
	serveReq(h, req)
	if strings.Contains(logged.String(), "X-Forwarded-For") {
		t.Fatalf("log = %q", logged.String())
	}
}
