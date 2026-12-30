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
	return rebuild(ctx, pool, func(ctx context.Context, tx pgx.Tx, hashes []string) error {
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
	})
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
