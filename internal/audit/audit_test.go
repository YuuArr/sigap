package audit_test

import (
	"context"
	"testing"

	"github.com/YuuArr/meja-bantu/internal/audit"
	"github.com/YuuArr/meja-bantu/internal/testutil"
)

func TestLogStoresEntry(t *testing.T) {
	pool := testutil.NewDB(t)
	ctx := context.Background()
	actor := int64(7)

	if err := audit.Log(ctx, pool, &actor, "ticket.status", "ticket:3", map[string]string{"to": "selesai"}); err != nil {
		t.Fatal(err)
	}

	var gotActor int64
	var action, target, to string
	err := pool.QueryRow(ctx, `SELECT actor_id, action, target, data->>'to' FROM audit_log`).Scan(&gotActor, &action, &target, &to)
	if err != nil {
		t.Fatal(err)
	}
	if gotActor != 7 || action != "ticket.status" || target != "ticket:3" || to != "selesai" {
		t.Fatalf("got actor=%d action=%q target=%q to=%q", gotActor, action, target, to)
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

	var noActor bool
	var data string
	if err := tx.QueryRow(ctx, `SELECT actor_id IS NULL, data::text FROM audit_log`).Scan(&noActor, &data); err != nil {
		t.Fatal(err)
	}
	if !noActor || data != "{}" {
		t.Fatalf("noActor=%v data=%s", noActor, data)
	}
}

func TestLogRejectsUnencodableData(t *testing.T) {
	pool := testutil.NewDB(t)

	if err := audit.Log(context.Background(), pool, nil, "x", "y", make(chan int)); err == nil {
		t.Fatal("want error")
	}
}
