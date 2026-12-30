package db_test

import (
	"context"
	"testing"
	"time"

	"github.com/YuuArr/meja-bantu/internal/db"
	"github.com/YuuArr/meja-bantu/internal/testutil"
)

func TestOpenRunsMigrations(t *testing.T) {
	ctx := context.Background()
	pool := testutil.NewDB(t)

	again, err := db.Open(ctx, pool.Config().ConnString())
	if err != nil {
		t.Fatalf("second Open: %v", err)
	}
	defer again.Close()

	for _, table := range []string{
		"users", "sessions", "enroll_tokens", "devices", "device_metrics",
		"tickets", "ticket_comments", "ticket_events", "audit_log",
	} {
		var exists bool
		err := again.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM pg_tables WHERE schemaname = current_schema() AND tablename = $1)`,
			table).Scan(&exists)
		if err != nil {
			t.Fatal(err)
		}
		if !exists {
			t.Errorf("table %s missing", table)
		}
	}
}

func TestSchemaRejectsUnknownValues(t *testing.T) {
	ctx := context.Background()
	pool := testutil.NewDB(t)
	var userID int64
	err := pool.QueryRow(ctx,
		`INSERT INTO users (email, name, password_hash, role) VALUES ('a@b.test', 'A', 'x', 'karyawan') RETURNING id`,
	).Scan(&userID)
	if err != nil {
		t.Fatal(err)
	}

	for name, sql := range map[string]string{
		"role":     `INSERT INTO users (email, name, password_hash, role) VALUES ('c@d.test', 'C', 'x', 'bos')`,
		"status":   `INSERT INTO tickets (title, requester_id, status) SELECT 'judul', id, 'ditunda' FROM users`,
		"priority": `INSERT INTO tickets (title, requester_id, priority) SELECT 'judul', id, 'genting' FROM users`,
	} {
		if _, err := pool.Exec(ctx, sql); err == nil {
			t.Errorf("unknown %s accepted", name)
		}
	}
}

// Neon drops idle connections; the next query must still succeed.
func TestPoolRecoversFromDroppedConnection(t *testing.T) {
	ctx := context.Background()
	pool := testutil.NewDB(t)
	killer := testutil.NewDB(t)

	conns := pool.AcquireAllIdle(ctx)
	if len(conns) == 0 {
		t.Fatal("no idle connection to drop")
	}
	pids := make([]uint32, 0, len(conns))
	for _, c := range conns {
		pids = append(pids, c.Conn().PgConn().PID())
		c.Release()
	}
	for _, pid := range pids {
		if _, err := killer.Exec(ctx, `SELECT pg_terminate_backend($1)`, int32(pid)); err != nil {
			t.Fatal(err)
		}
	}
	// pgxpool checks a connection on acquire once it has been idle for over a second.
	time.Sleep(1100 * time.Millisecond)

	var one int
	if err := pool.QueryRow(ctx, `SELECT 1`).Scan(&one); err != nil {
		t.Fatalf("query after dropped connection: %v", err)
	}
}
