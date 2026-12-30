package demo

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	resetZone = "Asia/Jakarta"
	resetHour = 3
)

// Reset deletes the demo data and seeds it anew in one transaction: if seeding
// fails, nothing is deleted. Real users, devices and tickets and the audit log
// are kept.
func Reset(ctx context.Context, pool *pgxpool.Pool) error {
	return rebuild(ctx, pool, replace)
}

// replace deletes the demo data and seeds it anew within tx.
func replace(ctx context.Context, tx pgx.Tx, hashes []string) error {
	// Comments, history, sessions and metrics go with their owners.
	for _, sql := range []string{
		`DELETE FROM tickets WHERE is_demo`,
		`DELETE FROM devices WHERE is_simulated`,
		`DELETE FROM users WHERE is_demo`,
	} {
		if _, err := tx.Exec(ctx, sql); err != nil {
			return fmt.Errorf("delete demo data: %w", err)
		}
	}
	return seed(ctx, tx, hashes)
}

// ResetIfStale resets the demo data when it was seeded more than maxAge ago,
// which happens when the server was asleep at 03:00. It does nothing without
// demo data (SeedIfEmpty creates it) and reports whether it reset.
func ResetIfStale(ctx context.Context, pool *pgxpool.Pool, maxAge time.Duration) (bool, error) {
	// Checked first too: hashing the passwords would slow every cold start.
	if stale, err := demoStale(ctx, pool, maxAge); err != nil || !stale {
		return false, err
	}
	done := false
	err := rebuild(ctx, pool, func(ctx context.Context, tx pgx.Tx, hashes []string) error {
		// Again under the lock: another process may have reset meanwhile.
		stale, err := demoStale(ctx, tx, maxAge)
		if err != nil || !stale {
			return err
		}
		done = true
		return replace(ctx, tx, hashes)
	})
	return done && err == nil, err
}

// demoStale reports whether the demo users were created more than maxAge ago.
// Every seeding creates them anew, so their age is the time since the last one.
func demoStale(ctx context.Context, q querier, maxAge time.Duration) (bool, error) {
	var stale *bool
	err := q.QueryRow(ctx, `SELECT max(created_at) < now() - make_interval(secs => $1) FROM users WHERE is_demo`,
		maxAge.Seconds()).Scan(&stale)
	if err != nil {
		return false, fmt.Errorf("check demo age: %w", err)
	}
	return stale != nil && *stale, nil
}

// nextReset is the first 03:00 in loc after now.
func nextReset(now time.Time, loc *time.Location) time.Time {
	local := now.In(loc)
	at := time.Date(local.Year(), local.Month(), local.Day(), resetHour, 0, 0, 0, loc)
	if !at.After(now) {
		at = at.AddDate(0, 0, 1)
	}
	return at
}

// RunNightlyReset resets the demo data every day at 03:00 Jakarta time until ctx
// ends.
func RunNightlyReset(ctx context.Context, pool *pgxpool.Pool) {
	loc, err := time.LoadLocation(resetZone)
	if err != nil {
		log.Printf("demo: no nightly reset: %v", err)
		return
	}
	for {
		timer := time.NewTimer(time.Until(nextReset(time.Now(), loc)))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		if err := Reset(ctx, pool); err != nil && ctx.Err() == nil {
			log.Printf("demo: nightly reset: %v", err)
		}
	}
}
