package httpapi_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/YuuArr/meja-bantu/internal/activity"
	"github.com/YuuArr/meja-bantu/internal/auth"
	"github.com/YuuArr/meja-bantu/internal/config"
	"github.com/YuuArr/meja-bantu/internal/httpapi"
	"github.com/YuuArr/meja-bantu/internal/realtime"
	"github.com/YuuArr/meja-bantu/internal/testutil"
	"github.com/coder/websocket"
	"github.com/jackc/pgx/v5/pgxpool"
)

// signIn creates a karyawan and returns a session cookie for it.
func signIn(t *testing.T, ctx context.Context, pool *pgxpool.Pool, url string) *http.Cookie {
	t.Helper()
	hash, err := auth.HashPassword("kata-sandi-uji")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO users (email, name, password_hash, role) VALUES ('a@uji', 'Uji', $1, 'karyawan')`, hash); err != nil {
		t.Fatal(err)
	}
	res, err := http.Post(url+"/api/login", "application/json",
		strings.NewReader(`{"email":"a@uji","password":"kata-sandi-uji"}`))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK || len(res.Cookies()) != 1 {
		t.Fatalf("login: status = %d", res.StatusCode)
	}
	return res.Cookies()[0]
}

func get(t *testing.T, url string, cookie *http.Cookie) int {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	return res.StatusCode
}

// Requests nobody signed in for, and sockets of revoked sessions, must not keep
// the background jobs (and so the database) awake.
func TestOnlySignedInUseKeepsServerActive(t *testing.T) {
	pool := testutil.NewDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	hub := realtime.NewHub()
	hub.SetMaxAge(300 * time.Millisecond)
	tracker := activity.NewTracker(hub)
	srv := httptest.NewServer(httpapi.NewRouter(httpapi.Deps{Pool: pool, Config: config.Config{}, Hub: hub, Activity: tracker}))
	defer srv.Close()
	later := func() time.Time { return time.Now().Add(activity.IdleAfter + time.Minute) }

	for _, path := range []string{"/api/config", "/api/me", "/api/tickets", "/livez", "/agent/heartbeat"} {
		get(t, srv.URL+path, nil)
	}
	if tracker.Active(time.Now()) {
		t.Fatal("anonymous requests made the server active")
	}

	cookie := signIn(t, ctx, pool, srv.URL)
	if tracker.Active(time.Now()) {
		t.Fatal("login alone made the server active")
	}
	if code := get(t, srv.URL+"/api/me", cookie); code != http.StatusOK {
		t.Fatalf("me: %d", code)
	}
	if !tracker.Active(time.Now()) {
		t.Fatal("signed-in request did not make the server active")
	}

	conn, _, err := websocket.Dial(ctx, srv.URL+"/api/ws",
		&websocket.DialOptions{HTTPHeader: http.Header{"Cookie": {cookie.String()}}})
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.CloseNow()
	if !tracker.Active(later()) {
		t.Fatal("open socket did not keep the server active")
	}

	if _, err := pool.Exec(ctx, `DELETE FROM sessions`); err != nil {
		t.Fatal(err)
	}
	if _, _, err := conn.Read(ctx); err == nil {
		t.Fatal("socket of a revoked session stayed open")
	}
	for hub.ClientCount() != 0 {
		if ctx.Err() != nil {
			t.Fatal("socket not removed")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if _, res, err := websocket.Dial(ctx, srv.URL+"/api/ws",
		&websocket.DialOptions{HTTPHeader: http.Header{"Cookie": {cookie.String()}}}); err == nil || res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("reconnect with revoked session: err = %v", err)
	}
	if tracker.Active(later()) {
		t.Fatal("server still active after the idle window")
	}
}
