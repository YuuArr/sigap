package httpapi_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/YuuArr/meja-bantu/internal/httpapi"
	"github.com/YuuArr/meja-bantu/internal/testutil"
	"github.com/jackc/pgx/v5/pgxpool"
)

func getHealthz(pool *pgxpool.Pool) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	httpapi.NewRouter(httpapi.Deps{Pool: pool}).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	return rec
}

func assertHealth(t *testing.T, rec *httptest.ResponseRecorder, code int, body string) {
	t.Helper()
	if rec.Code != code {
		t.Fatalf("status = %d, want %d", rec.Code, code)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != body {
		t.Fatalf("body = %s, want %s", got, body)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type = %q", got)
	}
}

func TestHealthzUp(t *testing.T) {
	pool := testutil.NewDB(t)

	assertHealth(t, getHealthz(pool), http.StatusOK, `{"ok":true,"db":"up"}`)
}

func TestHealthzDown(t *testing.T) {
	pool := testutil.NewDB(t)
	pool.Close()

	assertHealth(t, getHealthz(pool), http.StatusServiceUnavailable, `{"ok":false,"db":"down"}`)
}

// Uptime pings must not wake a suspended database.
func TestLivezIgnoresDatabase(t *testing.T) {
	rec := httptest.NewRecorder()
	// A nil pool panics if the handler touches the database.
	httpapi.NewRouter(httpapi.Deps{}).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/livez", nil))

	assertHealth(t, rec, http.StatusOK, `{"ok":true}`)
}
