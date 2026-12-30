package devices

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// record is a device with its newest measurement, before any redaction.
type record struct {
	ID          int64
	Alias       string
	Hostname    string
	Division    string
	OwnerID     *int64
	OwnerName   *string
	IsSimulated bool
	OSVersion   string
	IPLocal     string
	LastSeen    *time.Time
	OpenTickets int
	// Latest is nil before the first heartbeat.
	Latest *Metrics
}

func (d record) status(now time.Time) string {
	var lastSeen time.Time
	if d.LastSeen != nil {
		lastSeen = *d.LastSeen
	}
	return Status(lastSeen, d.Latest, now)
}

// filter narrows loadDevices; zero values do not filter.
type filter struct {
	ID      int64
	OwnerID int64
	// Division and Query match only what the caller may see of a device.
	Division string
	Query    string
	// SimulatedOnly and RealOnly restrict the kind of device returned.
	SimulatedOnly bool
	RealOnly      bool
	// Demo tells which tickets to count and hides real devices' divisions.
	Demo bool
}

// loadDevices returns the matching devices ordered by alias.
func loadDevices(ctx context.Context, pool *pgxpool.Pool, f filter) ([]record, error) {
	rows, err := pool.Query(ctx, `SELECT d.id, d.alias, d.hostname_alias, d.division, d.owner_user_id, u.name,
			d.is_simulated, d.os_version, d.ip_local, d.last_seen_at,
			(SELECT count(*) FROM tickets t WHERE t.device_id = d.id AND t.status <> 'selesai' AND t.is_demo = $1),
			m.at, m.cpu_pct, m.ram_pct, m.ram_total_mb, m.disks, m.uptime_s, m.startup_count, m.services
		FROM devices d
		LEFT JOIN users u ON u.id = d.owner_user_id
		LEFT JOIN LATERAL (SELECT * FROM device_metrics WHERE device_id = d.id ORDER BY at DESC LIMIT 1) m ON true
		WHERE ($2::bigint = 0 OR d.id = $2)
		  AND ($3::bigint = 0 OR d.owner_user_id = $3)
		  AND ($4::text = '' OR (d.division = $4 AND (d.is_simulated OR NOT $1)))
		  AND ($5::text = '' OR strpos(lower(d.alias), lower($5)) > 0)
		  AND (NOT $6 OR d.is_simulated)
		  AND (NOT $7 OR NOT d.is_simulated)
		ORDER BY d.alias, d.id`,
		f.Demo, f.ID, f.OwnerID, f.Division, f.Query, f.SimulatedOnly, f.RealOnly)
	if err != nil {
		return nil, fmt.Errorf("load devices: %w", err)
	}
	devices, err := pgx.CollectRows(rows, scanRecord)
	if err != nil {
		return nil, fmt.Errorf("load devices: %w", err)
	}
	return devices, nil
}

func scanRecord(row pgx.CollectableRow) (record, error) {
	var (
		d                 record
		at                *time.Time
		cpu, ram          *float64
		ramTotal, startup *int
		uptime            *int64
		disks             []Disk
		services          map[string]string
	)
	err := row.Scan(&d.ID, &d.Alias, &d.Hostname, &d.Division, &d.OwnerID, &d.OwnerName,
		&d.IsSimulated, &d.OSVersion, &d.IPLocal, &d.LastSeen, &d.OpenTickets,
		&at, &cpu, &ram, &ramTotal, &disks, &uptime, &startup, &services)
	if err != nil {
		return d, err
	}
	if at != nil {
		d.Latest = &Metrics{At: *at, CPUPct: *cpu, RAMPct: *ram, RAMTotalMB: *ramTotal, Disks: disks,
			UptimeS: *uptime, StartupCount: *startup, Services: services}
	}
	return d, nil
}

const (
	historyWindow = 24 * time.Hour
	historyPoints = 288
)

// history returns the last 24 hours of a device, oldest first, averaged per
// time bucket so that there are at most historyPoints points.
func history(ctx context.Context, pool *pgxpool.Pool, deviceID int64, now time.Time) ([]Summary, error) {
	since := now.Add(-historyWindow)
	rows, err := pool.Query(ctx, `SELECT at, cpu_pct, ram_pct, disks FROM device_metrics
		WHERE device_id = $1 AND at >= $2 ORDER BY at`, deviceID, since)
	if err != nil {
		return nil, fmt.Errorf("history of device %d: %w", deviceID, err)
	}
	const width = historyWindow / historyPoints
	var (
		points  = []Summary{}
		sum     Summary
		samples float64
		bucket  time.Duration
		at      time.Time
		cpu     float64
		ram     float64
		disks   []Disk
	)
	flush := func() {
		if samples > 0 {
			points = append(points, Summary{At: since.Add(bucket * width),
				CPUPct: sum.CPUPct / samples, RAMPct: sum.RAMPct / samples, DiskPct: sum.DiskPct / samples})
		}
		sum, samples = Summary{}, 0
	}
	_, err = pgx.ForEachRow(rows, []any{&at, &cpu, &ram, &disks}, func() error {
		// A row written after now was read belongs to the last bucket.
		if b := min(at.Sub(since)/width, historyPoints-1); b != bucket {
			flush()
			bucket = b
		}
		sum.CPUPct += cpu
		sum.RAMPct += ram
		sum.DiskPct += MaxDiskPct(disks)
		samples++
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("history of device %d: %w", deviceID, err)
	}
	flush()
	return points, nil
}
