package auth_test

import (
	"context"
	"testing"

	"github.com/YuuArr/meja-bantu/internal/auth"
	"github.com/YuuArr/meja-bantu/internal/testutil"
)

func TestDeleteExpiredSessionsKeepsLiveOnes(t *testing.T) {
	pool := testutil.NewDB(t)
	ctx := context.Background()
	var userID int64
	err := pool.QueryRow(ctx, `INSERT INTO users (email, name, role, password_hash)
		VALUES ('a@b.test', 'A', 'karyawan', 'x') RETURNING id`).Scan(&userID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, `INSERT INTO sessions (token_hash, user_id, csrf_token, expires_at) VALUES
		('\x01', $1, 'c', now() - interval '1 minute'),
		('\x02', $1, 'c', now() + interval '1 hour')`, userID)
	if err != nil {
		t.Fatal(err)
	}

	n, err := auth.DeleteExpiredSessions(ctx, pool)

	if err != nil || n != 1 {
		t.Fatalf("DeleteExpiredSessions = %d, %v; want 1, nil", n, err)
	}
	var left int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM sessions WHERE token_hash = '\x02'`).Scan(&left); err != nil {
		t.Fatal(err)
	}
	if left != 1 {
		t.Fatalf("live sessions left = %d, want 1", left)
	}
}
