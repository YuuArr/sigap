package demo

import (
	"context"
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/YuuArr/meja-bantu/internal/devices"
	"github.com/YuuArr/meja-bantu/internal/realtime"
	"github.com/YuuArr/meja-bantu/internal/testutil"
	"github.com/jackc/pgx/v5/pgxpool"
)

type recorder struct{ events []realtime.Event }

func (r *recorder) Publish(ev realtime.Event) { r.events = append(r.events, ev) }

func (r *recorder) count(kind string) (n int) {
	for _, ev := range r.events {
		if ev.Type == kind {
			n++
		}
	}
	return n
}

func seeded(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := testutil.NewDB(t)
	if err := Seed(context.Background(), pool); err != nil {
		t.Fatal(err)
	}
	return pool
}

func count(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) (n int) {
	t.Helper()
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func exec(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

func expect(t *testing.T, pool *pgxpool.Pool, want int, sql string) {
	t.Helper()
	if got := count(t, pool, sql); got != want {
		t.Errorf("%s = %d, want %d", sql, got, want)
	}
}

const latest = `FROM devices d JOIN LATERAL (SELECT * FROM device_metrics
	WHERE device_id = d.id ORDER BY at DESC, id DESC LIMIT 1) m ON true WHERE d.is_simulated`

const maxDisk = `(SELECT max((x->>'usedPct')::float) FROM jsonb_array_elements(m.disks) x)`

const demoCounts = `SELECT (SELECT count(*) FROM users WHERE is_demo) * 1000000
	+ (SELECT count(*) FROM devices WHERE is_simulated) * 1000 + (SELECT count(*) FROM tickets WHERE is_demo)`

func TestSeedCreates40PCsIn4Divisions(t *testing.T) {
	pool := seeded(t)
	expect(t, pool, 40, `SELECT count(*) FROM devices WHERE is_simulated`)
	expect(t, pool, 4, `SELECT count(*) FROM (SELECT division FROM devices WHERE is_simulated
		AND division IN ('Keuangan','Pemasaran','Operasional','SDM') GROUP BY division HAVING count(*) = 10) x`)
	expect(t, pool, 15, `SELECT count(*) FROM users WHERE is_demo AND email = lower(email)`)
	expect(t, pool, 13, `SELECT count(*) FROM users WHERE is_demo AND role = 'karyawan'`)
	expect(t, pool, 3, `SELECT count(*) FROM users WHERE is_demo AND email = role || '@demo.mejabantu'`)
	expect(t, pool, 1, `SELECT count(*) FROM devices d JOIN users u ON u.id = d.owner_user_id
		WHERE d.is_simulated AND u.email = 'karyawan@demo.mejabantu'`)
	expect(t, pool, 25, `SELECT count(*) FROM tickets WHERE is_demo`)
	expect(t, pool, 4, `SELECT count(DISTINCT status) FROM tickets WHERE is_demo`)
	expect(t, pool, 0, `SELECT count(*) FROM tickets t JOIN users u ON u.id = t.requester_id
		LEFT JOIN users a ON a.id = t.assignee_id LEFT JOIN devices d ON d.id = t.device_id
		WHERE NOT u.is_demo OR NOT a.is_demo OR NOT d.is_simulated`)
	expect(t, pool, 0, `SELECT count(*) FROM tickets WHERE (status = 'selesai') <> (closed_at IS NOT NULL)`)
	expect(t, pool, 0, `SELECT count(*) FROM audit_log`)
}

func TestSeedProblemCounts(t *testing.T) {
	pool := seeded(t)
	expect(t, pool, 4, `SELECT count(*) `+latest+` AND m.ram_pct >= 90`)
	expect(t, pool, 3, `SELECT count(*) `+latest+` AND `+maxDisk+` >= 90`)
	expect(t, pool, 3, `SELECT count(*) FROM devices WHERE is_simulated AND last_seen_at < now() - interval '3 minutes'`)
}

// A fresh demo shows a day of history: 24 hours of 5-minute points per PC,
// ending at its last heartbeat, on the same side of the warning thresholds as
// its current state.
func TestSeedBackfills24HoursOfMetrics(t *testing.T) {
	pool := seeded(t)
	expect(t, pool, 40*historyPoints, `SELECT count(*) FROM device_metrics`)
	expect(t, pool, 40, `SELECT count(*) FROM (SELECT device_id FROM device_metrics GROUP BY device_id
		HAVING count(*) = `+strconv.Itoa(historyPoints)+`
		   AND max(at) - min(at) = interval '24 hours'
		   AND count(DISTINCT at) = count(*)) x`)
	// History ends at the last heartbeat, offline PCs included.
	expect(t, pool, 40, `SELECT count(*) FROM devices d WHERE d.is_simulated
		AND d.last_seen_at = (SELECT max(at) FROM device_metrics WHERE device_id = d.id)`)
	// Warning PCs stay at or above 90%, healthy ones below.
	byDevice := `FROM device_metrics m JOIN (SELECT d.id, l.ram_pct AS ram, ` + strings.ReplaceAll(maxDisk, "m.", "l.") + ` AS disk ` +
		strings.Replace(latest, "m ON true", "l ON true", 1) + `) cur ON cur.id = m.device_id`
	expect(t, pool, 0, `SELECT count(*) `+byDevice+` WHERE (cur.ram >= 90) <> (m.ram_pct >= 90)`)
	expect(t, pool, 0, `SELECT count(*) `+byDevice+` WHERE (cur.disk >= 90) <> (`+maxDisk+` >= 90)`)
	expect(t, pool, 4*historyPoints, `SELECT count(*) FROM device_metrics WHERE ram_pct >= 90`)
}

func TestSimulatorTickUsesRecordHeartbeat(t *testing.T) {
	ctx := context.Background()
	pool := seeded(t)
	pub := &recorder{}
	sim := NewSimulator(pool, pub, rand.New(rand.NewPCG(1, 2)))
	// As after a long idle stretch: every PC looks stale.
	exec(t, pool, `UPDATE devices SET last_seen_at = last_seen_at - interval '1 hour', created_at = created_at - interval '1 hour'`)

	for range 30 {
		if err := sim.Tick(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if got := pub.count("device.updated"); got != 30*37 {
		t.Fatalf("events = %d, want %d", got, 30*37)
	}
	for _, ev := range pub.events {
		if !ev.Audience.DemoOnly || !ev.Data.(devices.Update).IsSimulated {
			t.Fatalf("event leaks outside the demo: %+v", ev)
		}
	}
	expect(t, pool, 40*historyPoints+30*37, `SELECT count(*) FROM device_metrics`)
	expect(t, pool, 37, `SELECT count(*) FROM devices WHERE last_seen_at > now() - interval '1 minute'`)
	expect(t, pool, 4, `SELECT count(*) `+latest+` AND m.ram_pct >= 90`)
	expect(t, pool, 3, `SELECT count(*) `+latest+` AND `+maxDisk+` >= 90`)
	// Smooth drift.
	expect(t, pool, 0, `SELECT count(*) FROM (SELECT abs(ram_pct - lag(ram_pct) OVER w) AS d
		FROM device_metrics WINDOW w AS (PARTITION BY device_id ORDER BY at, id)) x WHERE d > 3`)
}

func TestSimulatorSkipsWhileIdleAndCatchesUp(t *testing.T) {
	ctx := context.Background()
	pool := seeded(t)
	pub := &recorder{}
	sim := NewSimulator(pool, pub, rand.New(rand.NewPCG(1, 2)))
	active := false
	sim.Active = func(time.Time) bool { return active }
	start := time.Now()
	step := func(after time.Duration, wantBeats, wantTickets int) {
		t.Helper()
		pub.events = nil
		if err := sim.Step(ctx, start.Add(after)); err != nil {
			t.Fatal(err)
		}
		if b, k := pub.count("device.updated"), pub.count("ticket.updated"); b != wantBeats || k != wantTickets {
			t.Fatalf("at %v: %d heartbeats and %d tickets, want %d and %d", after, b, k, wantBeats, wantTickets)
		}
	}

	step(0, 0, 0)
	step(time.Hour, 0, 0)
	active = true
	step(time.Hour+time.Second, 37, 0) // Immediately on waking.
	step(time.Hour+30*time.Second, 0, 0)
	step(time.Hour+61*time.Second, 37, 0)
	step(time.Hour+10*time.Minute, 37, 0) // No ticket before 10 minutes.
	step(time.Hour+21*time.Minute, 37, 1) // One by 20 minutes.
	ticket := pub.events[len(pub.events)-1]
	if !ticket.Audience.DemoOnly || ticket.Audience.UserID == 0 {
		t.Fatalf("ticket audience = %+v", ticket.Audience)
	}
	expect(t, pool, 26, `SELECT count(*) FROM tickets t JOIN devices d ON d.id = t.device_id
		JOIN users u ON u.id = t.requester_id WHERE t.is_demo AND d.is_simulated AND u.is_demo AND d.owner_user_id = u.id`)
	active = false
	step(2*time.Hour, 0, 0)
	active = true
	step(3*time.Hour, 37, 0) // Catches up, without a burst of tickets.
}

func TestSimulatorOpensManyTicketsBeyondTheHTTPLimit(t *testing.T) {
	ctx := context.Background()
	pool := seeded(t)
	sim := NewSimulator(pool, &recorder{}, rand.New(rand.NewPCG(3, 4)))
	for range 60 {
		if err := sim.openTicket(ctx); err != nil {
			t.Fatal(err)
		}
	}
	expect(t, pool, 85, `SELECT count(*) FROM tickets WHERE is_demo`)
	// Simulated tickets' audit rows are demo rows, which maintenance prunes.
	expect(t, pool, 60, `SELECT count(*) FROM audit_log WHERE is_demo`)
	expect(t, pool, 0, `SELECT count(*) FROM audit_log WHERE NOT is_demo`)
}

func TestResetKeepsRealDeviceUsersAndAudit(t *testing.T) {
	ctx := context.Background()
	pool := seeded(t)
	exec(t, pool, `INSERT INTO users (email, name, password_hash, role) VALUES ('asli@contoh.id', 'Asli', 'x', 'karyawan')`)
	exec(t, pool, `INSERT INTO devices (alias, hostname_alias, owner_user_id, agent_key_hash, last_seen_at)
		SELECT 'LAPTOP-ASLI', 'h', id, '\x01', now() FROM users WHERE email = 'asli@contoh.id'`)
	exec(t, pool, `INSERT INTO device_metrics (device_id, cpu_pct, ram_pct, ram_total_mb, uptime_s, startup_count)
		SELECT id, 1, 2, 3, 4, 5 FROM devices WHERE alias = 'LAPTOP-ASLI'`)
	exec(t, pool, `INSERT INTO tickets (title, requester_id, device_id)
		SELECT 'Tiket asli', owner_user_id, id FROM devices WHERE alias = 'LAPTOP-ASLI'`)
	exec(t, pool, `INSERT INTO ticket_comments (ticket_id, author_id, body)
		SELECT id, requester_id, 'halo' FROM tickets WHERE title = 'Tiket asli'`)
	exec(t, pool, `INSERT INTO audit_log (actor_id, action, target)
		SELECT id, 'auth.login', 'user:' || id FROM users WHERE is_demo`)
	const realRows = `SELECT (SELECT count(*) FROM users WHERE email = 'asli@contoh.id')
		+ (SELECT count(*) FROM devices WHERE alias = 'LAPTOP-ASLI' AND owner_user_id IS NOT NULL)
		+ (SELECT count(*) FROM device_metrics m JOIN devices d ON d.id = m.device_id WHERE NOT d.is_simulated)
		+ (SELECT count(*) FROM tickets WHERE title = 'Tiket asli' AND device_id IS NOT NULL AND NOT is_demo)
		+ (SELECT count(*) FROM ticket_comments WHERE body = 'halo')`
	oldDemo := count(t, pool, `SELECT max(id) FROM users WHERE is_demo`)

	if err := Reset(ctx, pool); err != nil {
		t.Fatal(err)
	}
	expect(t, pool, 5, realRows)
	expect(t, pool, 15, `SELECT count(*) FROM audit_log`)
	if n := count(t, pool, `SELECT count(*) FROM users WHERE is_demo AND id <= $1`, oldDemo); n != 0 {
		t.Errorf("%d old demo users survived", n)
	}
}

func TestResetIsIdempotent(t *testing.T) {
	ctx := context.Background()
	pool := seeded(t)
	const want = 15_040_025
	for range 2 {
		if err := Reset(ctx, pool); err != nil {
			t.Fatal(err)
		}
		expect(t, pool, want, demoCounts)
	}
	expect(t, pool, 40*historyPoints, `SELECT count(*) FROM device_metrics`)
}

func TestResetDeletesNothingWhenSeedingFails(t *testing.T) {
	ctx := context.Background()
	pool := seeded(t)
	old := count(t, pool, `SELECT max(id) FROM users`)
	exec(t, pool, `ALTER TABLE tickets ADD CONSTRAINT no_more CHECK (false) NOT VALID`)
	if err := Reset(ctx, pool); err == nil {
		t.Fatal("reset succeeded")
	}
	expect(t, pool, 15_040_025, demoCounts)
	if got := count(t, pool, `SELECT max(id) FROM users`); got != old {
		t.Errorf("users were replaced: max id %d, was %d", got, old)
	}
}

func TestSeedIfEmptySeedsOnce(t *testing.T) {
	ctx := context.Background()
	pool := testutil.NewDB(t)
	for range 2 {
		if err := SeedIfEmpty(ctx, pool); err != nil {
			t.Fatal(err)
		}
	}
	expect(t, pool, 15_040_025, demoCounts)
}

func TestNextResetIsThreeInJakarta(t *testing.T) {
	loc, err := time.LoadLocation(resetZone)
	if err != nil {
		t.Fatal(err)
	}
	for now, want := range map[string]string{
		"2026-03-01T19:59:00Z": "2026-03-01T20:00:00Z",
		"2026-03-01T20:00:00Z": "2026-03-02T20:00:00Z",
		"2026-03-02T10:00:00Z": "2026-03-02T20:00:00Z",
	} {
		at, _ := time.Parse(time.RFC3339, now)
		if got := nextReset(at, loc).UTC().Format(time.RFC3339); got != want {
			t.Errorf("nextReset(%s) = %s, want %s", now, got, want)
		}
	}
}

// A server that slept through 03:00 (Render stops idle instances) resets on boot.
func TestResetIfStaleCatchesUpAMissedNight(t *testing.T) {
	ctx := context.Background()
	pool := seeded(t)

	if done, err := ResetIfStale(ctx, pool, 24*time.Hour); err != nil || done {
		t.Fatalf("fresh demo: reset = %v, err = %v", done, err)
	}
	exec(t, pool, `UPDATE tickets SET title = 'diubah pengunjung' WHERE is_demo`)
	exec(t, pool, `UPDATE users SET created_at = now() - interval '25 hours' WHERE is_demo`)

	if done, err := ResetIfStale(ctx, pool, 24*time.Hour); err != nil || !done {
		t.Fatalf("stale demo: reset = %v, err = %v", done, err)
	}
	expect(t, pool, 0, `SELECT count(*) FROM tickets WHERE title = 'diubah pengunjung'`)
	expect(t, pool, 0, `SELECT count(*) FROM users WHERE is_demo AND created_at < now() - interval '1 hour'`)
	expect(t, pool, 15_040_025, demoCounts)
}

func TestResetIfStaleWithoutDemoDoesNothing(t *testing.T) {
	pool := testutil.NewDB(t)
	if done, err := ResetIfStale(context.Background(), pool, 24*time.Hour); err != nil || done {
		t.Fatalf("reset = %v, err = %v", done, err)
	}
	expect(t, pool, 0, `SELECT count(*) FROM users`)
}
