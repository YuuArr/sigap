package devices_test

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/YuuArr/meja-bantu/internal/devices"
	"github.com/YuuArr/meja-bantu/internal/testutil"
	"github.com/jackc/pgx/v5/pgxpool"
)

func addDevice(t *testing.T, pool *pgxpool.Pool) int64 {
	t.Helper()
	var id int64
	err := pool.QueryRow(context.Background(), `INSERT INTO devices (alias, hostname_alias, agent_key_hash)
		VALUES ('PC-1', 'PC-1', 'x') RETURNING id`).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func count(t *testing.T, pool *pgxpool.Pool, sql string) (n int) {
	t.Helper()
	if err := pool.QueryRow(context.Background(), sql).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestRecordHeartbeatStoresAndReturnsStatus(t *testing.T) {
	pool := testutil.NewDB(t)
	id := addDevice(t, pool)

	status, err := devices.RecordHeartbeat(context.Background(), pool, id, devices.Heartbeat{
		OSVersion: "Windows 11", IPLocal: "10.0.0.5", CPUPct: 12, RAMPct: 95, RAMTotalMB: 8192,
		UptimeS: 60, StartupCount: 4,
	})

	if err != nil || status != devices.StatusWarning {
		t.Fatalf("status = %q, err = %v", status, err)
	}
	if n := count(t, pool, `SELECT count(*) FROM devices WHERE os_version = 'Windows 11'
		AND ip_local = '10.0.0.5' AND last_seen_at IS NOT NULL`); n != 1 {
		t.Fatal("device not updated")
	}
	if n := count(t, pool, `SELECT count(*) FROM device_metrics WHERE ram_total_mb = 8192
		AND disks = '[]' AND services = '{}'`); n != 1 {
		t.Fatal("metrics row not stored")
	}
}

func TestRecordHeartbeatInvalid(t *testing.T) {
	pool := testutil.NewDB(t)
	id := addDevice(t, pool)
	long := strings.Repeat("x", 300)
	many := map[string]string{}
	for i := range 100 {
		many[strings.Repeat("s", i+1)] = "running"
	}
	for name, hb := range map[string]devices.Heartbeat{
		"cpu over 100":     {CPUPct: 100.1},
		"ram NaN":          {RAMPct: math.NaN()},
		"ram total":        {RAMTotalMB: -1},
		"ram total huge":   {RAMTotalMB: math.MaxInt32 + 1},
		"uptime":           {UptimeS: -1},
		"startup":          {StartupCount: -1},
		"disk pct":         {Disks: []devices.Disk{{UsedPct: -1}}},
		"disk size":        {Disks: []devices.Disk{{TotalGB: -1}}},
		"disk size inf":    {Disks: []devices.Disk{{TotalGB: math.Inf(1)}}},
		"too many disks":   {Disks: make([]devices.Disk, 100)},
		"long os version":  {OSVersion: long},
		"NUL in ip":        {IPLocal: "a\x00"},
		"too many service": {Services: many},
		"NUL in service":   {Services: map[string]string{"a": "\x00"}},
		"long mount":       {Disks: []devices.Disk{{Mount: long}}},
	} {
		_, err := devices.RecordHeartbeat(context.Background(), pool, id, hb)
		if !errors.Is(err, devices.ErrInvalid) {
			t.Errorf("%s: err = %v, want ErrInvalid", name, err)
		}
	}
	if n := count(t, pool, `SELECT count(*) FROM device_metrics`); n != 0 {
		t.Fatalf("metrics rows = %d", n)
	}
}

func TestRecordHeartbeatUnknownDevice(t *testing.T) {
	pool := testutil.NewDB(t)

	_, err := devices.RecordHeartbeat(context.Background(), pool, 999, devices.Heartbeat{})

	if !errors.Is(err, devices.ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
}

func TestRecordHeartbeatIsAtomic(t *testing.T) {
	pool := testutil.NewDB(t)
	id := addDevice(t, pool)
	if _, err := pool.Exec(context.Background(), `DROP TABLE device_metrics`); err != nil {
		t.Fatal(err)
	}

	if _, err := devices.RecordHeartbeat(context.Background(), pool, id, devices.Heartbeat{}); err == nil {
		t.Fatal("want error")
	}
	if n := count(t, pool, `SELECT count(*) FROM devices WHERE last_seen_at IS NOT NULL`); n != 0 {
		t.Fatal("last_seen_at updated without a metrics row")
	}
}

func TestPruneMetricsOlderThan7Days(t *testing.T) {
	pool := testutil.NewDB(t)
	id := addDevice(t, pool)
	for _, age := range []string{"8 days", "7 days 1 hour", "6 days", "0 days"} {
		_, err := pool.Exec(context.Background(), `INSERT INTO device_metrics
			(device_id, at, cpu_pct, ram_pct, ram_total_mb, uptime_s, startup_count)
			VALUES ($1, now() - $2::text::interval, 0, 0, 0, 0, 0)`, id, age)
		if err != nil {
			t.Fatal(err)
		}
	}

	n, err := devices.PruneMetrics(context.Background(), pool, 7*24*time.Hour)

	if err != nil || n != 2 {
		t.Fatalf("pruned = %d, err = %v, want 2", n, err)
	}
	if left := count(t, pool, `SELECT count(*) FROM device_metrics`); left != 2 {
		t.Fatalf("left = %d, want 2", left)
	}
}
