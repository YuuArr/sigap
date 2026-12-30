package main

import (
	"bytes"
	"context"
	"log"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/YuuArr/meja-bantu/internal/activity"
	"github.com/YuuArr/meja-bantu/internal/realtime"
	"github.com/YuuArr/meja-bantu/internal/testutil"
)

func TestStartDemoSurvivesSeedFailure(t *testing.T) {
	pool := testutil.NewDB(t)
	pool.Close() // every query now fails
	var logged bytes.Buffer
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // background jobs end at once
	hub := realtime.NewHub()

	startDemo(ctx, pool, hub, activity.NewTracker(hub))

	if !strings.Contains(logged.String(), "demo: seed") {
		t.Fatalf("log = %q, want the seed failure", logged.String())
	}
}

func TestNextMaintenanceIs0330Jakarta(t *testing.T) {
	loc, err := time.LoadLocation(maintenanceZone)
	if err != nil {
		t.Fatal(err)
	}
	at := func(day, hour, minute int) time.Time { return time.Date(2026, 3, day, hour, minute, 0, 0, loc) }
	for _, tc := range []struct{ now, want time.Time }{
		{at(10, 1, 0), at(10, 3, 30)},
		{at(10, 3, 30), at(11, 3, 30)},
		{at(10, 23, 0), at(11, 3, 30)},
		// 21:00 UTC is already 04:00 the next day in Jakarta.
		{time.Date(2026, 3, 9, 21, 0, 0, 0, time.UTC), at(11, 3, 30)},
	} {
		if got := nextMaintenance(tc.now, loc); !got.Equal(tc.want) {
			t.Errorf("nextMaintenance(%v) = %v, want %v", tc.now, got, tc.want)
		}
	}
}

func TestMaintainPrunesOldMetricsSessionsAndDemoAudit(t *testing.T) {
	pool := testutil.NewDB(t)
	ctx := context.Background()
	exec := func(sql string) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO users (id, email, name, role, password_hash) VALUES (1, 'a@b.test', 'A', 'karyawan', 'x')`)
	exec(`INSERT INTO sessions (token_hash, user_id, csrf_token, expires_at) VALUES ('\x01', 1, 'c', now() - interval '1 hour')`)
	exec(`INSERT INTO devices (id, alias, hostname_alias, agent_key_hash) VALUES (1, 'PC-1', 'PC-1', 'k')`)
	exec(`INSERT INTO device_metrics (device_id, at, cpu_pct, ram_pct, ram_total_mb, disks, uptime_s, startup_count, services)
		VALUES (1, now() - interval '8 days', 1, 1, 1, '[]', 1, 1, '{}'),
		       (1, now() - interval '6 days', 1, 1, 1, '[]', 1, 1, '{}')`)
	exec(`INSERT INTO audit_log (actor_id, action, target, is_demo, at)
		VALUES (5, 'a', 'x', true, now() - interval '8 days'), (1, 'b', 'x', false, now() - interval '90 days')`)

	maintain(ctx, pool)

	var metrics, sessions, demoAudit, realAudit int
	err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM device_metrics), (SELECT count(*) FROM sessions),
		(SELECT count(*) FROM audit_log WHERE is_demo), (SELECT count(*) FROM audit_log WHERE NOT is_demo)`).
		Scan(&metrics, &sessions, &demoAudit, &realAudit)
	if err != nil {
		t.Fatal(err)
	}
	if metrics != 1 || sessions != 0 || demoAudit != 0 || realAudit != 1 {
		t.Fatalf("metrics = %d, sessions = %d, demo audit = %d, real audit = %d; want 1, 0, 0, 1",
			metrics, sessions, demoAudit, realAudit)
	}
}
