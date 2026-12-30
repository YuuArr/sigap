package main

import (
	"context"
	"log"
	"time"

	"github.com/YuuArr/meja-bantu/internal/audit"
	"github.com/YuuArr/meja-bantu/internal/auth"
	"github.com/YuuArr/meja-bantu/internal/devices"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	maintenanceZone = "Asia/Jakarta"
	// After the 03:00 demo reset.
	maintenanceHour   = 3
	maintenanceMinute = 30
	metricsRetention  = 7 * 24 * time.Hour
	// Demo visitors' audit entries; real ones are kept for good.
	demoAuditRetention = 7 * 24 * time.Hour
)

// runDailyMaintenance cleans up at once, because a restarted server may have
// missed a night, and then daily at 03:30 Jakarta time until ctx ends.
func runDailyMaintenance(ctx context.Context, pool *pgxpool.Pool) {
	loc, err := time.LoadLocation(maintenanceZone)
	if err != nil {
		log.Printf("maintenance: using UTC: %v", err)
		loc = time.UTC
	}
	for {
		maintain(ctx, pool)
		timer := time.NewTimer(time.Until(nextMaintenance(time.Now(), loc)))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

// nextMaintenance is the first 03:30 in loc after now.
func nextMaintenance(now time.Time, loc *time.Location) time.Time {
	local := now.In(loc)
	at := time.Date(local.Year(), local.Month(), local.Day(), maintenanceHour, maintenanceMinute, 0, 0, loc)
	if !at.After(now) {
		at = at.AddDate(0, 0, 1)
	}
	return at
}

// maintain deletes old metrics, old demo audit entries and expired sessions,
// which would otherwise fill the free database. A failure is logged and retried the next day.
func maintain(ctx context.Context, pool *pgxpool.Pool) {
	if _, err := devices.PruneMetrics(ctx, pool, metricsRetention); err != nil && ctx.Err() == nil {
		log.Printf("maintenance: %v", err)
	}
	if _, err := audit.PruneDemo(ctx, pool, demoAuditRetention); err != nil && ctx.Err() == nil {
		log.Printf("maintenance: %v", err)
	}
	if _, err := auth.DeleteExpiredSessions(ctx, pool); err != nil && ctx.Err() == nil {
		log.Printf("maintenance: %v", err)
	}
}
