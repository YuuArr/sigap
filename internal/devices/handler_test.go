package devices_test

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/YuuArr/meja-bantu/internal/auth"
	"github.com/YuuArr/meja-bantu/internal/config"
	"github.com/YuuArr/meja-bantu/internal/httpapi"
	"github.com/YuuArr/meja-bantu/internal/testutil"
	"github.com/jackc/pgx/v5/pgxpool"
)

type env struct {
	t    *testing.T
	pool *pgxpool.Pool
	h    http.Handler
}

type client struct {
	e      *env
	id     int64
	cookie *http.Cookie
}

func newEnv(t *testing.T) *env {
	t.Helper()
	pool := testutil.NewDB(t)
	return &env{t: t, pool: pool, h: httpapi.NewRouter(httpapi.Deps{Pool: pool, Config: config.Config{}})}
}

func (e *env) id(sql string, args ...any) (id int64) {
	e.t.Helper()
	if err := e.pool.QueryRow(context.Background(), sql, args...).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	return id
}

func (e *env) signIn(email, role string, demo bool) *client {
	e.t.Helper()
	hash, err := auth.HashPassword("kata-sandi-uji")
	if err != nil {
		e.t.Fatal(err)
	}
	c := &client{e: e, id: e.id(`INSERT INTO users (email, name, password_hash, role, is_demo)
		VALUES ($1, $1, $2, $3, $4) RETURNING id`, email, hash, role, demo)}
	rec := httptest.NewRecorder()
	login := httptest.NewRequest(http.MethodPost, "/api/login",
		strings.NewReader(`{"email":"`+email+`","password":"kata-sandi-uji"}`))
	login.Header.Set("Content-Type", "application/json")
	e.h.ServeHTTP(rec, login)
	if rec.Code != http.StatusOK {
		e.t.Fatalf("login = %d %s", rec.Code, rec.Body)
	}
	c.cookie = rec.Result().Cookies()[0]
	return c
}

// device adds a device last seen age ago with one metrics row of that time.
func (e *env) device(alias, division string, simulated bool, age time.Duration, ram float64, owner *int64) int64 {
	e.t.Helper()
	id := e.id(`INSERT INTO devices (alias, hostname_alias, division, agent_key_hash, is_simulated,
			owner_user_id, os_version, ip_local, last_seen_at)
		VALUES ($1::text, 'host-' || $1::text, $2, convert_to($1::text, 'UTF8'), $3, $4, 'Windows 11', '10.0.0.9', $5)
		RETURNING id`, alias, division, simulated, owner, time.Now().Add(-age))
	e.metric(id, age, 10, ram)
	return id
}

func (e *env) metric(deviceID int64, age time.Duration, cpu, ram float64) {
	e.t.Helper()
	e.id(`INSERT INTO device_metrics (device_id, at, cpu_pct, ram_pct, ram_total_mb, disks, uptime_s, startup_count, services)
		VALUES ($1, $2, $3, $4, 8192, '[{"mount":"C:","totalGb":100,"usedPct":40}]', 5, 2, '{"Spooler":"running"}')
		RETURNING id`, deviceID, time.Now().Add(-age), cpu, ram)
}

func (e *env) ticket(requester int64, device *int64, priority, status string, demo bool) int64 {
	e.t.Helper()
	return e.id(`INSERT INTO tickets (title, priority, status, requester_id, device_id, is_demo)
		VALUES ('Printer macet', $1, $2, $3, $4, $5) RETURNING id`, priority, status, requester, device, demo)
}

func (c *client) get(path string, want int) []byte {
	c.e.t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if c.cookie != nil {
		req.AddCookie(c.cookie)
	}
	rec := httptest.NewRecorder()
	c.e.h.ServeHTTP(rec, req)
	if rec.Code != want {
		c.e.t.Fatalf("GET %s = %d, want %d (%s)", path, rec.Code, want, rec.Body)
	}
	return rec.Body.Bytes()
}

func (c *client) object(path string) map[string]any {
	c.e.t.Helper()
	var v map[string]any
	if err := json.Unmarshal(c.get(path, http.StatusOK), &v); err != nil {
		c.e.t.Fatal(err)
	}
	return v
}

// list returns the devices of a list answer by alias.
func (c *client) list(query string) map[string]map[string]any {
	c.e.t.Helper()
	var v struct{ Devices []map[string]any }
	if err := json.Unmarshal(c.get("/api/devices"+query, http.StatusOK), &v); err != nil {
		c.e.t.Fatal(err)
	}
	out := map[string]map[string]any{}
	for _, d := range v.Devices {
		out[d["alias"].(string)] = d
	}
	return out
}

func keys[V any](m map[string]V) []string { return slices.Sorted(maps.Keys(m)) }

func path(id int64) string { return "/api/devices/" + strconv.FormatInt(id, 10) }

var redactedKeys = []string{"alias", "id", "isSimulated", "status"}

func TestKaryawanCannotListDevices(t *testing.T) {
	e := newEnv(t)
	c := e.signIn("k@x.id", "karyawan", false)
	id := e.device("PC-1", "SDM", false, 0, 10, &c.id)

	c.get("/api/devices", http.StatusForbidden)
	c.get(path(id), http.StatusForbidden)
	c.get("/api/summary", http.StatusForbidden)
	(&client{e: e}).get("/api/devices", http.StatusUnauthorized)
	(&client{e: e}).get("/api/my-device", http.StatusUnauthorized)
	(&client{e: e}).get("/api/summary", http.StatusUnauthorized)
}

func TestDemoTeknisiSeesRealDeviceSummaryOnly(t *testing.T) {
	e := newEnv(t)
	demo := e.signIn("d@x.id", "teknisi", true)
	real := e.device("LAPTOP", "Keuangan", false, 0, 95, nil)
	e.device("SIM-1", "Keuangan", true, 0, 10, nil)
	e.ticket(demo.id, &real, "sedang", "baru", false)
	e.ticket(demo.id, &real, "sedang", "baru", true) // Even a stray demo ticket stays hidden.

	got := demo.list("")
	if !slices.Equal(keys(got["LAPTOP"]), redactedKeys) {
		t.Fatalf("real device in list = %v", got["LAPTOP"])
	}
	if got["LAPTOP"]["status"] != "peringatan" || got["LAPTOP"]["isSimulated"] != false {
		t.Fatalf("real device = %v", got["LAPTOP"])
	}
	if got["SIM-1"]["ipLocal"] != "10.0.0.9" || got["SIM-1"]["metrics"] == nil {
		t.Fatalf("simulated device = %v", got["SIM-1"])
	}
	detail := demo.object(path(real) + "?division=Keuangan")
	if !slices.Equal(keys(detail), redactedKeys) {
		t.Fatalf("real device detail = %v", detail)
	}
	// A filter on a hidden field must not reveal it.
	if names := keys(demo.list("?division=Keuangan")); !slices.Equal(names, []string{"SIM-1"}) {
		t.Fatalf("division filter = %v", names)
	}
	if names := keys(demo.list("?q=host-LAP")); len(names) != 0 {
		t.Fatalf("hostname search = %v", names)
	}
}

func TestRealTeknisiSeesFullDetail(t *testing.T) {
	e := newEnv(t)
	staff := e.signIn("t@x.id", "teknisi", false)
	owner := e.signIn("k@x.id", "karyawan", false)
	id := e.device("LAPTOP", "Keuangan", false, 0, 50, &owner.id)
	sim := e.device("SIM-1", "Keuangan", true, 0, 10, nil)
	e.ticket(owner.id, &id, "tinggi", "baru", false)
	e.ticket(staff.id, &id, "rendah", "selesai", false)
	e.ticket(staff.id, &id, "rendah", "baru", true)

	list := staff.list("")
	if !slices.Equal(keys(list), []string{"LAPTOP"}) {
		t.Fatalf("list = %v", keys(list))
	}
	if d := list["LAPTOP"]; d["openTickets"] != 1.0 || d["division"] != "Keuangan" || d["ownerName"] != "k@x.id" ||
		d["status"] != "online" || d["metrics"].(map[string]any)["diskPct"] != 40.0 {
		t.Fatalf("list item = %v", d)
	}
	d := staff.object(path(id))
	if d["ipLocal"] != "10.0.0.9" || d["osVersion"] != "Windows 11" || d["lastSeenAt"] == nil {
		t.Fatalf("detail = %v", d)
	}
	if latest := d["latest"].(map[string]any); latest["ramTotalMb"] != 8192.0 || latest["services"] == nil {
		t.Fatalf("latest = %v", latest)
	}
	if len(d["history"].([]any)) != 1 || len(d["tickets"].([]any)) != 2 {
		t.Fatalf("history = %v, tickets = %v", d["history"], d["tickets"])
	}
	staff.get(path(sim), http.StatusNotFound)
	staff.get("/api/devices/999999", http.StatusNotFound)
	staff.get("/api/devices/abc", http.StatusNotFound)
}

func TestDeviceFilters(t *testing.T) {
	e := newEnv(t)
	staff := e.signIn("t@x.id", "admin", false)
	e.device("KEU-01", "Keuangan", false, 0, 10, nil)
	e.device("SDM-01", "SDM", false, time.Hour, 10, nil)
	e.device("A_B", "SDM", false, 0, 99, nil)

	for query, want := range map[string][]string{
		"?status=offline":             {"SDM-01"},
		"?status=peringatan":          {"A_B"},
		"?division=SDM":               {"A_B", "SDM-01"},
		"?q=keu":                      {"KEU-01"},
		"?q=_":                        {"A_B"},
		"?division=SDM&status=online": nil,
	} {
		if got := keys(staff.list(query)); !slices.Equal(got, want) {
			t.Errorf("%s = %v, want %v", query, got, want)
		}
	}
	staff.get("/api/devices?status=rusak", http.StatusBadRequest)
	staff.get("/api/devices?q=%00", http.StatusBadRequest)
	staff.get("/api/devices?division=%ff", http.StatusBadRequest)
}

func TestDetailDownsamplesTo288(t *testing.T) {
	e := newEnv(t)
	staff := e.signIn("t@x.id", "teknisi", false)
	id := e.device("LAPTOP", "", false, 0, 50, nil)
	// One row a minute for a day, then rows that are too old to show.
	if _, err := e.pool.Exec(context.Background(), `INSERT INTO device_metrics
		(device_id, at, cpu_pct, ram_pct, ram_total_mb, uptime_s, startup_count)
		SELECT $1, now() - make_interval(mins => m), m % 2 * 100, 20, 1, 1, 1
		FROM generate_series(1, 1500) m`, id); err != nil {
		t.Fatal(err)
	}

	var d struct {
		History []struct {
			At     time.Time
			CPUPct float64
			RAMPct float64
		}
	}
	if err := json.Unmarshal(staff.get(path(id), http.StatusOK), &d); err != nil {
		t.Fatal(err)
	}

	if n := len(d.History); n < 287 || n > 288 {
		t.Fatalf("points = %d", n)
	}
	for i, p := range d.History {
		if i > 0 && !p.At.After(d.History[i-1].At) {
			t.Fatal("history not oldest first")
		}
		if time.Since(p.At) > 24*time.Hour+time.Minute {
			t.Fatalf("point too old: %v", p.At)
		}
	}
	// Alternating 0 and 100 averages to about half in a five-minute bucket.
	if mid := d.History[100]; mid.CPUPct < 30 || mid.CPUPct > 70 || mid.RAMPct != 20 {
		t.Fatalf("averaged point = %+v", mid)
	}
}

func TestMyDevice(t *testing.T) {
	e := newEnv(t)
	me := e.signIn("k@x.id", "karyawan", false)
	other := e.signIn("o@x.id", "karyawan", false)
	staff := e.signIn("t@x.id", "teknisi", false)
	id := e.device("LAPTOP", "SDM", false, 0, 10, &me.id)
	e.ticket(me.id, &id, "sedang", "baru", false)
	e.ticket(staff.id, &id, "sedang", "baru", false) // Not mine: hidden from me.

	d := me.object("/api/my-device")
	if d["alias"] != "LAPTOP" || d["ipLocal"] != "10.0.0.9" || len(d["tickets"].([]any)) != 1 {
		t.Fatalf("my device = %v", d)
	}
	other.get("/api/my-device", http.StatusNotFound)
	staff.get("/api/my-device", http.StatusForbidden)

	demo := e.signIn("dk@x.id", "karyawan", true)
	e.device("REAL-2", "", false, 0, 10, &demo.id)
	demo.get("/api/my-device", http.StatusNotFound)
}

func TestSummaryCounts(t *testing.T) {
	e := newEnv(t)
	staff := e.signIn("t@x.id", "teknisi", false)
	demo := e.signIn("d@x.id", "admin", true)
	e.device("R1", "", false, 0, 10, nil)
	e.device("R2", "", false, time.Hour, 10, nil)
	e.device("S1", "", true, 0, 99, nil)
	e.ticket(staff.id, nil, "kritis", "baru", false)
	e.ticket(staff.id, nil, "kritis", "menunggu", false)
	e.ticket(staff.id, nil, "tinggi", "selesai", false)
	e.ticket(demo.id, nil, "rendah", "dikerjakan", true)

	for name, tc := range map[string]struct {
		c    *client
		want string
	}{
		"real": {staff, `{"devices":{"offline":1,"online":1,"peringatan":0},"openTickets":{"kritis":2,"rendah":0,"sedang":0,"tinggi":0}}`},
		"demo": {demo, `{"devices":{"offline":1,"online":1,"peringatan":1},"openTickets":{"kritis":0,"rendah":1,"sedang":0,"tinggi":0}}`},
	} {
		if got := strings.TrimSpace(string(tc.c.get("/api/summary", http.StatusOK))); got != tc.want {
			t.Errorf("%s summary = %s", name, got)
		}
	}
}
