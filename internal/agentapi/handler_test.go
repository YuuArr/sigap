package agentapi_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/YuuArr/sigap/internal/agentapi"
	"github.com/YuuArr/sigap/internal/auth"
	"github.com/YuuArr/sigap/internal/config"
	"github.com/YuuArr/sigap/internal/httpapi"
	"github.com/YuuArr/sigap/internal/realtime"
	"github.com/YuuArr/sigap/internal/testutil"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type recorder struct{ events []realtime.Event }

func (r *recorder) Publish(ev realtime.Event) { r.events = append(r.events, ev) }

type env struct {
	t    *testing.T
	pool *pgxpool.Pool
	h    http.Handler
	pub  *recorder
}

func newEnv(t *testing.T) *env {
	t.Helper()
	pool := testutil.NewDB(t)
	e := &env{t: t, pool: pool, pub: &recorder{}}
	authHandler := auth.NewHandler(pool, config.Config{})
	agent := agentapi.NewHandler(pool, config.Config{}, e.pub)
	r := chi.NewRouter()
	agent.AgentRoutes(r)
	r.Group(func(api chi.Router) {
		api.Use(authHandler.LoadSession, auth.CSRF)
		authHandler.Routes(api)
		agent.Routes(api)
	})
	e.h = r
	return e
}

func (e *env) do(req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return rec
}

// post sends an agent request; key is omitted when empty.
func (e *env) post(path, key, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	return e.do(req)
}

func expect(t *testing.T, rec *httptest.ResponseRecorder, code int) {
	t.Helper()
	if rec.Code != code {
		t.Fatalf("status = %d, want %d (body %q)", rec.Code, code, rec.Body.String())
	}
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	return v
}

func (e *env) query(dst any, sql string, args ...any) {
	e.t.Helper()
	if err := e.pool.QueryRow(context.Background(), sql, args...).Scan(dst); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) count(table string) (n int) {
	e.t.Helper()
	e.query(&n, `SELECT count(*) FROM `+table)
	return n
}

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.pool.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatal(err)
	}
}

func hash(s string) []byte {
	sum := sha256.Sum256([]byte(s))
	return sum[:]
}

func (e *env) addToken(token string, expiresIn time.Duration, revoked bool) {
	e.t.Helper()
	e.exec(`INSERT INTO enroll_tokens (token_hash, label, expires_at, revoked) VALUES ($1, 'uji', $2, $3)`,
		hash(token), time.Now().Add(expiresIn), revoked)
}

type enrolled struct {
	DeviceID int64  `json:"deviceId"`
	AgentKey string `json:"agentKey"`
}

func (e *env) enroll() enrolled {
	e.t.Helper()
	e.addToken("token-uji", time.Hour, false)
	rec := e.post("/agent/enroll", "", `{"token":"token-uji","hostnameAlias":"PC-01","division":"Keuangan"}`)
	expect(e.t, rec, http.StatusCreated)
	return decode[enrolled](e.t, rec)
}

const beat = `{"osVersion":"Windows 11","ipLocal":"192.168.1.7","cpuPct":20,"ramPct":50,"ramTotalMb":8192,
"disks":[{"mount":"C:","totalGb":256,"usedPct":93.5},{"mount":"D:","totalGb":500,"usedPct":10}],
"uptimeS":3600,"startupCount":5,"services":{"Spooler":"running"},"fieldBaru":true}`

func TestEnrollWithExpiredToken401(t *testing.T) {
	e := newEnv(t)
	e.addToken("lama", -time.Minute, false)
	e.addToken("dicabut", time.Hour, true)

	for _, token := range []string{"lama", "dicabut", "tidak-ada", ""} {
		rec := e.post("/agent/enroll", "", `{"token":"`+token+`","hostnameAlias":"PC","division":"SDM"}`)
		expect(t, rec, http.StatusUnauthorized)
	}
	if n := e.count("devices"); n != 0 {
		t.Fatalf("devices = %d", n)
	}
}

func TestEnrollReturnsKeyStoredHashed(t *testing.T) {
	e := newEnv(t)

	got := e.enroll()

	if raw, err := base64.RawURLEncoding.DecodeString(got.AgentKey); err != nil || len(raw) != 32 {
		t.Fatalf("agent key %q: %d bytes, err %v", got.AgentKey, len(raw), err)
	}
	var ok bool
	e.query(&ok, `SELECT agent_key_hash = $2 AND NOT is_simulated AND alias = 'PC-01'
		AND hostname_alias = 'PC-01' AND division = 'Keuangan' FROM devices WHERE id = $1`,
		got.DeviceID, hash(got.AgentKey))
	if !ok {
		t.Fatal("device row wrong")
	}
	var target string
	e.query(&target, `SELECT target FROM audit_log WHERE action = 'agent.enroll'`)
	if target != "device:"+strconv.FormatInt(got.DeviceID, 10) {
		t.Fatalf("audit target = %q", target)
	}

	// A token enrolls one PC only; it is marked used with that device.
	e.query(&ok, `SELECT used_at IS NOT NULL AND used_device_id = $2 FROM enroll_tokens WHERE token_hash = $1`,
		hash("token-uji"), got.DeviceID)
	if !ok {
		t.Fatal("token not marked used")
	}
	expect(t, e.post("/agent/enroll", "", `{"token":"token-uji","hostnameAlias":"PC-02"}`), http.StatusUnauthorized)
	if n := e.count("devices"); n != 1 {
		t.Fatalf("devices = %d", n)
	}
}

// Two agents racing with one token: exactly one of them gets a device.
func TestEnrollTokenSingleUseUnderRace(t *testing.T) {
	e := newEnv(t)
	e.addToken("balapan", time.Hour, false)

	codes := make(chan int, 2)
	for i := range 2 {
		go func() {
			req := httptest.NewRequest(http.MethodPost, "/agent/enroll",
				strings.NewReader(`{"token":"balapan","hostnameAlias":"PC-`+strconv.Itoa(i)+`"}`))
			req.RemoteAddr = "192.0.2." + strconv.Itoa(i+1) + ":1234"
			codes <- e.do(req).Code
		}()
	}
	got := []int{<-codes, <-codes}
	slices.Sort(got)
	if !slices.Equal(got, []int{http.StatusCreated, http.StatusUnauthorized}) {
		t.Fatalf("codes = %v", got)
	}
	if n := e.count("devices"); n != 1 {
		t.Fatalf("devices = %d", n)
	}
}

func TestEnrollValidation(t *testing.T) {
	e := newEnv(t)
	e.addToken("t", time.Hour, false)
	long := strings.Repeat("a", 65)

	for _, body := range []string{
		`{`,
		`{"token":"t","hostnameAlias":"  "}`,
		`{"token":"t","hostnameAlias":"` + long + `"}`,
		`{"token":"t","hostnameAlias":"PC","division":"` + long + `"}`,
		`{"token":"t","hostnameAlias":"PC\u0000"}`,
	} {
		expect(t, e.post("/agent/enroll", "", body), http.StatusBadRequest)
	}
	if n := e.count("devices"); n != 0 {
		t.Fatalf("devices = %d", n)
	}
}

func TestEnrollRateLimitedPerIP(t *testing.T) {
	e := newEnv(t)
	body := `{"token":"salah","hostnameAlias":"PC"}`
	for range 10 {
		expect(t, e.post("/agent/enroll", "", body), http.StatusUnauthorized)
	}

	expect(t, e.post("/agent/enroll", "", body), http.StatusTooManyRequests)

	other := httptest.NewRequest(http.MethodPost, "/agent/enroll", strings.NewReader(body))
	other.RemoteAddr = "203.0.113.9:1234"
	expect(t, e.do(other), http.StatusUnauthorized)
}

func TestHeartbeatStores(t *testing.T) {
	e := newEnv(t)
	d := e.enroll()

	expect(t, e.post("/agent/heartbeat", d.AgentKey, beat), http.StatusNoContent)

	var ok bool
	e.query(&ok, `SELECT d.last_seen_at IS NOT NULL AND d.os_version = 'Windows 11' AND m.cpu_pct = 20
		AND m.services->>'Spooler' = 'running' AND m.disks->0->>'mount' = 'C:'
		FROM devices d JOIN device_metrics m ON m.device_id = d.id WHERE d.id = $1`, d.DeviceID)
	if !ok {
		t.Fatal("heartbeat not stored")
	}
}

func TestHeartbeatUnknownKey401(t *testing.T) {
	e := newEnv(t)
	e.enroll()

	expect(t, e.post("/agent/heartbeat", "kunci-salah", beat), http.StatusUnauthorized)
	expect(t, e.post("/agent/heartbeat", "", beat), http.StatusUnauthorized)
	basic := httptest.NewRequest(http.MethodPost, "/agent/heartbeat", strings.NewReader(beat))
	basic.Header.Set("Authorization", "Basic abc")
	expect(t, e.do(basic), http.StatusUnauthorized)

	if n := e.count("device_metrics"); n != 0 || len(e.pub.events) != 0 {
		t.Fatalf("rows = %d, events = %d", n, len(e.pub.events))
	}
}

func (e *env) expectNothingStored() {
	e.t.Helper()
	var seen int
	e.query(&seen, `SELECT count(*) FROM devices WHERE last_seen_at IS NOT NULL`)
	if n := e.count("device_metrics"); n != 0 || seen != 0 || len(e.pub.events) != 0 {
		e.t.Fatalf("rows = %d, seen = %d, events = %d", n, seen, len(e.pub.events))
	}
}

func TestHeartbeatOversized400(t *testing.T) {
	e := newEnv(t)
	d := e.enroll()
	pad := strings.Repeat(" ", 64<<10)

	for _, body := range []string{
		`{"osVersion":"` + strings.Repeat("a", 64<<10) + `"}`,
		beat + pad,
		`{`, `null`, `[]`, beat + `x`, `{"cpuPct":"tinggi"}`,
	} {
		expect(t, e.post("/agent/heartbeat", d.AgentKey, body), http.StatusBadRequest)
	}
	e.expectNothingStored()
}

func TestHeartbeatNegativeValues400(t *testing.T) {
	e := newEnv(t)
	d := e.enroll()

	for _, body := range []string{
		`{"cpuPct":-1}`, `{"ramPct":101}`, `{"ramTotalMb":-1}`, `{"uptimeS":-1}`, `{"startupCount":-1}`,
		`{"disks":[{"usedPct":-1}]}`, `{"disks":[{"totalGb":-1}]}`,
	} {
		expect(t, e.post("/agent/heartbeat", d.AgentKey, body), http.StatusBadRequest)
	}
	e.expectNothingStored()
}

func TestHeartbeatRateLimitedPerKey(t *testing.T) {
	e := newEnv(t)
	d := e.enroll()
	e.addToken("token-dua", time.Hour, false)
	other := e.post("/agent/enroll", "", `{"token":"token-dua","hostnameAlias":"PC-02"}`)
	expect(t, other, http.StatusCreated)
	for range 10 {
		expect(t, e.post("/agent/heartbeat", d.AgentKey, beat), http.StatusNoContent)
	}

	expect(t, e.post("/agent/heartbeat", d.AgentKey, beat), http.StatusTooManyRequests)

	expect(t, e.post("/agent/heartbeat", decode[enrolled](t, other).AgentKey, beat), http.StatusNoContent)
}

func TestHeartbeatPublishesDeviceUpdated(t *testing.T) {
	for _, simulated := range []bool{false, true} {
		e := newEnv(t)
		d := e.enroll()
		var owner int64
		e.query(&owner, `INSERT INTO users (email, name, password_hash, role) VALUES ('k@uji', 'K', 'x', 'karyawan') RETURNING id`)
		e.exec(`UPDATE devices SET owner_user_id = $1, is_simulated = $2`, owner, simulated)

		expect(t, e.post("/agent/heartbeat", d.AgentKey, beat), http.StatusNoContent)

		if len(e.pub.events) != 1 {
			t.Fatalf("events = %d", len(e.pub.events))
		}
		ev := e.pub.events[0]
		a := ev.Audience
		if ev.Type != "device.updated" || !slices.Equal(a.Roles, []string{"teknisi", "admin"}) ||
			a.UserID != owner || a.DemoOnly != simulated || a.ExcludeDemo == simulated {
			t.Fatalf("simulated=%v: event = %+v", simulated, ev)
		}
		raw, err := json.Marshal(ev.Data)
		if err != nil {
			t.Fatal(err)
		}
		var data struct {
			ID          int64  `json:"id"`
			Alias       string `json:"alias"`
			Status      string `json:"status"`
			IsSimulated bool   `json:"isSimulated"`
			Metrics     struct {
				At                      time.Time
				CPUPct, RAMPct, DiskPct float64
			} `json:"metrics"`
		}
		if err := json.Unmarshal(raw, &data); err != nil {
			t.Fatal(err)
		}
		m := data.Metrics
		if data.ID != d.DeviceID || data.Alias != "PC-01" || data.Status != "peringatan" ||
			data.IsSimulated != simulated || m.At.IsZero() || m.CPUPct != 20 || m.RAMPct != 50 || m.DiskPct != 93.5 {
			t.Fatalf("data = %s", raw)
		}
	}
}

func (e *env) signIn(role string, demo bool) (*http.Cookie, string) {
	e.t.Helper()
	pw, err := auth.HashPassword("kata-sandi-uji")
	if err != nil {
		e.t.Fatal(err)
	}
	email := role + strconv.FormatBool(demo) + "@uji"
	e.exec(`INSERT INTO users (email, name, password_hash, role, is_demo) VALUES ($1, 'U', $2, $3, $4)`, email, pw, role, demo)
	rec := e.post("/api/login", "", `{"email":"`+email+`","password":"kata-sandi-uji"}`)
	expect(e.t, rec, http.StatusOK)
	return rec.Result().Cookies()[0], decode[struct {
		CSRFToken string `json:"csrfToken"`
	}](e.t, rec).CSRFToken
}

func (e *env) createToken(cookie *http.Cookie, csrf, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/enroll-tokens", strings.NewReader(body))
	if cookie != nil {
		req.AddCookie(cookie)
		req.Header.Set("X-CSRF-Token", csrf)
	}
	return e.do(req)
}

func TestCreateEnrollToken(t *testing.T) {
	e := newEnv(t)
	cookie, csrf := e.signIn("admin", false)

	rec := e.createToken(cookie, csrf, `{"label":"Lantai 2"}`)

	expect(t, rec, http.StatusCreated)
	got := decode[struct {
		ID        int64     `json:"id"`
		Token     string    `json:"token"`
		Label     string    `json:"label"`
		ExpiresAt time.Time `json:"expiresAt"`
	}](t, rec)
	if d := time.Until(got.ExpiresAt) - 7*24*time.Hour; got.Token == "" || got.Label != "Lantai 2" || d.Abs() > time.Minute {
		t.Fatalf("response = %+v", got)
	}
	var ok bool
	e.query(&ok, `SELECT token_hash = $2 AND created_by IS NOT NULL FROM enroll_tokens WHERE id = $1`, got.ID, hash(got.Token))
	if !ok {
		t.Fatal("token not stored hashed")
	}
	var leaked int
	e.query(&leaked, `SELECT count(*) FROM audit_log WHERE action = 'enroll_token.create' AND strpos(data::text, $1) = 0`, got.Token)
	if leaked != 1 {
		t.Fatal("audit entry missing or holds the token")
	}
	expect(t, e.post("/agent/enroll", "", `{"token":"`+got.Token+`","hostnameAlias":"PC"}`), http.StatusCreated)

	rec = e.createToken(cookie, csrf, `{"label":"sebulan","days":30}`)
	expect(t, rec, http.StatusCreated)
	var days int
	e.query(&days, `SELECT round(extract(epoch FROM expires_at - now()) / 86400)::int FROM enroll_tokens WHERE label = 'sebulan'`)
	if days != 30 {
		t.Fatalf("days = %d", days)
	}

	for _, body := range []string{`{`, `{"label":" "}`, `{"label":"x","days":-1}`, `{"label":"x","days":366}`} {
		expect(t, e.createToken(cookie, csrf, body), http.StatusBadRequest)
	}
}

func TestCreateEnrollTokenForbidden(t *testing.T) {
	e := newEnv(t)
	body := `{"label":"x"}`
	expect(t, e.createToken(nil, "", body), http.StatusUnauthorized)

	for _, u := range []struct {
		role string
		demo bool
	}{{"teknisi", false}, {"karyawan", false}, {"admin", true}} {
		cookie, csrf := e.signIn(u.role, u.demo)
		expect(t, e.createToken(cookie, csrf, body), http.StatusForbidden)
	}
	if n := e.count("enroll_tokens"); n != 0 {
		t.Fatalf("tokens = %d", n)
	}
}

// send makes a browser request as the signed-in user; a nil cookie sends none.
func (e *env) send(method, path string, cookie *http.Cookie, csrf string) *httptest.ResponseRecorder {
	body := ""
	if method != http.MethodGet {
		body = `{}`
	}
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if cookie != nil {
		req.AddCookie(cookie)
		req.Header.Set("X-CSRF-Token", csrf)
	}
	return e.do(req)
}

type listedToken struct {
	ID          int64      `json:"id"`
	Label       string     `json:"label"`
	Status      string     `json:"status"`
	CreatedAt   time.Time  `json:"createdAt"`
	ExpiresAt   time.Time  `json:"expiresAt"`
	UsedAt      *time.Time `json:"usedAt"`
	DeviceID    *int64     `json:"deviceId"`
	DeviceAlias *string    `json:"deviceAlias"`
}

func (e *env) tokenID(token string) (id int64) {
	e.t.Helper()
	e.query(&id, `SELECT id FROM enroll_tokens WHERE token_hash = $1`, hash(token))
	return id
}

func TestListEnrollTokens(t *testing.T) {
	e := newEnv(t)
	cookie, csrf := e.signIn("admin", false)
	d := e.enroll() // "token-uji" is now used
	e.addToken("aktif", time.Hour, false)
	e.addToken("lama", -time.Minute, false)
	e.addToken("dicabut", time.Hour, true)

	rec := e.send(http.MethodGet, "/api/enroll-tokens", cookie, csrf)

	expect(t, rec, http.StatusOK)
	if strings.Contains(rec.Body.String(), "token_hash") || strings.Contains(rec.Body.String(), `"token"`) {
		t.Fatalf("list leaks secrets: %s", rec.Body.String())
	}
	got := map[int64]listedToken{}
	for _, tk := range decode[[]listedToken](t, rec) {
		got[tk.ID] = tk
	}
	if len(got) != 4 {
		t.Fatalf("tokens = %d", len(got))
	}
	for token, want := range map[string]string{
		"token-uji": "terpakai", "aktif": "aktif", "lama": "kedaluwarsa", "dicabut": "dicabut",
	} {
		if s := got[e.tokenID(token)].Status; s != want {
			t.Errorf("%s: status = %q, want %q", token, s, want)
		}
	}
	used := got[e.tokenID("token-uji")]
	if used.UsedAt == nil || used.DeviceID == nil || *used.DeviceID != d.DeviceID ||
		used.DeviceAlias == nil || *used.DeviceAlias != "PC-01" || used.CreatedAt.IsZero() {
		t.Fatalf("used token = %+v", used)
	}
	if a := got[e.tokenID("aktif")]; a.UsedAt != nil || a.DeviceID != nil || a.Label != "uji" {
		t.Fatalf("active token = %+v", a)
	}
}

func TestRevokeEnrollToken(t *testing.T) {
	e := newEnv(t)
	cookie, csrf := e.signIn("admin", false)
	e.addToken("bocor", time.Hour, false)
	tokenID := e.tokenID("bocor")
	id := strconv.FormatInt(tokenID, 10)

	expect(t, e.send(http.MethodPost, "/api/enroll-tokens/"+id+"/revoke", cookie, csrf), http.StatusNoContent)

	var revoked bool
	e.query(&revoked, `SELECT revoked FROM enroll_tokens WHERE id = $1`, tokenID)
	if !revoked {
		t.Fatal("token not revoked")
	}
	var audited int
	e.query(&audited, `SELECT count(*) FROM audit_log WHERE action = 'enroll_token.revoke' AND target = $1
		AND actor_id IS NOT NULL`, "enroll_token:"+id)
	if audited != 1 {
		t.Fatalf("audit entries = %d", audited)
	}
	expect(t, e.post("/agent/enroll", "", `{"token":"bocor","hostnameAlias":"PC"}`), http.StatusUnauthorized)

	// Revoking again, or a token that is no longer active, changes nothing.
	expect(t, e.send(http.MethodPost, "/api/enroll-tokens/"+id+"/revoke", cookie, csrf), http.StatusConflict)
	e.enroll()
	usedID := e.tokenID("token-uji")
	used := strconv.FormatInt(usedID, 10)
	expect(t, e.send(http.MethodPost, "/api/enroll-tokens/"+used+"/revoke", cookie, csrf), http.StatusConflict)
	e.query(&revoked, `SELECT revoked FROM enroll_tokens WHERE id = $1`, usedID)
	if revoked {
		t.Fatal("used token was revoked")
	}

	expect(t, e.send(http.MethodPost, "/api/enroll-tokens/999999/revoke", cookie, csrf), http.StatusNotFound)
	expect(t, e.send(http.MethodPost, "/api/enroll-tokens/abc/revoke", cookie, csrf), http.StatusNotFound)
}

func TestEnrollTokenListAndRevokeForbidden(t *testing.T) {
	e := newEnv(t)
	e.addToken("rahasia", time.Hour, false)
	revoke := "/api/enroll-tokens/" + strconv.FormatInt(e.tokenID("rahasia"), 10) + "/revoke"

	expect(t, e.send(http.MethodGet, "/api/enroll-tokens", nil, ""), http.StatusUnauthorized)
	expect(t, e.send(http.MethodPost, revoke, nil, ""), http.StatusUnauthorized)

	for _, u := range []struct {
		role string
		demo bool
	}{{"teknisi", false}, {"karyawan", false}, {"admin", true}} {
		cookie, csrf := e.signIn(u.role, u.demo)
		expect(t, e.send(http.MethodGet, "/api/enroll-tokens", cookie, csrf), http.StatusForbidden)
		expect(t, e.send(http.MethodPost, revoke, cookie, csrf), http.StatusForbidden)
	}
	var revoked bool
	e.query(&revoked, `SELECT revoked FROM enroll_tokens WHERE token_hash = $1`, hash("rahasia"))
	if revoked {
		t.Fatal("token revoked by a forbidden user")
	}
}

func TestRouterMountsAgentAPI(t *testing.T) {
	pool := testutil.NewDB(t)
	h := httpapi.NewRouter(httpapi.Deps{Pool: pool})
	for path, want := range map[string]int{
		"/agent/enroll":               http.StatusUnauthorized,
		"/agent/heartbeat":            http.StatusUnauthorized,
		"/api/enroll-tokens":          http.StatusUnauthorized,
		"/api/enroll-tokens/1/revoke": http.StatusUnauthorized,
	} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"hostnameAlias":"PC"}`))
		req.Header.Set("Content-Type", "application/json")
		h.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Errorf("%s: status = %d, want %d", path, rec.Code, want)
		}
	}
}

// One address may not try key after key: the per-address limit comes before
// any database lookup and covers enrollment too.
func TestAgentEndpointsRateLimitedPerIPBeforeLookup(t *testing.T) {
	e := newEnv(t)
	for i := range 30 {
		expect(t, e.post("/agent/heartbeat", "kunci-salah-"+strconv.Itoa(i), beat), http.StatusUnauthorized)
	}
	other := httptest.NewRequest(http.MethodPost, "/agent/heartbeat", strings.NewReader(beat))
	other.RemoteAddr = "198.51.100.7:1234"
	other.Header.Set("Authorization", "Bearer kunci-lain")
	expect(t, e.do(other), http.StatusUnauthorized)

	e.pool.Close() // a lookup would now fail with 500
	expect(t, e.post("/agent/heartbeat", "kunci-salah-31", beat), http.StatusTooManyRequests)
	expect(t, e.post("/agent/enroll", "", `{"token":"x","hostnameAlias":"PC"}`), http.StatusTooManyRequests)
}
