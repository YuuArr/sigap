// Package audit records who did what.
package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

// Execer is satisfied by *pgxpool.Pool and pgx.Tx.
type Execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// Actor is the user who did it. Entries of demo users are marked is_demo and
// deleted after a week (PruneDemo); the others are kept.
type Actor struct {
	ID     int64
	IsDemo bool
}

// Log adds one audit entry. A nil actor means the system did it; nil data is
// stored as an empty object. Pass a transaction to commit the entry together
// with the change it describes.
func Log(ctx context.Context, q Execer, actor *Actor, action, target string, data any) error {
	if data == nil {
		data = struct{}{}
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("audit %s: encode data: %w", action, err)
	}
	var actorID *int64
	demo := false
	if actor != nil {
		actorID, demo = &actor.ID, actor.IsDemo
	}
	_, err = q.Exec(ctx, `INSERT INTO audit_log (actor_id, action, target, data, is_demo) VALUES ($1, $2, $3, $4, $5)`,
		actorID, action, target, string(raw), demo)
	if err != nil {
		return fmt.Errorf("audit %s: %w", action, err)
	}
	return nil
}

// PruneDemo deletes demo entries older than age, which visitors would
// otherwise pile up in the free database. Real entries are never deleted.
func PruneDemo(ctx context.Context, q Execer, age time.Duration) (int64, error) {
	tag, err := q.Exec(ctx, `DELETE FROM audit_log WHERE is_demo AND at < now() - make_interval(secs => $1)`, age.Seconds())
	if err != nil {
		return 0, fmt.Errorf("prune demo audit log: %w", err)
	}
	return tag.RowsAffected(), nil
}
