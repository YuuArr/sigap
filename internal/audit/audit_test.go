package audit_test

import (
	"context"
	"testing"
	"time"

	"github.com/YuuArr/meja-bantu/internal/audit"
	"github.com/YuuArr/meja-bantu/internal/testutil"
)

func TestLogStoresEntry(t *testing.T) {
	pool := testutil.NewDB(t)
	ctx := context.Background()

	if err := audit.Log(ctx, pool, &audit.Actor{ID: 7}, "ticket.status", "ticket:3", map[string]string{"to": "selesai"}); err != nil {
		t.Fatal(err)
	}

	var gotActor int64
	var action, target, to string
	var demo bool
	err := pool.QueryRow(ctx, `SELECT actor_id, action, target, data->>'to', is_demo FROM audit_log`).
		Scan(&gotActor, &action, &target, &to, &demo)
	if err != nil {
		t.Fatal(err)
	}
	if gotActor != 7 || action != "ticket.status" || target != "ticket:3" || to != "selesai" || demo {
		t.Fatalf("got actor=%d action=%q target=%q to=%q demo=%v", gotActor, action, target, to, demo)
	}
}

func TestLogMarksDemoActor(t *testing.T) {
	pool := testutil.NewDB(t)
	ctx := context.Background()

	if err := audit.Log(ctx, pool, &audit.Actor{ID: 9, IsDemo: true}, "auth.login", "user:9", nil); err != nil {
		t.Fatal(err)
	}
	var demo bool
	if err := pool.QueryRow(ctx, `SELECT is_demo FROM audit_log`).Scan(&demo); err != nil {
		t.Fatal(err)
	}
	if !demo {
		t.Fatal("entry of a demo actor not marked is_demo")
	}
}

func TestLogWithoutActorOrDataInTransaction(t *testing.T) {
	pool := testutil.NewDB(t)
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)

	if err := audit.Log(ctx, tx, nil, "demo.reset", "demo", nil); err != nil {
		t.Fatal(err)
	}

	var noActor, demo bool
	var data string
	if err := tx.QueryRow(ctx, `SELECT actor_id IS NULL, data::text, is_demo FROM audit_log`).Scan(&noActor, &data, &demo); err != nil {
		t.Fatal(err)
	}
	if !noActor || data != "{}" || demo {
		t.Fatalf("noActor=%v data=%s demo=%v", noActor, data, demo)
	}
}

func TestLogRejectsUnencodableData(t *testing.T) {
	pool := testutil.NewDB(t)

	if err := audit.Log(context.Background(), pool, nil, "x", "y", make(chan int)); err == nil {
		t.Fatal("want error")
	}
}

func TestPruneDemoDeletesOnlyOldDemoRows(t *testing.T) {
	pool := testutil.NewDB(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `INSERT INTO audit_log (actor_id, action, target, is_demo, at) VALUES
		(1, 'lama-demo', 'x', true, now() - interval '8 days'),
		(1, 'baru-demo', 'x', true, now() - interval '6 days'),
		(2, 'lama-nyata', 'x', false, now() - interval '400 days'),
		(2, 'baru-nyata', 'x', false, now())`); err != nil {
		t.Fatal(err)
	}

	n, err := audit.PruneDemo(ctx, pool, 7*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("deleted = %d, want 1", n)
	}
	var left string
	if err := pool.QueryRow(ctx, `SELECT string_agg(action, ',' ORDER BY action) FROM audit_log`).Scan(&left); err != nil {
		t.Fatal(err)
	}
	if left != "baru-demo,baru-nyata,lama-nyata" {
		t.Fatalf("left = %s", left)
	}
}
