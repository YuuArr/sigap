package demo

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math/rand/v2"
	"time"

	"github.com/YuuArr/meja-bantu/internal/auth"
	"github.com/YuuArr/meja-bantu/internal/devices"
	"github.com/YuuArr/meja-bantu/internal/tickets"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	beatEvery      = time.Minute
	minTicketDelay = 10 * time.Minute
	maxTicketDelay = 20 * time.Minute
	// How soon waking up is noticed; an idle poll only reads memory.
	pollEvery = time.Second
)

// Simulator plays the agents of the online simulated PCs and the employees who
// report problems. It is not safe for concurrent use.
type Simulator struct {
	// Active reports whether anybody is using the server; nil means always.
	Active func(time.Time) bool

	pool  *pgxpool.Pool
	pub   devices.Publisher
	store *tickets.Store
	rng   *rand.Rand

	awake      bool
	nextBeat   time.Time
	nextTicket time.Time
}

func NewSimulator(pool *pgxpool.Pool, pub devices.Publisher, rng *rand.Rand) *Simulator {
	return &Simulator{pool: pool, pub: pub, store: tickets.NewStore(pool), rng: rng}
}

// Run simulates until ctx ends.
func (s *Simulator) Run(ctx context.Context) {
	ticker := time.NewTicker(pollEvery)
	defer ticker.Stop()
	for {
		if err := s.Step(ctx, time.Now()); err != nil && ctx.Err() == nil {
			log.Printf("demo: simulator: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Step does what is due at now. While idle it does nothing; on waking it sends
// heartbeats at once and starts the wait for the next ticket anew.
func (s *Simulator) Step(ctx context.Context, now time.Time) error {
	if s.Active != nil && !s.Active(now) {
		s.awake = false
		return nil
	}
	if !s.awake {
		s.awake = true
		s.nextBeat = now
		s.nextTicket = now.Add(s.ticketDelay())
	}
	var errs []error
	if !now.Before(s.nextBeat) {
		s.nextBeat = now.Add(beatEvery)
		errs = append(errs, s.Tick(ctx))
	}
	if !now.Before(s.nextTicket) {
		s.nextTicket = now.Add(s.ticketDelay())
		errs = append(errs, s.openTicket(ctx))
	}
	return errors.Join(errs...)
}

func (s *Simulator) ticketDelay() time.Duration {
	return minTicketDelay + time.Duration(s.rng.Int64N(int64(maxTicketDelay-minTicketDelay)))
}

type simulated struct {
	ref       devices.Ref
	osVersion string
	ipLocal   string
	// latest is nil when the measurements have been pruned.
	latest *devices.Metrics
}

// loadOnline returns the simulated PCs that are switched on. Those seeded as
// offline were last seen before their row was created; the others never were,
// however long the simulator has rested.
func (s *Simulator) loadOnline(ctx context.Context) ([]simulated, error) {
	rows, err := s.pool.Query(ctx, `SELECT d.id, d.alias, d.owner_user_id, d.os_version, d.ip_local,
			m.at, m.cpu_pct, m.ram_pct, m.ram_total_mb, m.disks, m.uptime_s, m.startup_count, m.services
		FROM devices d
		LEFT JOIN LATERAL (SELECT * FROM device_metrics WHERE device_id = d.id ORDER BY at DESC LIMIT 1) m ON true
		WHERE d.is_simulated AND d.last_seen_at >= d.created_at
		ORDER BY d.id`)
	if err != nil {
		return nil, fmt.Errorf("load simulated devices: %w", err)
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (simulated, error) {
		var (
			d                 = simulated{ref: devices.Ref{IsSimulated: true}}
			at                *time.Time
			cpu, ram          *float64
			ramTotal, startup *int
			uptime            *int64
			disks             []devices.Disk
			services          map[string]string
		)
		err := row.Scan(&d.ref.ID, &d.ref.Alias, &d.ref.OwnerID, &d.osVersion, &d.ipLocal,
			&at, &cpu, &ram, &ramTotal, &disks, &uptime, &startup, &services)
		if err == nil && at != nil {
			d.latest = &devices.Metrics{At: *at, CPUPct: *cpu, RAMPct: *ram, RAMTotalMB: *ramTotal,
				Disks: disks, UptimeS: *uptime, StartupCount: *startup, Services: services}
		}
		return d, err
	})
	if err != nil {
		return nil, fmt.Errorf("load simulated devices: %w", err)
	}
	return found, nil
}

// Tick sends one heartbeat for every simulated PC that is switched on.
func (s *Simulator) Tick(ctx context.Context) error {
	found, err := s.loadOnline(ctx)
	if err != nil {
		return err
	}
	var errs []error
	for _, d := range found {
		now := time.Now()
		hb := s.next(d, now)
		status, err := devices.RecordHeartbeat(ctx, s.pool, d.ref.ID, hb)
		if errors.Is(err, devices.ErrNotFound) {
			continue // Replaced by a reset during this tick.
		}
		if err != nil {
			errs = append(errs, err)
			continue
		}
		s.pub.Publish(devices.UpdatedEvent(d.ref, status, hb, now))
	}
	return errors.Join(errs...)
}

// next drifts the PC's latest measurement a little. A nearly full memory or
// drive stays so, and a healthy one stays below the warning threshold.
func (s *Simulator) next(d simulated, now time.Time) devices.Heartbeat {
	m := d.latest
	if m == nil {
		fresh := newMetrics(s.rng, false, false)
		fresh.At = now
		m = &fresh
	}
	disks := make([]devices.Disk, len(m.Disks))
	for i, disk := range m.Disks {
		disk.UsedPct = s.drift(disk.UsedPct, 0.1, 10, devices.DiskWarnPct)
		disks[i] = disk
	}
	return devices.Heartbeat{
		OSVersion:    d.osVersion,
		IPLocal:      d.ipLocal,
		CPUPct:       clamp(m.CPUPct+between(s.rng, -8, 8), 2, 95),
		RAMPct:       s.drift(m.RAMPct, 1.5, 20, devices.RAMWarnPct),
		RAMTotalMB:   m.RAMTotalMB,
		Disks:        disks,
		UptimeS:      m.UptimeS + int64(now.Sub(m.At).Seconds()),
		StartupCount: m.StartupCount,
		Services:     m.Services,
	}
}

// drift moves v by at most step, keeping it on its side of the warning threshold.
func (s *Simulator) drift(v, step, floor, warn float64) float64 {
	low, high := floor, warn-2
	if v >= warn {
		low, high = warn+1, 98
	}
	return clamp(v+between(s.rng, -step, step), low, high)
}

func clamp(v, low, high float64) float64 { return min(max(v, low), high) }

// openTicket lets a random demo employee report a problem with their PC. It uses
// the store directly, so the HTTP write limit does not apply.
func (s *Simulator) openTicket(ctx context.Context) error {
	u := auth.User{Role: roleEmployee, IsDemo: true}
	err := s.pool.QueryRow(ctx, `SELECT u.id, u.name FROM users u
		WHERE u.is_demo AND u.role = $1 AND EXISTS (SELECT 1 FROM devices d WHERE d.owner_user_id = u.id)
		ORDER BY u.id OFFSET $2 LIMIT 1`, roleEmployee, s.rng.IntN(owners)).Scan(&u.ID, &u.Name)
	if err != nil {
		return fmt.Errorf("pick demo employee: %w", err)
	}
	t, err := s.store.Create(ctx, u, templates[s.rng.IntN(len(templates))])
	if err != nil {
		return fmt.Errorf("open demo ticket: %w", err)
	}
	s.pub.Publish(tickets.Change("ticket.updated", t, t))
	return nil
}
