package tickets_test

import (
	"context"
	"errors"
	"testing"

	"github.com/YuuArr/meja-bantu/internal/auth"
	"github.com/YuuArr/meja-bantu/internal/testutil"
	"github.com/YuuArr/meja-bantu/internal/tickets"
	"github.com/jackc/pgx/v5/pgxpool"
)

func addUser(t *testing.T, pool *pgxpool.Pool, email, role string, demo bool) auth.User {
	t.Helper()
	u := auth.User{Email: email, Name: "Nama " + email, Role: role, IsDemo: demo}
	err := pool.QueryRow(context.Background(),
		`INSERT INTO users (email, name, password_hash, role, is_demo) VALUES ($1, $2, 'x', $3, $4) RETURNING id`,
		u.Email, u.Name, u.Role, u.IsDemo).Scan(&u.ID)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// addDevice inserts a device; owner 0 means nobody owns it.
func addDevice(t *testing.T, pool *pgxpool.Pool, alias string, owner int64, simulated bool) int64 {
	t.Helper()
	var id int64
	err := pool.QueryRow(context.Background(),
		`INSERT INTO devices (alias, hostname_alias, owner_user_id, agent_key_hash, is_simulated)
		 VALUES ($1, $1, NULLIF($2::bigint, 0), convert_to($1, 'UTF8'), $3) RETURNING id`,
		alias, owner, simulated).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func create(t *testing.T, s *tickets.Store, u auth.User, title string) tickets.Ticket {
	t.Helper()
	tk, err := s.Create(context.Background(), u, tickets.NewTicket{Title: title})
	if err != nil {
		t.Fatal(err)
	}
	return tk
}

func count(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func wantInvalid(t *testing.T, err error) {
	t.Helper()
	var invalid tickets.ValidationError
	if !errors.As(err, &invalid) {
		t.Fatalf("err = %v, want ValidationError", err)
	}
}

func ptr[T any](v T) *T { return &v }

func TestStoreDemoIsolation(t *testing.T) {
	pool := testutil.NewDB(t)
	ctx := context.Background()
	s := tickets.NewStore(pool)
	staff := addUser(t, pool, "tek@uji", "teknisi", false)
	demoStaff := addUser(t, pool, "tek@demo", "teknisi", true)
	real := create(t, s, addUser(t, pool, "a@uji", "karyawan", false), "Tiket asli")
	demo := create(t, s, addUser(t, pool, "a@demo", "karyawan", true), "Tiket demo")
	if real.IsDemo || !demo.IsDemo {
		t.Fatalf("isDemo: real = %v, demo = %v", real.IsDemo, demo.IsDemo)
	}

	for _, c := range []struct {
		user        auth.User
		own, hidden tickets.Ticket
	}{{staff, real, demo}, {demoStaff, demo, real}} {
		page, err := s.List(ctx, c.user, tickets.Filter{})
		if err != nil {
			t.Fatal(err)
		}
		if page.Total != 1 || len(page.Tickets) != 1 || page.Tickets[0].ID != c.own.ID {
			t.Fatalf("%s: list = %+v", c.user.Email, page)
		}
		if _, err := s.Get(ctx, c.user, c.hidden.ID); !errors.Is(err, tickets.ErrNotFound) {
			t.Fatalf("%s get: %v", c.user.Email, err)
		}
		if _, _, err := s.Update(ctx, c.user, c.hidden.ID, tickets.Patch{Status: ptr("selesai")}); !errors.Is(err, tickets.ErrNotFound) {
			t.Fatalf("%s update: %v", c.user.Email, err)
		}
		if _, _, err := s.AddComment(ctx, c.user, c.hidden.ID, "halo"); !errors.Is(err, tickets.ErrNotFound) {
			t.Fatalf("%s comment: %v", c.user.Email, err)
		}
	}
	if n := count(t, pool, `SELECT count(*) FROM tickets WHERE status <> 'baru'`); n != 0 {
		t.Fatalf("changed tickets = %d", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM ticket_comments`); n != 0 {
		t.Fatalf("comments = %d", n)
	}
}

func TestStoreDeviceLinking(t *testing.T) {
	pool := testutil.NewDB(t)
	ctx := context.Background()
	s := tickets.NewStore(pool)
	emp := addUser(t, pool, "a@uji", "karyawan", false)
	other := addUser(t, pool, "b@uji", "karyawan", false)
	staff := addUser(t, pool, "tek@uji", "teknisi", false)
	demoEmp := addUser(t, pool, "a@demo", "karyawan", true)
	demoStaff := addUser(t, pool, "tek@demo", "teknisi", true)
	theirs := addDevice(t, pool, "PC-B", other.ID, false)
	real := addDevice(t, pool, "PC-DEMO-NYATA", demoEmp.ID, false)
	sim := addDevice(t, pool, "PC-SIM", 0, true)

	for name, c := range map[string]struct {
		user   auth.User
		device int64
	}{
		"karyawan, someone else's": {emp, theirs},
		"karyawan, unknown":        {emp, 999999},
		"staff, unknown":           {staff, 999999},
		"demo karyawan, own real":  {demoEmp, real},
		"demo staff, real":         {demoStaff, theirs},
	} {
		_, err := s.Create(ctx, c.user, tickets.NewTicket{Title: "Printer macet", DeviceID: &c.device})
		t.Log(name)
		wantInvalid(t, err)
	}

	for _, c := range []struct {
		user   auth.User
		device int64
	}{{staff, theirs}, {demoStaff, sim}} {
		tk, err := s.Create(ctx, c.user, tickets.NewTicket{Title: "Printer macet", DeviceID: &c.device})
		if err != nil || tk.DeviceID == nil || *tk.DeviceID != c.device {
			t.Fatalf("%s: ticket = %+v, err = %v", c.user.Email, tk, err)
		}
	}

	// Automatic linking never gives a demo user a real device, nor staff any.
	if tk := create(t, s, demoEmp, "Tanpa perangkat"); tk.DeviceID != nil {
		t.Fatalf("demo karyawan linked to real device %d", *tk.DeviceID)
	}
	addDevice(t, pool, "PC-TEK", staff.ID, false)
	if tk := create(t, s, staff, "Tanpa perangkat"); tk.DeviceID != nil {
		t.Fatalf("staff linked to %d", *tk.DeviceID)
	}
}

func TestStoreAssignee(t *testing.T) {
	pool := testutil.NewDB(t)
	ctx := context.Background()
	s := tickets.NewStore(pool)
	emp := addUser(t, pool, "a@uji", "karyawan", false)
	staff := addUser(t, pool, "tek@uji", "teknisi", false)
	admin := addUser(t, pool, "adm@uji", "admin", false)
	demoStaff := addUser(t, pool, "tek@demo", "teknisi", true)
	tk := create(t, s, emp, "Email tidak masuk")

	for _, id := range []int64{emp.ID, demoStaff.ID, 999999} {
		_, _, err := s.Update(ctx, staff, tk.ID, tickets.Patch{SetAssignee: true, AssigneeID: &id})
		wantInvalid(t, err)
	}

	got, changed, err := s.Update(ctx, staff, tk.ID, tickets.Patch{SetAssignee: true, AssigneeID: &admin.ID})
	if err != nil || !changed || got.AssigneeID == nil || *got.AssigneeID != admin.ID || *got.AssigneeName != admin.Name {
		t.Fatalf("assign: %+v changed=%v err=%v", got, changed, err)
	}
	page, err := s.List(ctx, staff, tickets.Filter{Assignee: admin.ID})
	if err != nil || page.Total != 1 {
		t.Fatalf("filter by assignee: %+v, %v", page, err)
	}
	got, changed, err = s.Update(ctx, staff, tk.ID, tickets.Patch{SetAssignee: true})
	if err != nil || !changed || got.AssigneeID != nil {
		t.Fatalf("unassign: %+v changed=%v err=%v", got, changed, err)
	}
}

func TestStoreUpdateWithoutChangeWritesNothing(t *testing.T) {
	pool := testutil.NewDB(t)
	ctx := context.Background()
	s := tickets.NewStore(pool)
	staff := addUser(t, pool, "tek@uji", "teknisi", false)
	tk := create(t, s, staff, "Jaringan putus")
	closed, _, err := s.Update(ctx, staff, tk.ID, tickets.Patch{Status: ptr("selesai")})
	if err != nil {
		t.Fatal(err)
	}
	events := count(t, pool, `SELECT count(*) FROM ticket_events`)

	again, changed, err := s.Update(ctx, staff, tk.ID, tickets.Patch{Status: ptr("selesai")})
	if err != nil || changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	if !again.ClosedAt.Equal(*closed.ClosedAt) || !again.UpdatedAt.Equal(closed.UpdatedAt) {
		t.Fatalf("timestamps moved: %+v -> %+v", closed, again)
	}
	if n := count(t, pool, `SELECT count(*) FROM ticket_events`); n != events {
		t.Fatalf("events = %d, want %d", n, events)
	}
}

func TestStoreUpdateRefusesKaryawan(t *testing.T) {
	pool := testutil.NewDB(t)
	s := tickets.NewStore(pool)
	emp := addUser(t, pool, "a@uji", "karyawan", false)
	tk := create(t, s, emp, "Layar berkedip")

	_, _, err := s.Update(context.Background(), emp, tk.ID, tickets.Patch{Status: ptr("selesai")})
	if !errors.Is(err, tickets.ErrForbidden) {
		t.Fatalf("err = %v, want ErrForbidden", err)
	}
}

func TestStoreChangeIsAtomic(t *testing.T) {
	pool := testutil.NewDB(t)
	ctx := context.Background()
	s := tickets.NewStore(pool)
	staff := addUser(t, pool, "tek@uji", "teknisi", false)
	tk := create(t, s, staff, "Aplikasi crash")
	if _, err := pool.Exec(ctx, `DROP TABLE audit_log`); err != nil {
		t.Fatal(err)
	}

	if _, err := s.Create(ctx, staff, tickets.NewTicket{Title: "Tiket kedua"}); err == nil {
		t.Fatal("create: want error")
	}
	if _, _, err := s.Update(ctx, staff, tk.ID, tickets.Patch{Status: ptr("selesai")}); err == nil {
		t.Fatal("update: want error")
	}
	if _, _, err := s.AddComment(ctx, staff, tk.ID, "halo"); err == nil {
		t.Fatal("comment: want error")
	}
	for sql, want := range map[string]int{
		`SELECT count(*) FROM tickets`:                        1,
		`SELECT count(*) FROM tickets WHERE status <> 'baru'`: 0,
		`SELECT count(*) FROM ticket_events`:                  1,
		`SELECT count(*) FROM ticket_comments`:                0,
	} {
		if n := count(t, pool, sql); n != want {
			t.Fatalf("%s = %d, want %d", sql, n, want)
		}
	}
}

// "terbuka" lists every ticket that is not done, as the dashboard counts them.
func TestStoreListOpenTickets(t *testing.T) {
	pool := testutil.NewDB(t)
	ctx := context.Background()
	s := tickets.NewStore(pool)
	emp := addUser(t, pool, "a@uji", "karyawan", false)
	staff := addUser(t, pool, "tek@uji", "teknisi", false)
	for _, status := range []string{"baru", "dikerjakan", "menunggu", "selesai"} {
		tk := create(t, s, emp, "Tiket "+status)
		if status == "baru" {
			continue
		}
		if _, _, err := s.Update(ctx, staff, tk.ID, tickets.Patch{Status: &status}); err != nil {
			t.Fatal(err)
		}
	}

	page, err := s.List(ctx, staff, tickets.Filter{Status: tickets.StatusOpen})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 3 {
		t.Fatalf("open = %d, want 3", page.Total)
	}
	for _, tk := range page.Tickets {
		if tk.Status == tickets.StatusDone {
			t.Fatalf("done ticket listed: %+v", tk)
		}
	}
	if _, err := s.List(ctx, staff, tickets.Filter{Status: "tutup"}); err == nil {
		t.Fatal("unknown status accepted")
	}
}
