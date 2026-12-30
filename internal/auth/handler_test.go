package auth_test

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/YuuArr/meja-bantu/internal/auth"
	"github.com/YuuArr/meja-bantu/internal/config"
	"github.com/YuuArr/meja-bantu/internal/httpapi"
	"github.com/YuuArr/meja-bantu/internal/testutil"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const password = "kata-sandi-uji"

var secureCfg = config.Config{CookieSecure: true, DemoEnabled: true}

func addUser(t *testing.T, pool *pgxpool.Pool, email, role string, demo bool) int64 {
	t.Helper()
	hash, err := auth.HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	var id int64
	err = pool.QueryRow(context.Background(),
		`INSERT INTO users (email, name, password_hash, role, division, is_demo)
		 VALUES ($1, 'Uji', $2, $3, 'SDM', $4) RETURNING id`,
		email, hash, role, demo).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// app is the real router plus protected routes that only exist in this test.
func app(pool *pgxpool.Pool, cfg config.Config) http.Handler {
	h := auth.NewHandler(pool, cfg)
	ok := func(w http.ResponseWriter, r *http.Request) {
		u, _ := auth.UserFrom(r.Context())
		w.Write([]byte(u.Email))
	}
	r := chi.NewRouter()
	r.Group(func(r chi.Router) {
		r.Use(h.LoadSession, auth.CSRF)
		r.With(auth.RequireUser).Get("/api/uji", ok)
		r.With(auth.RequireUser).Post("/api/uji", ok)
		r.With(auth.RequireUser).Put("/api/uji", ok)
		r.With(auth.RequireUser).Patch("/api/uji", ok)
		r.With(auth.RequireUser).Delete("/api/uji", ok)
		r.With(auth.RequireRole("teknisi", "admin")).Get("/api/staf", ok)
		r.Post("/agent/uji", ok)
	})
	r.Mount("/", httpapi.NewRouter(httpapi.Deps{Pool: pool, Config: cfg}))
	return r
}

type client struct {
	h      http.Handler
	cookie *http.Cookie
	csrf   string
	ip     string
}

func (c *client) do(method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.ip != "" {
		req.RemoteAddr = c.ip + ":1234"
	}
	if c.cookie != nil {
		req.AddCookie(c.cookie)
	}
	if c.csrf != "" {
		req.Header.Set("X-CSRF-Token", c.csrf)
	}
	rec := httptest.NewRecorder()
	c.h.ServeHTTP(rec, req)
	return rec
}

type session struct {
	User      auth.User `json:"user"`
	CSRFToken string    `json:"csrfToken"`
}

func decode(t *testing.T, rec *httptest.ResponseRecorder) session {
	t.Helper()
	var s session
	if err := json.Unmarshal(rec.Body.Bytes(), &s); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	return s
}

func creds(email, pw string) string {
	return `{"email":` + strconv.Quote(email) + `,"password":` + strconv.Quote(pw) + `}`
}

func expect(t *testing.T, rec *httptest.ResponseRecorder, code int) {
	t.Helper()
	if rec.Code != code {
		t.Fatalf("status = %d, want %d (body %q)", rec.Code, code, rec.Body.String())
	}
}

// signIn logs in and keeps the cookie and CSRF token on the returned client.
func signIn(t *testing.T, h http.Handler, email string) *client {
	t.Helper()
	c := &client{h: h}
	rec := c.do(http.MethodPost, "/api/login", creds(email, password))
	expect(t, rec, http.StatusOK)
	c.cookie = rec.Result().Cookies()[0]
	c.csrf = decode(t, rec).CSRFToken
	return c
}

func count(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestLoginThenMe(t *testing.T) {
	pool := testutil.NewDB(t)
	id := addUser(t, pool, "budi@sinar.test", "karyawan", false)
	h := app(pool, secureCfg)

	c := signIn(t, h, "  Budi@Sinar.TEST ")
	rec := c.do(http.MethodGet, "/api/me", "")

	expect(t, rec, http.StatusOK)
	got := decode(t, rec)
	want := auth.User{ID: id, Email: "budi@sinar.test", Name: "Uji", Role: "karyawan", Division: "SDM"}
	if got.User != want || got.CSRFToken == "" || got.CSRFToken != c.csrf {
		t.Fatalf("got %+v", got)
	}
	if strings.Contains(rec.Body.String(), "argon2") {
		t.Fatal("password hash leaked")
	}
}

func TestMeWithoutValidSessionIs401(t *testing.T) {
	pool := testutil.NewDB(t)
	h := app(pool, secureCfg)

	expect(t, (&client{h: h}).do(http.MethodGet, "/api/me", ""), http.StatusUnauthorized)
	forged := &client{h: h, cookie: &http.Cookie{Name: "mb_session", Value: "palsu"}}
	expect(t, forged.do(http.MethodGet, "/api/me", ""), http.StatusUnauthorized)
}

func TestLoginWrongPasswordIs401(t *testing.T) {
	pool := testutil.NewDB(t)
	addUser(t, pool, "budi@sinar.test", "karyawan", false)
	c := &client{h: app(pool, secureCfg)}

	wrong := c.do(http.MethodPost, "/api/login", creds("budi@sinar.test", "salah"))
	unknown := c.do(http.MethodPost, "/api/login", creds("tidakada@sinar.test", password))

	expect(t, wrong, http.StatusUnauthorized)
	expect(t, unknown, http.StatusUnauthorized)
	if wrong.Body.String() != unknown.Body.String() {
		t.Fatal("responses reveal which emails exist")
	}
	if len(wrong.Result().Cookies()) != 0 || count(t, pool, `SELECT count(*) FROM sessions`) != 0 {
		t.Fatal("failed login created a session")
	}
}

func TestLoginRejectsBadBody(t *testing.T) {
	pool := testutil.NewDB(t)
	c := &client{h: app(pool, secureCfg)}

	expect(t, c.do(http.MethodPost, "/api/login", "bukan json"), http.StatusBadRequest)
	expect(t, c.do(http.MethodPost, "/api/login", creds("a@b.test", strings.Repeat("x", 5000))), http.StatusBadRequest)
}

func TestLoginSetsSecureCookie(t *testing.T) {
	pool := testutil.NewDB(t)
	addUser(t, pool, "budi@sinar.test", "karyawan", false)

	for _, secure := range []bool{true, false} {
		c := &client{h: app(pool, config.Config{CookieSecure: secure})}
		rec := c.do(http.MethodPost, "/api/login", creds("budi@sinar.test", password))
		expect(t, rec, http.StatusOK)

		ck := rec.Result().Cookies()[0]
		if ck.Name != "mb_session" || !ck.HttpOnly || ck.SameSite != http.SameSiteLaxMode || ck.Secure != secure || ck.Path != "/" {
			t.Fatalf("cookie = %+v", ck)
		}
		if ck.MaxAge != int((7 * 24 * time.Hour).Seconds()) {
			t.Fatalf("MaxAge = %d", ck.MaxAge)
		}
		hash := sha256.Sum256([]byte(ck.Value))
		n := count(t, pool, `SELECT count(*) FROM sessions WHERE token_hash = $1
			AND expires_at BETWEEN now() + interval '6 days 23 hours' AND now() + interval '7 days 1 minute'`, hash[:])
		if n != 1 {
			t.Fatal("session not stored under the SHA-256 of the token with a 7 day lifetime")
		}
	}
}

func TestExpiredSessionIsRejected(t *testing.T) {
	pool := testutil.NewDB(t)
	addUser(t, pool, "budi@sinar.test", "karyawan", false)
	c := signIn(t, app(pool, secureCfg), "budi@sinar.test")

	if _, err := pool.Exec(context.Background(), `UPDATE sessions SET expires_at = now() - interval '1 second'`); err != nil {
		t.Fatal(err)
	}

	expect(t, c.do(http.MethodGet, "/api/me", ""), http.StatusUnauthorized)
}

func TestPostWithoutCSRFIs403(t *testing.T) {
	pool := testutil.NewDB(t)
	addUser(t, pool, "budi@sinar.test", "karyawan", false)
	c := signIn(t, app(pool, secureCfg), "budi@sinar.test")
	token := c.csrf

	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		for _, bad := range []string{"", "salah"} {
			c.csrf = bad
			expect(t, c.do(method, "/api/uji", ""), http.StatusForbidden)
		}
		c.csrf = token
		expect(t, c.do(method, "/api/uji", ""), http.StatusOK)
	}
	c.csrf = ""
	expect(t, c.do(http.MethodGet, "/api/uji", ""), http.StatusOK)
	expect(t, c.do(http.MethodPost, "/api/logout", ""), http.StatusForbidden)
}

func TestCSRFExemptionsAndAnonymousWrite(t *testing.T) {
	pool := testutil.NewDB(t)
	addUser(t, pool, "budi@sinar.test", "karyawan", false)
	h := app(pool, secureCfg)

	anon := &client{h: h}
	expect(t, anon.do(http.MethodPost, "/api/uji", ""), http.StatusUnauthorized)
	expect(t, anon.do(http.MethodPost, "/agent/uji", ""), http.StatusOK)

	// Logging in again with a live cookie must not need the token.
	c := signIn(t, h, "budi@sinar.test")
	c.csrf = ""
	expect(t, c.do(http.MethodPost, "/api/login", creds("budi@sinar.test", password)), http.StatusOK)
}

func TestLogoutEndsSession(t *testing.T) {
	pool := testutil.NewDB(t)
	addUser(t, pool, "budi@sinar.test", "karyawan", false)
	c := signIn(t, app(pool, secureCfg), "budi@sinar.test")

	rec := c.do(http.MethodPost, "/api/logout", "")

	expect(t, rec, http.StatusNoContent)
	if ck := rec.Result().Cookies()[0]; ck.Name != "mb_session" || ck.MaxAge >= 0 || !ck.HttpOnly || !ck.Secure {
		t.Fatalf("cookie not cleared: %+v", ck)
	}
	expect(t, c.do(http.MethodGet, "/api/me", ""), http.StatusUnauthorized)
	if count(t, pool, `SELECT count(*) FROM sessions`) != 0 {
		t.Fatal("session row kept")
	}
}

func TestRequireRoleBlocksKaryawan(t *testing.T) {
	pool := testutil.NewDB(t)
	addUser(t, pool, "budi@sinar.test", "karyawan", false)
	addUser(t, pool, "tini@sinar.test", "teknisi", false)
	addUser(t, pool, "adi@sinar.test", "admin", false)
	h := app(pool, secureCfg)

	expect(t, (&client{h: h}).do(http.MethodGet, "/api/staf", ""), http.StatusUnauthorized)
	expect(t, signIn(t, h, "budi@sinar.test").do(http.MethodGet, "/api/staf", ""), http.StatusForbidden)
	expect(t, signIn(t, h, "tini@sinar.test").do(http.MethodGet, "/api/staf", ""), http.StatusOK)
	expect(t, signIn(t, h, "adi@sinar.test").do(http.MethodGet, "/api/staf", ""), http.StatusOK)
}

func TestLoginRateLimitAfterFiveFailures(t *testing.T) {
	pool := testutil.NewDB(t)
	addUser(t, pool, "budi@sinar.test", "karyawan", false)
	c := &client{h: app(pool, secureCfg), ip: "203.0.113.5"}
	good, bad := creds("budi@sinar.test", password), creds("budi@sinar.test", "salah")

	for range 4 {
		expect(t, c.do(http.MethodPost, "/api/login", bad), http.StatusUnauthorized)
	}
	// Successful logins do not use up the allowance.
	for range 3 {
		expect(t, c.do(http.MethodPost, "/api/login", good), http.StatusOK)
	}
	expect(t, c.do(http.MethodPost, "/api/login", bad), http.StatusUnauthorized)
	expect(t, c.do(http.MethodPost, "/api/login", bad), http.StatusTooManyRequests)
	expect(t, c.do(http.MethodPost, "/api/login", good), http.StatusTooManyRequests)

	c.ip = "203.0.113.6"
	expect(t, c.do(http.MethodPost, "/api/login", good), http.StatusOK)
}

func TestDemoLogin(t *testing.T) {
	pool := testutil.NewDB(t)
	for _, role := range []string{"karyawan", "teknisi", "admin"} {
		addUser(t, pool, role+"@demo.mejabantu", role, true)
	}
	h := app(pool, secureCfg)

	for _, role := range []string{"karyawan", "teknisi", "admin"} {
		c := &client{h: h}
		rec := c.do(http.MethodPost, "/api/login/demo", `{"role":"`+role+`"}`)
		expect(t, rec, http.StatusOK)
		got := decode(t, rec)
		if got.User.Email != role+"@demo.mejabantu" || got.User.Role != role || !got.User.IsDemo || got.CSRFToken == "" {
			t.Fatalf("got %+v", got)
		}
		c.cookie = rec.Result().Cookies()[0]
		expect(t, c.do(http.MethodGet, "/api/me", ""), http.StatusOK)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_log WHERE action = 'auth.login' AND data->>'demo' = 'true' AND is_demo`); n != 3 {
		t.Fatalf("demo audit rows = %d", n)
	}
	expect(t, (&client{h: h}).do(http.MethodPost, "/api/login/demo", `{"role":"root"}`), http.StatusBadRequest)
}

func TestDemoLoginMissingAccountIs404(t *testing.T) {
	pool := testutil.NewDB(t)
	// Same address but not a demo account: must not be handed out.
	addUser(t, pool, "admin@demo.mejabantu", "admin", false)
	c := &client{h: app(pool, secureCfg)}

	expect(t, c.do(http.MethodPost, "/api/login/demo", `{"role":"admin"}`), http.StatusNotFound)
	expect(t, c.do(http.MethodPost, "/api/login/demo", `{"role":"teknisi"}`), http.StatusNotFound)
}

func TestDemoLoginDisabledWhenDemoOff(t *testing.T) {
	pool := testutil.NewDB(t)
	addUser(t, pool, "admin@demo.mejabantu", "admin", true)
	c := &client{h: app(pool, config.Config{CookieSecure: true})}

	expect(t, c.do(http.MethodPost, "/api/login/demo", `{"role":"admin"}`), http.StatusNotFound)
}

func TestLoginWritesAudit(t *testing.T) {
	pool := testutil.NewDB(t)
	id := addUser(t, pool, "budi@sinar.test", "karyawan", false)

	signIn(t, app(pool, secureCfg), "budi@sinar.test")

	n := count(t, pool, `SELECT count(*) FROM audit_log WHERE actor_id = $1 AND action = 'auth.login' AND target = $2 AND NOT is_demo`,
		id, "user:"+strconv.FormatInt(id, 10))
	if n != 1 {
		t.Fatalf("audit rows = %d", n)
	}
}

func TestDemoLoginRateLimit(t *testing.T) {
	pool := testutil.NewDB(t)
	addUser(t, pool, "admin@demo.mejabantu", "admin", true)
	c := &client{h: app(pool, secureCfg), ip: "203.0.113.5"}
	body := `{"role":"admin"}`

	for range 20 {
		expect(t, c.do(http.MethodPost, "/api/login/demo", body), http.StatusOK)
	}
	expect(t, c.do(http.MethodPost, "/api/login/demo", body), http.StatusTooManyRequests)
	if n := count(t, pool, `SELECT count(*) FROM sessions`); n != 20 {
		t.Fatalf("sessions = %d, want 20", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_log`); n != 20 {
		t.Fatalf("audit rows = %d, want 20", n)
	}

	// Password login has its own allowance, and so does another address.
	expect(t, c.do(http.MethodPost, "/api/login", creds("admin@demo.mejabantu", password)), http.StatusOK)
	c.ip = "203.0.113.6"
	expect(t, c.do(http.MethodPost, "/api/login/demo", body), http.StatusOK)
}

func TestStaffListsAssignableUsersOfSameKind(t *testing.T) {
	pool := testutil.NewDB(t)
	tech := addUser(t, pool, "t@sinar.test", "teknisi", false)
	admin := addUser(t, pool, "a@sinar.test", "admin", false)
	addUser(t, pool, "k@sinar.test", "karyawan", false)
	demo := addUser(t, pool, "d@sinar.test", "teknisi", true)
	h := app(pool, secureCfg)

	for email, want := range map[string]string{
		"t@sinar.test": fmt.Sprintf(`[{"id":%d,"name":"Uji","role":"teknisi"},{"id":%d,"name":"Uji","role":"admin"}]`, tech, admin),
		"d@sinar.test": fmt.Sprintf(`[{"id":%d,"name":"Uji","role":"teknisi"}]`, demo),
	} {
		rec := signIn(t, h, email).do(http.MethodGet, "/api/staff", "")
		expect(t, rec, http.StatusOK)
		if got := strings.TrimSpace(rec.Body.String()); got != want {
			t.Errorf("%s: staff = %s, want %s", email, got, want)
		}
	}
	expect(t, signIn(t, h, "k@sinar.test").do(http.MethodGet, "/api/staff", ""), http.StatusForbidden)
	expect(t, (&client{h: h}).do(http.MethodGet, "/api/staff", ""), http.StatusUnauthorized)
}
