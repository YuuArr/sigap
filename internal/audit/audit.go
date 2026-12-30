// Package audit records who did what.
package audit

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"
)

// Execer is satisfied by *pgxpool.Pool and pgx.Tx.
type Execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// Log adds one audit entry. A nil actorID means the system did it; nil data is
// stored as an empty object. Pass a transaction to commit the entry together
// with the change it describes.
func Log(ctx context.Context, q Execer, actorID *int64, action, target string, data any) error {
	if data == nil {
		data = struct{}{}
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("audit %s: encode data: %w", action, err)
	}
	_, err = q.Exec(ctx, `INSERT INTO audit_log (actor_id, action, target, data) VALUES ($1, $2, $3, $4)`,
		actorID, action, target, string(raw))
	if err != nil {
		return fmt.Errorf("audit %s: %w", action, err)
	}
	return nil
}
