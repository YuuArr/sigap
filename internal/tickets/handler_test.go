package tickets_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/YuuArr/meja-bantu/internal/auth"
	"github.com/YuuArr/meja-bantu/internal/config"
	"github.com/YuuArr/meja-bantu/internal/httpapi"
	"github.com/YuuArr/meja-bantu/internal/realtime"
	"github.com/YuuArr/meja-bantu/internal/testutil"
	"github.com/YuuArr/meja-bantu/internal/tickets"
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
	r := chi.NewRouter()
	r.Group(func(api chi.Router) {
		api.Use(authHandler.LoadSession, auth.CSRF)
		authHandler.Routes(api)
		tickets.NewHandler(pool, e.pub, false).Routes(api)
	})
	e.h = r
	return e
}

type client struct {
	e      *env
	user   auth.User
	cookie *http.Cookie
	csrf   string
	// ip is the client address; empty keeps httptest's 192.0.2.1.
	ip string
}

// signIn creates a user with a real password and logs them in.
func (e *env) signIn(email, role string, demo bool) *client {
	e.t.Helper()
	u := addUser(e.t, e.pool, email, role, demo)
	hash, err := auth.HashPassword("kata-sandi-uji")
	if err != nil {
		e.t.Fatal(err)
	}
	if _, err := e.pool.Exec(context.Background(), `UPDATE users SET password_hash = $1 WHERE id = $2`, hash, u.ID); err != nil {
		e.t.Fatal(err)
	}
	c := &client{e: e, user: u}
	rec := c.do(http.MethodPost, "/api/login", `{"email":"`+email+`","password":"kata-sandi-uji"}`)
	c.expect(rec, http.StatusOK)
	c.cookie = rec.Result().Cookies()[0]
	c.csrf = decode[struct {
		CSRFToken string `json:"csrfToken"`
	}](e.t, rec).CSRFToken
	return c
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
		req.Header.Set("X-CSRF-Token", c.csrf)
	}
	rec := httptest.NewRecorder()
	c.e.h.ServeHTTP(rec, req)
	return rec
}

func (c *client) expect(rec *httptest.ResponseRecorder, code int) {
	c.e.t.Helper()
	if rec.Code != code {
		c.e.t.Fatalf("status = %d, want %d (body %q)", rec.Code, code, rec.Body.String())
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

func (c *client) create(body string) tickets.Ticket {
	c.e.t.Helper()
	rec := c.do(http.MethodPost, "/api/tickets", body)
	c.expect(rec, http.StatusCreated)
	return decode[tickets.Ticket](c.e.t, rec)
}

func (c *client) patch(id int64, body string) tickets.Ticket {
	c.e.t.Helper()
	rec := c.do(http.MethodPatch, path(id), body)
	c.expect(rec, http.StatusOK)
	return decode[tickets.Ticket](c.e.t, rec)
}

func (c *client) list(query string) tickets.Page {
	c.e.t.Helper()
	rec := c.do(http.MethodGet, "/api/tickets"+query, "")
	c.expect(rec, http.StatusOK)
	return decode[tickets.Page](c.e.t, rec)
}

func path(id int64) string { return "/api/tickets/" + strconv.FormatInt(id, 10) }

const sample = `{"title":"Printer tidak bisa cetak","body":"Sejak pagi","priority":"tinggi","category":"printer"}`

func TestKaryawanCreatesTicketLinkedToOwnDevice(t *testing.T) {
	e := newEnv(t)
	emp := e.signIn("a@uji", "karyawan", false)
	device := addDevice(t, e.pool, "PC-A", emp.user.ID, false)

	tk := emp.create(sample)

	if tk.DeviceID == nil || *tk.DeviceID != device || tk.DeviceAlias == nil || *tk.DeviceAlias != "PC-A" {
		t.Fatalf("device = %+v", tk)
	}
	if tk.RequesterID != emp.user.ID || tk.RequesterName != emp.user.Name || tk.Status != "baru" ||
		tk.Priority != "tinggi" || tk.Category != "printer" || tk.Number == 0 || tk.ClosedAt != nil || tk.IsDemo {
		t.Fatalf("ticket = %+v", tk)
	}
	if n := count(t, e.pool, `SELECT count(*) FROM ticket_events WHERE ticket_id = $1 AND kind = 'created' AND actor_id = $2`, tk.ID, emp.user.ID); n != 1 {
		t.Fatalf("events = %d", n)
	}
	if n := count(t, e.pool, `SELECT count(*) FROM audit_log WHERE action = 'ticket.create' AND target = $1`, fmt.Sprintf("ticket:%d", tk.ID)); n != 1 {
		t.Fatalf("audit = %d", n)
	}
}

func TestKaryawanCannotSeeOthersTicket(t *testing.T) {
	e := newEnv(t)
	owner := e.signIn("a@uji", "karyawan", false)
	other := e.signIn("b@uji", "karyawan", false)
	tk := owner.create(sample)

	for _, p := range []string{path(tk.ID), path(999999), "/api/tickets/abc"} {
		other.expect(other.do(http.MethodGet, p, ""), http.StatusNotFound)
	}
	other.expect(other.do(http.MethodPost, path(tk.ID)+"/comments", `{"body":"halo"}`), http.StatusNotFound)
	if page := other.list(""); page.Total != 0 || len(page.Tickets) != 0 {
		t.Fatalf("list = %+v", page)
	}
}

func TestKaryawanCannotPatch(t *testing.T) {
	e := newEnv(t)
	emp := e.signIn("a@uji", "karyawan", false)
	tk := emp.create(sample)

	emp.expect(emp.do(http.MethodPatch, path(tk.ID), `{"status":"selesai"}`), http.StatusForbidden)
	if n := count(t, e.pool, `SELECT count(*) FROM tickets WHERE status = 'baru'`); n != 1 {
		t.Fatalf("status changed")
	}
}

func TestAnonymousAndCSRF(t *testing.T) {
	e := newEnv(t)
	emp := e.signIn("a@uji", "karyawan", false)
	anon := &client{e: e}
	anon.expect(anon.do(http.MethodGet, "/api/tickets", ""), http.StatusUnauthorized)
	anon.expect(anon.do(http.MethodPost, "/api/tickets", sample), http.StatusUnauthorized)
	emp.csrf = "salah"
	emp.expect(emp.do(http.MethodPost, "/api/tickets", sample), http.StatusForbidden)
}

func TestTeknisiClosesTicketSetsClosedAt(t *testing.T) {
	e := newEnv(t)
	tk := e.signIn("a@uji", "karyawan", false).create(sample)
	staff := e.signIn("tek@uji", "teknisi", false)

	got := staff.patch(tk.ID, `{"status":"selesai"}`)

	if got.Status != "selesai" || got.ClosedAt == nil {
		t.Fatalf("ticket = %+v", got)
	}
}

func TestReopenClearsClosedAt(t *testing.T) {
	e := newEnv(t)
	staff := e.signIn("adm@uji", "admin", false)
	tk := staff.create(sample)
	staff.patch(tk.ID, `{"status":"selesai"}`)

	got := staff.patch(tk.ID, `{"status":"dikerjakan"}`)

	if got.Status != "dikerjakan" || got.ClosedAt != nil {
		t.Fatalf("ticket = %+v", got)
	}
}

func TestInvalidStatus400(t *testing.T) {
	e := newEnv(t)
	staff := e.signIn("tek@uji", "teknisi", false)
	tk := staff.create(sample)

	for _, body := range []string{
		`{"status":"ditutup"}`, `{"status":""}`, `{"priority":"mendesak"}`, `{}`, `{"status":null}`,
		`{"assigneeId":"satu"}`, `bukan json`,
	} {
		t.Log(body)
		staff.expect(staff.do(http.MethodPatch, path(tk.ID), body), http.StatusBadRequest)
	}
	for _, q := range []string{"?status=ditutup", "?priority=x", "?assignee=x", "?page=0", "?page=x", "?page=99999999999", "?q=%00", "?q=%ff"} {
		t.Log(q)
		staff.expect(staff.do(http.MethodGet, "/api/tickets"+q, ""), http.StatusBadRequest)
	}
}

func TestCreateValidation(t *testing.T) {
	e := newEnv(t)
	emp := e.signIn("a@uji", "karyawan", false)
	body := func(title, text, extra string) string {
		return fmt.Sprintf(`{"title":%q,"body":%q%s}`, title, text, extra)
	}
	long := strings.Repeat

	for name, b := range map[string]string{
		"title 4":     body("  abcd  ", "", ""),
		"title 121":   body(long("é", 121), "", ""),
		"body 5001":   body("Judul cukup", long("é", 5001), ""),
		"priority":    body("Judul cukup", "", `,"priority":"x"`),
		"category 51": body("Judul cukup", "", `,"category":"`+long("a", 51)+`"`),
		"NUL":         `{"title":"Judul\u0000cukup"}`,
		"oversized":   body("Judul cukup", long("a", 1<<17), ""),
		"not json":    "x",
	} {
		t.Log(name)
		emp.expect(emp.do(http.MethodPost, "/api/tickets", b), http.StatusBadRequest)
	}
	for _, b := range []string{body("abcde", "", ""), body(long("é", 120), long("é", 5000), "")} {
		if tk := emp.create(b); tk.Priority != "sedang" {
			t.Fatalf("priority = %q", tk.Priority)
		}
	}
}

func TestListFiltersAndPaging(t *testing.T) {
	e := newEnv(t)
	staff := e.signIn("tek@uji", "teknisi", false)
	var first tickets.Ticket
	for i := range 26 {
		tk := staff.create(fmt.Sprintf(`{"title":"Tiket nomor %02d","priority":"rendah"}`, i))
		if i == 0 {
			first = tk
		}
	}
	special := staff.create(`{"title":"Disk 100% penuh","priority":"kritis"}`)
	staff.patch(first.ID, fmt.Sprintf(`{"status":"menunggu","assigneeId":%d}`, staff.user.ID))

	page := staff.list("")
	if page.Total != 27 || len(page.Tickets) != 25 || page.Page != 1 || page.PageSize != 25 {
		t.Fatalf("page 1: total=%d len=%d page=%d size=%d", page.Total, len(page.Tickets), page.Page, page.PageSize)
	}
	if page.Tickets[0].ID != first.ID || page.Tickets[1].ID != special.ID {
		t.Fatalf("order = %d, %d; want last updated first", page.Tickets[0].ID, page.Tickets[1].ID)
	}
	if p := staff.list("?page=2"); p.Total != 27 || len(p.Tickets) != 2 {
		t.Fatalf("page 2: total=%d len=%d", p.Total, len(p.Tickets))
	}
	if rec := staff.do(http.MethodGet, "/api/tickets?page=9", ""); !strings.Contains(rec.Body.String(), `"tickets":[]`) {
		t.Fatalf("empty page = %s", rec.Body.String())
	}
	for query, want := range map[string]int{
		"?status=menunggu": 1,
		"?priority=kritis": 1,
		"?assignee=" + strconv.FormatInt(staff.user.ID, 10): 1,
		"?q=NOMOR":                         26,
		"?q=100%25":                        1,
		"?q=%25":                           1,
		"?q=_":                             0,
		"?status=menunggu&priority=kritis": 0,
	} {
		if p := staff.list(query); p.Total != want {
			t.Errorf("%s: total = %d, want %d", query, p.Total, want)
		}
	}
}

func TestPatchWritesEventAndAudit(t *testing.T) {
	e := newEnv(t)
	emp := e.signIn("a@uji", "karyawan", false)
	staff := e.signIn("tek@uji", "teknisi", false)
	tk := emp.create(sample)

	got := staff.patch(tk.ID, `{"status":"dikerjakan","priority":"kritis"}`)
	if !got.UpdatedAt.After(tk.UpdatedAt) {
		t.Fatalf("updatedAt did not move")
	}

	var data string
	err := e.pool.QueryRow(context.Background(),
		`SELECT data::text FROM audit_log WHERE action = 'ticket.update' AND actor_id = $1 AND target = $2`,
		staff.user.ID, fmt.Sprintf("ticket:%d", tk.ID)).Scan(&data)
	if err != nil {
		t.Fatal(err)
	}
	rec := emp.do(http.MethodGet, path(tk.ID), "")
	emp.expect(rec, http.StatusOK)
	detail := decode[tickets.Detail](t, rec)
	if len(detail.Events) != 2 || detail.Events[1].Kind != "updated" || *detail.Events[1].ActorName != staff.user.Name {
		t.Fatalf("events = %+v", detail.Events)
	}
	want := `{"status":{"from":"baru","to":"dikerjakan"},"priority":{"from":"tinggi","to":"kritis"}}`
	for _, raw := range []string{data, string(detail.Events[1].Data)} {
		var a, b any
		if json.Unmarshal([]byte(raw), &a) != nil || json.Unmarshal([]byte(want), &b) != nil || fmt.Sprint(a) != fmt.Sprint(b) {
			t.Fatalf("data = %s, want %s", raw, want)
		}
	}
}

func TestComments(t *testing.T) {
	e := newEnv(t)
	emp := e.signIn("a@uji", "karyawan", false)
	staff := e.signIn("tek@uji", "teknisi", false)
	tk := emp.create(sample)
	rec := emp.do(http.MethodGet, path(tk.ID), "")
	if !strings.Contains(rec.Body.String(), `"comments":[]`) {
		t.Fatalf("detail = %s", rec.Body.String())
	}

	for _, b := range []string{`{"body":"   "}`, `{"body":"` + strings.Repeat("a", 5001) + `"}`} {
		emp.expect(emp.do(http.MethodPost, path(tk.ID)+"/comments", b), http.StatusBadRequest)
	}
	rec = staff.do(http.MethodPost, path(tk.ID)+"/comments", `{"body":" Sedang dicek "}`)
	staff.expect(rec, http.StatusCreated)
	c := decode[tickets.Comment](t, rec)
	if c.Body != "Sedang dicek" || c.TicketID != tk.ID || c.AuthorID != staff.user.ID || c.AuthorName != staff.user.Name || c.AuthorRole != "teknisi" {
		t.Fatalf("comment = %+v", c)
	}
	emp.expect(emp.do(http.MethodPost, path(tk.ID)+"/comments", `{"body":"Terima kasih"}`), http.StatusCreated)

	detail := decode[tickets.Detail](t, emp.do(http.MethodGet, path(tk.ID), ""))
	if len(detail.Comments) != 2 || detail.Comments[0].ID != c.ID || len(detail.Events) != 3 || detail.Events[2].Kind != "comment" {
		t.Fatalf("detail = %+v", detail)
	}
	if !detail.Ticket.UpdatedAt.After(tk.UpdatedAt) {
		t.Fatal("updatedAt did not move")
	}
	if n := count(t, e.pool, `SELECT count(*) FROM audit_log WHERE action = 'ticket.comment'`); n != 2 {
		t.Fatalf("audit = %d", n)
	}
}

func TestDemoUserAndRealTicketsAreSeparated(t *testing.T) {
	e := newEnv(t)
	real := e.signIn("tek@uji", "teknisi", false)
	demo := e.signIn("tek@demo", "teknisi", true)
	realTicket := real.create(sample)
	demoTicket := demo.create(sample)

	for _, c := range []struct {
		who         *client
		own, hidden tickets.Ticket
	}{{real, realTicket, demoTicket}, {demo, demoTicket, realTicket}} {
		if p := c.who.list(""); p.Total != 1 || p.Tickets[0].ID != c.own.ID {
			t.Fatalf("%s: list = %+v", c.who.user.Email, p)
		}
		c.who.expect(c.who.do(http.MethodGet, path(c.hidden.ID), ""), http.StatusNotFound)
		c.who.expect(c.who.do(http.MethodPatch, path(c.hidden.ID), `{"status":"selesai"}`), http.StatusNotFound)
		c.who.expect(c.who.do(http.MethodPost, path(c.hidden.ID)+"/comments", `{"body":"halo"}`), http.StatusNotFound)
	}
}

func TestPublishedEvents(t *testing.T) {
	for _, demo := range []bool{false, true} {
		t.Run(fmt.Sprintf("demo=%v", demo), func(t *testing.T) {
			e := newEnv(t)
			emp := e.signIn("a@uji", "karyawan", demo)
			staff := e.signIn("tek@uji", "teknisi", demo)

			tk := emp.create(sample)
			staff.patch(tk.ID, `{"status":"dikerjakan"}`)
			staff.patch(tk.ID, `{"status":"dikerjakan"}`) // no change, no event
			staff.expect(staff.do(http.MethodPost, path(tk.ID)+"/comments", `{"body":"ok"}`), http.StatusCreated)

			var types []string
			for _, ev := range e.pub.events {
				types = append(types, ev.Type)
				a := ev.Audience
				if !slices.Equal(a.Roles, []string{"teknisi", "admin"}) || a.UserID != emp.user.ID || a.ExcludeDemo == demo || a.DemoOnly != demo {
					t.Fatalf("%s audience = %+v", ev.Type, a)
				}
			}
			if want := []string{"ticket.updated", "ticket.updated", "ticket.comment", "ticket.updated"}; !slices.Equal(types, want) {
				t.Fatalf("types = %v, want %v", types, want)
			}
		})
	}
}

func TestWritesRateLimitedPerUser(t *testing.T) {
	e := newEnv(t)
	emp := e.signIn("a@uji", "karyawan", false)
	other := e.signIn("b@uji", "karyawan", false)
	tk := emp.create(sample)
	// Creating and commenting share one budget of 30.
	for range 29 {
		emp.expect(emp.do(http.MethodPost, path(tk.ID)+"/comments", `{"body":"halo"}`), http.StatusCreated)
	}

	emp.expect(emp.do(http.MethodPost, path(tk.ID)+"/comments", `{"body":"halo"}`), http.StatusTooManyRequests)
	emp.expect(emp.do(http.MethodPost, "/api/tickets", sample), http.StatusTooManyRequests)

	emp.expect(emp.do(http.MethodGet, path(tk.ID), ""), http.StatusOK)
	other.create(sample)
	var tickets, comments int
	err := e.pool.QueryRow(context.Background(),
		`SELECT (SELECT count(*) FROM tickets), (SELECT count(*) FROM ticket_comments)`).Scan(&tickets, &comments)
	if err != nil {
		t.Fatal(err)
	}
	if tickets != 2 || comments != 29 {
		t.Fatalf("tickets = %d, comments = %d", tickets, comments)
	}
}

// Everybody shares the demo accounts, so one visitor must not use up the
// budget of all the others; real accounts are limited per account wherever they are.
func TestWritesOfDemoAccountsLimitedPerClientAddress(t *testing.T) {
	e := newEnv(t)
	for _, tc := range []struct {
		email     string
		demo      bool
		otherCode int
	}{
		{"teknisi@demo.mejabantu", true, http.StatusCreated},
		{"teknisi@sinar.test", false, http.StatusTooManyRequests},
	} {
		first := e.signIn(tc.email, "teknisi", tc.demo)
		tk := first.create(sample)
		// Status changes count too.
		for i := range 29 {
			first.patch(tk.ID, `{"priority":"`+[]string{"tinggi", "rendah"}[i%2]+`"}`)
		}
		first.expect(first.do(http.MethodPatch, path(tk.ID), `{"priority":"kritis"}`), http.StatusTooManyRequests)
		first.expect(first.do(http.MethodPost, "/api/tickets", sample), http.StatusTooManyRequests)

		elsewhere := *first
		elsewhere.ip = "198.51.100.7"
		elsewhere.expect(elsewhere.do(http.MethodPost, "/api/tickets", sample), tc.otherCode)
	}
}

func TestRouterMountsTickets(t *testing.T) {
	e := newEnv(t)
	emp := e.signIn("a@uji", "karyawan", false)
	// No hub: changes must still work.
	e.h = httpapi.NewRouter(httpapi.Deps{Pool: e.pool, Config: config.Config{}})

	tk := emp.create(sample)
	emp.expect(emp.do(http.MethodGet, path(tk.ID), ""), http.StatusOK)
}
