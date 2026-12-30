package httpapi_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/YuuArr/meja-bantu/internal/auth"
	"github.com/YuuArr/meja-bantu/internal/config"
	"github.com/YuuArr/meja-bantu/internal/httpapi"
	"github.com/YuuArr/meja-bantu/internal/realtime"
	"github.com/YuuArr/meja-bantu/internal/testutil"
	"github.com/coder/websocket"
)

func TestWebSocketUsesSession(t *testing.T) {
	pool := testutil.NewDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	hash, err := auth.HashPassword("kata-sandi-uji")
	if err != nil {
		t.Fatal(err)
	}
	var id int64
	if err := pool.QueryRow(ctx,
		`INSERT INTO users (email, name, password_hash, role, division) VALUES ('a@uji', 'Uji', $1, 'karyawan', 'SDM') RETURNING id`,
		hash).Scan(&id); err != nil {
		t.Fatal(err)
	}

	hub := realtime.NewHub()
	srv := httptest.NewServer(httpapi.NewRouter(httpapi.Deps{Pool: pool, Config: config.Config{}, Hub: hub}))
	defer srv.Close()

	_, res, err := websocket.Dial(ctx, srv.URL+"/api/ws", nil)
	if err == nil || res == nil || res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("anonymous: response = %v, err = %v, want 401", res, err)
	}

	login, err := http.Post(srv.URL+"/api/login", "application/json",
		strings.NewReader(`{"email":"a@uji","password":"kata-sandi-uji"}`))
	if err != nil {
		t.Fatal(err)
	}
	login.Body.Close()
	if login.StatusCode != http.StatusOK || len(login.Cookies()) != 1 {
		t.Fatalf("login: status = %d, cookies = %d", login.StatusCode, len(login.Cookies()))
	}

	conn, _, err := websocket.Dial(ctx, srv.URL+"/api/ws",
		&websocket.DialOptions{HTTPHeader: http.Header{"Cookie": {login.Cookies()[0].String()}}})
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.CloseNow()

	hub.Publish(realtime.Event{Type: "ticket.updated", Audience: realtime.Audience{UserID: id}})

	_, data, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if got, want := string(data), `{"type":"ticket.updated","data":null}`; got != want {
		t.Fatalf("message = %s, want %s", got, want)
	}
}
