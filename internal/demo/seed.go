// Package demo runs "PT Sinar Nusantara", the made-up company that visitors
// explore: demo accounts, simulated PCs and tickets about them. Everything it
// creates is marked is_demo or is_simulated.
package demo

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	mrand "math/rand/v2"
	"time"

	"github.com/YuuArr/sigap/internal/auth"
	"github.com/YuuArr/sigap/internal/devices"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	pcsPerDivision = 10
	ticketCount    = 25
	// owners is the demo karyawan and the twelve employees; each has a PC.
	owners = 13
	// seedValue makes every seeding produce the same company.
	seedValue = 2026
	// lockKey serialises seeding and resetting between server processes.
	lockKey = 0x6d656a61 // "meja"

	// historyPoints is one day of 5-minute measurements per PC, the latest
	// included, so that a fresh demo already shows charts.
	historyPoints = 24*12 + 1
	historyStep   = 5 * time.Minute

	roleEmployee = "karyawan"
	osName       = "Windows 11 Pro 23H2"
)

var divisions = []string{"Keuangan", "Pemasaran", "Operasional", "SDM"}

// divisionCodes name the PCs, in the order of divisions.
var divisionCodes = []string{"KEU", "PEM", "OPS", "SDM"}

type person struct {
	email, name, role, division string
}

// people starts with the three demo logins. The demo karyawan and the twelve
// employees after them each own one PC.
var people = []person{
	{"karyawan@demo.sigap", "Sari Wulandari", roleEmployee, "Keuangan"},
	{"teknisi@demo.sigap", "Budi Santoso", "teknisi", "Operasional"},
	{"admin@demo.sigap", "Ratna Kusumawati", "admin", "Operasional"},
	{"andi.pratama@demo.sigap", "Andi Pratama", roleEmployee, "Keuangan"},
	{"dewi.lestari@demo.sigap", "Dewi Lestari", roleEmployee, "Keuangan"},
	{"rizky.ramadhan@demo.sigap", "Rizky Ramadhan", roleEmployee, "Keuangan"},
	{"putri.anggraini@demo.sigap", "Putri Anggraini", roleEmployee, "Pemasaran"},
	{"agus.setiawan@demo.sigap", "Agus Setiawan", roleEmployee, "Pemasaran"},
	{"maya.sari@demo.sigap", "Maya Sari", roleEmployee, "Pemasaran"},
	{"hendra.gunawan@demo.sigap", "Hendra Gunawan", roleEmployee, "Operasional"},
	{"fitri.handayani@demo.sigap", "Fitri Handayani", roleEmployee, "Operasional"},
	{"yoga.saputra@demo.sigap", "Yoga Saputra", roleEmployee, "Operasional"},
	{"nadia.rahmawati@demo.sigap", "Nadia Rahmawati", roleEmployee, "SDM"},
	{"dimas.nugroho@demo.sigap", "Dimas Nugroho", roleEmployee, "SDM"},
	{"lina.marlina@demo.sigap", "Lina Marlina", roleEmployee, "SDM"},
}

// The problem PCs, by position in creation order. No PC has two problems.
var (
	highRAM  = map[int]bool{2: true, 11: true, 23: true, 37: true}
	fullDisk = map[int]bool{5: true, 18: true, 31: true}
	offline  = map[int]bool{8: true, 26: true, 39: true}
)

// member is a created demo user. deviceID is 0 for those without a PC.
type member struct {
	person
	id, deviceID int64
}

// Seed creates the demo company. It fails if demo users already exist.
func Seed(ctx context.Context, pool *pgxpool.Pool) error {
	return rebuild(ctx, pool, seed)
}

// SeedIfEmpty creates the demo company unless there is one already.
func SeedIfEmpty(ctx context.Context, pool *pgxpool.Pool) error {
	// Looked up first too: hashing the passwords would slow every cold start.
	if exists, err := seededAlready(ctx, pool); err != nil || exists {
		return err
	}
	return rebuild(ctx, pool, func(ctx context.Context, tx pgx.Tx, hashes []string) error {
		// Again under the lock: another process may have seeded meanwhile.
		if exists, err := seededAlready(ctx, tx); err != nil || exists {
			return err
		}
		return seed(ctx, tx, hashes)
	})
}

// querier is satisfied by *pgxpool.Pool and pgx.Tx.
type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func seededAlready(ctx context.Context, q querier) (exists bool, err error) {
	if err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE is_demo)`).Scan(&exists); err != nil {
		return false, fmt.Errorf("look for demo data: %w", err)
	}
	return exists, nil
}

// rebuild runs fn in one transaction, holding the demo lock, with one password
// hash per demo user.
func rebuild(ctx context.Context, pool *pgxpool.Pool, fn func(context.Context, pgx.Tx, []string) error) error {
	// Demo login needs no password, so these are random and never kept. Hashing
	// happens first to keep the transaction short.
	hashes := make([]string, len(people))
	for i := range hashes {
		hash, err := auth.HashPassword(rand.Text())
		if err != nil {
			return fmt.Errorf("demo password: %w", err)
		}
		hashes[i] = hash
	}
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, lockKey); err != nil {
			return fmt.Errorf("lock demo data: %w", err)
		}
		return fn(ctx, tx, hashes)
	})
}

func seed(ctx context.Context, tx pgx.Tx, hashes []string) error {
	rng := mrand.New(mrand.NewPCG(seedValue, seedValue))
	now := time.Now()

	members := make([]member, len(people))
	for i, p := range people {
		members[i].person = p
		if err := tx.QueryRow(ctx,
			`INSERT INTO users (email, name, password_hash, role, division, is_demo)
			 VALUES ($1, $2, $3, $4, $5, true) RETURNING id`,
			p.email, p.name, hashes[i], p.role, p.division).Scan(&members[i].id); err != nil {
			return fmt.Errorf("insert demo user %s: %w", p.email, err)
		}
	}
	if err := seedDevices(ctx, tx, rng, members); err != nil {
		return err
	}
	if err := backfillMetrics(ctx, tx); err != nil {
		return err
	}
	return seedTickets(ctx, tx, rng, now, members)
}

// seedDevices creates the PCs with one measurement each and records who owns
// which in members.
func seedDevices(ctx context.Context, tx pgx.Tx, rng *mrand.Rand, members []member) error {
	for n := range pcsPerDivision * len(divisions) {
		d, num := n/pcsPerDivision, n%pcsPerDivision+1
		var owner *member
		for i := range members {
			m := &members[i]
			if m.role == roleEmployee && m.division == divisions[d] && m.deviceID == 0 {
				owner = m
				break
			}
		}
		var ownerID *int64
		if owner != nil {
			ownerID = &owner.id
		}

		// An offline PC was last seen before its row was made; the simulator
		// tells by that which PCs to leave silent (see loadOnline).
		// Both times come from the database clock, as heartbeats' do.
		var silent time.Duration
		if offline[n] {
			silent = time.Duration(2+rng.IntN(20)) * time.Hour
		}
		// The key hash is random: a simulated PC never signs in over HTTP.
		key := make([]byte, 32)
		if _, err := rand.Read(key); err != nil {
			return fmt.Errorf("demo agent key: %w", err)
		}
		var id int64
		if err := tx.QueryRow(ctx,
			`INSERT INTO devices (alias, hostname_alias, division, owner_user_id, agent_key_hash,
			   is_simulated, os_version, ip_local, last_seen_at)
			 VALUES ($1, $2, $3, $4, $5, true, $6, $7, now() - make_interval(secs => $8)) RETURNING id`,
			fmt.Sprintf("PC-%s-%02d", divisionCodes[d], num), fmt.Sprintf("SN-%s-%02d", divisionCodes[d], num),
			divisions[d], ownerID, key, osName, fmt.Sprintf("192.168.%d.%d", 10+d, 20+num), silent.Seconds()).
			Scan(&id); err != nil {
			return fmt.Errorf("insert demo device %d: %w", n, err)
		}
		if owner != nil {
			owner.deviceID = id
		}

		m := newMetrics(rng, highRAM[n], fullDisk[n])
		disks, err := json.Marshal(m.Disks)
		if err != nil {
			return fmt.Errorf("encode disks: %w", err)
		}
		services, err := json.Marshal(m.Services)
		if err != nil {
			return fmt.Errorf("encode services: %w", err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO device_metrics
			(device_id, at, cpu_pct, ram_pct, ram_total_mb, disks, uptime_s, startup_count, services)
			VALUES ($1, now() - make_interval(secs => $2), $3, $4, $5, $6, $7, $8, $9)`,
			id, silent.Seconds(), m.CPUPct, m.RAMPct, m.RAMTotalMB, string(disks), m.UptimeS, m.StartupCount,
			string(services)); err != nil {
			return fmt.Errorf("insert metrics of demo device %d: %w", n, err)
		}
	}
	return nil
}

// backfillMetrics adds, in one statement, the day before each simulated PC's
// only measurement: one point every 5 minutes ending at its last heartbeat.
// The shape follows an office day in Jakarta: busy from 08:00 to 17:00 with a
// lunch dip, quiet at night, plus per-point noise and an occasional spike.
// The noise comes from hashtext, so a rebuild draws the same history. Memory
// drifts slowly (at most about 1.5 points per step, easing in from the latest
// value) and stays on the same side of the warning threshold; drives keep
// their latest values.
func backfillMetrics(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `INSERT INTO device_metrics
		(device_id, at, cpu_pct, ram_pct, ram_total_mb, disks, uptime_s, startup_count, services)
		SELECT p.device_id, p.at,
		  least(97, greatest(2, (p.cpu_pct * 0.6 + 8) * p.busy + 6 * p.noise
		    + CASE WHEN p.spike THEN 30 * p.busy ELSE 0 END)),
		  CASE WHEN p.ram_pct >= $2
		    THEN least(98, greatest($2 + 0.5, p.ram_pct + p.ram_shift))
		    ELSE least($2 - 2, greatest(10, p.ram_pct + p.ram_shift)) END,
		  p.ram_total_mb, p.disks, p.uptime_s, p.startup_count, p.services
		FROM (
		  SELECT s.*,
		    CASE WHEN s.hour >= 12 AND s.hour < 13 THEN 0.6
		         WHEN s.hour >= 8 AND s.hour < 17 THEN 1.0
		         ELSE 0.3 END AS busy,
		    hashtext(s.device_id || ':' || s.i) / 2147483648.0 AS noise,
		    abs(hashtext(s.device_id || ':spike:' || s.i)) % 37 = 0 AS spike,
		    least(1, s.i / 12.0) * (2.5 * sin(s.i / 9.0 + s.device_id)
		      + 0.6 * hashtext(s.device_id || ':ram:' || s.i) / 2147483648.0) AS ram_shift
		  FROM (
		    SELECT m.device_id, m.at - make_interval(secs => $1 * i) AS at, i,
		      extract(hour FROM (m.at - make_interval(secs => $1 * i)) AT TIME ZONE 'Asia/Jakarta') AS hour,
		      m.cpu_pct, m.ram_pct, m.ram_total_mb, m.disks,
		      greatest(m.uptime_s - $1 * i, 60) AS uptime_s, m.startup_count, m.services
		    FROM device_metrics m
		    JOIN devices d ON d.id = m.device_id AND d.is_simulated
		    CROSS JOIN generate_series(1, $3::int) AS i
		  ) s
		) p
		ORDER BY p.device_id, p.i DESC`,
		historyStep.Seconds(), devices.RAMWarnPct, historyPoints-1)
	if err != nil {
		return fmt.Errorf("backfill demo metrics: %w", err)
	}
	return nil
}

// newMetrics is a first measurement, with memory or drive C nearly full on request.
func newMetrics(rng *mrand.Rand, ramHigh, diskFull bool) devices.Metrics {
	ramPct := between(rng, 35, 75)
	if ramHigh {
		ramPct = between(rng, 92, 96)
	}
	diskPct := between(rng, 30, 75)
	if diskFull {
		diskPct = between(rng, 92, 96)
	}
	return devices.Metrics{
		CPUPct:     between(rng, 5, 60),
		RAMPct:     ramPct,
		RAMTotalMB: []int{8192, 16384}[rng.IntN(2)],
		Disks: []devices.Disk{
			{Mount: "C:", TotalGB: 256, UsedPct: diskPct},
			{Mount: "D:", TotalGB: 512, UsedPct: between(rng, 15, 70)},
		},
		UptimeS:      int64(3600 + rng.IntN(5*24*3600)),
		StartupCount: 4 + rng.IntN(12),
		Services:     map[string]string{"Spooler": "running", "wuauserv": "running", "WinDefend": "running"},
	}
}

func between(rng *mrand.Rand, low, high float64) float64 {
	return low + rng.Float64()*(high-low)
}

// seedStatuses is how the demo tickets are spread.
var seedStatuses = []struct {
	status string
	count  int
}{{"baru", 7}, {"dikerjakan", 7}, {"menunggu", 4}, {"selesai", ticketCount - 18}}

// seedTickets writes the tickets with their history. It bypasses the ticket
// store because they are dated in the past and must not fill the audit log.
func seedTickets(ctx context.Context, tx pgx.Tx, rng *mrand.Rand, now time.Time, members []member) error {
	var staff, requesters []member
	for _, m := range members {
		switch {
		case m.deviceID != 0:
			requesters = append(requesters, m)
		case m.role != roleEmployee:
			staff = append(staff, m)
		}
	}
	var statuses []string
	for _, s := range seedStatuses {
		for range s.count {
			statuses = append(statuses, s.status)
		}
	}
	rng.Shuffle(len(statuses), func(i, j int) { statuses[i], statuses[j] = statuses[j], statuses[i] })

	for i, status := range statuses {
		tpl := templates[i%len(templates)]
		// The demo karyawan comes first, so their page is never empty.
		who := requesters[i%len(requesters)]
		assignee := staff[rng.IntN(len(staff))]
		created := now.Add(-time.Duration(2+rng.IntN(10*24)) * time.Hour)
		updated := created
		var assigneeID *int64
		var closed *time.Time
		if status != "baru" {
			assigneeID = &assignee.id
			updated = created.Add(time.Duration(10+rng.IntN(100)) * time.Minute)
		}
		if status == "selesai" {
			closed = &updated
		}

		var id int64
		if err := tx.QueryRow(ctx,
			`INSERT INTO tickets (title, body, status, priority, category, requester_id, assignee_id,
			   device_id, is_demo, created_at, updated_at, closed_at)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, true, $9, $10, $11) RETURNING id`,
			tpl.Title, tpl.Body, status, tpl.Priority, tpl.Category, who.id, assigneeID,
			who.deviceID, created, updated, closed).Scan(&id); err != nil {
			return fmt.Errorf("insert demo ticket: %w", err)
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO ticket_events (ticket_id, actor_id, kind, data, at)
			 VALUES ($1, $2, 'created', jsonb_build_object('status', 'baru', 'priority', $3::text, 'deviceId', $4::bigint), $5)`,
			id, who.id, tpl.Priority, who.deviceID, created); err != nil {
			return fmt.Errorf("insert demo ticket event: %w", err)
		}
		if status == "baru" {
			continue
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO ticket_events (ticket_id, actor_id, kind, data, at)
			 VALUES ($1, $2, 'updated', jsonb_build_object(
			   'status', jsonb_build_object('from', 'baru', 'to', $3::text),
			   'assigneeId', jsonb_build_object('from', NULL, 'to', $2::bigint)), $4)`,
			id, assignee.id, status, updated); err != nil {
			return fmt.Errorf("insert demo ticket event: %w", err)
		}
		if _, err := tx.Exec(ctx,
			`WITH c AS (INSERT INTO ticket_comments (ticket_id, author_id, body, created_at)
			   VALUES ($1, $2, $3, $4) RETURNING id)
			 INSERT INTO ticket_events (ticket_id, actor_id, kind, data, at)
			 SELECT $1, $2, 'comment', jsonb_build_object('commentId', id), $4 FROM c`,
			id, assignee.id, staffReplies[status], updated); err != nil {
			return fmt.Errorf("insert demo comment: %w", err)
		}
	}
	return nil
}
