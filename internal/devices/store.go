package devices

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// RecordHeartbeat is the one write path for heartbeats, shared by the agent API
// and the demo simulator. It validates hb, updates the device and adds a metrics
// row in one transaction, and returns the device's new status. Publishing the
// change is up to the caller.
func RecordHeartbeat(ctx context.Context, pool *pgxpool.Pool, deviceID int64, hb Heartbeat) (string, error) {
	if err := hb.Validate(); err != nil {
		return "", err
	}
	// The columns hold an empty list and object, never JSON null.
	if hb.Disks == nil {
		hb.Disks = []Disk{}
	}
	if hb.Services == nil {
		hb.Services = map[string]string{}
	}
	disks, err := json.Marshal(hb.Disks)
	if err != nil {
		return "", fmt.Errorf("encode disks: %w", err)
	}
	services, err := json.Marshal(hb.Services)
	if err != nil {
		return "", fmt.Errorf("encode services: %w", err)
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return "", fmt.Errorf("record heartbeat: %w", err)
	}
	defer tx.Rollback(ctx) // No-op after Commit.

	tag, err := tx.Exec(ctx, `UPDATE devices SET last_seen_at = now(), os_version = $2, ip_local = $3 WHERE id = $1`,
		deviceID, hb.OSVersion, hb.IPLocal)
	if err != nil {
		return "", fmt.Errorf("update device %d: %w", deviceID, err)
	}
	if tag.RowsAffected() == 0 {
		return "", ErrNotFound
	}
	_, err = tx.Exec(ctx, `INSERT INTO device_metrics
		(device_id, cpu_pct, ram_pct, ram_total_mb, disks, uptime_s, startup_count, services)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		deviceID, hb.CPUPct, hb.RAMPct, hb.RAMTotalMB, string(disks), hb.UptimeS, hb.StartupCount, string(services))
	if err != nil {
		return "", fmt.Errorf("insert metrics of device %d: %w", deviceID, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return "", fmt.Errorf("record heartbeat: %w", err)
	}

	now := time.Now()
	return Status(now, &Metrics{RAMPct: hb.RAMPct, Disks: hb.Disks}, now), nil
}

// PruneMetrics deletes metrics rows older than olderThan and reports how many.
func PruneMetrics(ctx context.Context, pool *pgxpool.Pool, olderThan time.Duration) (int64, error) {
	tag, err := pool.Exec(ctx, `DELETE FROM device_metrics WHERE at < now() - make_interval(secs => $1)`,
		olderThan.Seconds())
	if err != nil {
		return 0, fmt.Errorf("prune metrics: %w", err)
	}
	return tag.RowsAffected(), nil
}
