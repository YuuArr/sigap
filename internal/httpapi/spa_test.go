package httpapi_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/YuuArr/meja-bantu/internal/config"
	"github.com/YuuArr/meja-bantu/internal/httpapi"
)

const indexHTML = `<!doctype html><title>Meja Bantu</title><div id="root"></div>`

func staticFS() fstest.MapFS {
	return fstest.MapFS{
		"index.html":           {Data: []byte(indexHTML)},
		"assets/app-1a2b3c.js": {Data: []byte("console.log(1)")},
		"favicon.svg":          {Data: []byte("<svg/>")},
	}
}

func serve(t *testing.T, d httpapi.Deps, method, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	httpapi.NewRouter(d).ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	return rec
}

func TestSPAFallbackServesIndex(t *testing.T) {
	d := httpapi.Deps{Static: staticFS()}
	for _, path := range []string{"/", "/masuk", "/tiket/12", "/perangkat/3", "/admin/token"} {
		rec := serve(t, d, http.MethodGet, path)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status = %d, want 200", path, rec.Code)
		}
		if rec.Body.String() != indexHTML {
			t.Fatalf("%s: body = %q, want index.html", path, rec.Body.String())
		}
		if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/html") {
			t.Fatalf("%s: Content-Type = %q", path, got)
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-cache" {
			t.Fatalf("%s: Cache-Control = %q, want no-cache", path, got)
		}
	}
}

func TestSPAServesHashedAssetsWithLongCache(t *testing.T) {
	rec := serve(t, httpapi.Deps{Static: staticFS()}, http.MethodGet, "/assets/app-1a2b3c.js")
	if rec.Code != http.StatusOK || rec.Body.String() != "console.log(1)" {
		t.Fatalf("status = %d, body = %q", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); got != "public, max-age=31536000, immutable" {
		t.Fatalf("Cache-Control = %q", got)
	}
	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/javascript") {
		t.Fatalf("Content-Type = %q", got)
	}
}

func TestSPAMissingAssetIs404(t *testing.T) {
	rec := serve(t, httpapi.Deps{Static: staticFS()}, http.MethodGet, "/assets/hilang-000.js")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}

func TestSPAWithoutBuildServesPlaceholder(t *testing.T) {
	for _, d := range []httpapi.Deps{{}, {Static: fstest.MapFS{".gitkeep": {}}}} {
		rec := serve(t, d, http.MethodGet, "/")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		if !strings.Contains(rec.Body.String(), "Frontend belum dibangun") {
			t.Fatalf("body = %q", rec.Body.String())
		}
	}
}

func TestSPAOnlyAnswersGet(t *testing.T) {
	rec := serve(t, httpapi.Deps{Static: staticFS()}, http.MethodPost, "/tiket")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", rec.Code)
	}
}

func assertJSON404(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type = %q", got)
	}
	var body struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Error == "" {
		t.Fatalf("body = %q (%v)", rec.Body.String(), err)
	}
}

func TestUnknownAPIRouteIs404JSON(t *testing.T) {
	d := httpapi.Deps{Static: staticFS()}
	for _, path := range []string{"/api/tidak-ada", "/api", "/agent/tidak-ada"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			assertJSON404(t, serve(t, d, method, path))
		}
	}
}

func TestConfigReportsDemo(t *testing.T) {
	for _, demo := range []bool{true, false} {
		rec := serve(t, httpapi.Deps{Config: config.Config{DemoEnabled: demo}}, http.MethodGet, "/api/config")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		var body struct {
			Demo *bool `json:"demo"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Demo == nil || *body.Demo != demo {
			t.Fatalf("demo=%v: body = %q", demo, rec.Body.String())
		}
	}
}
