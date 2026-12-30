package devices_test

import (
	"context"
	"testing"
	"time"

	"github.com/YuuArr/meja-bantu/internal/devices"
	"github.com/YuuArr/meja-bantu/internal/realtime"
	"github.com/YuuArr/meja-bantu/internal/testutil"
)

type recorder struct{ events []realtime.Event }

func (r *recorder) Publish(ev realtime.Event) { r.events = append(r.events, ev) }

func TestSweeperPublishesEachOfflineTransitionOnce(t *testing.T) {
	ctx := context.Background()
	e := &env{t: t, pool: testutil.NewDB(t)}
	start := time.Now()
	id := e.device("LAPTOP", "", false, 0, 50, nil)
	sim := e.device("SIM-1", "", true, 2*time.Minute, 50, nil)
	e.device("OLD", "", false, time.Hour, 50, nil) // Already offline: no news.
	pub := &recorder{}
	s := devices.NewSweeper(e.pool, pub)
	tick := func(after time.Duration) []realtime.Event {
		t.Helper()
		pub.events = nil
		if err := s.Tick(ctx, start.Add(after)); err != nil {
			t.Fatal(err)
		}
		return pub.events
	}
	only := func(events []realtime.Event, want int64) realtime.Event {
		t.Helper()
		if len(events) != 1 || events[0].Data.(devices.Update).ID != want {
			t.Fatalf("events = %+v, want one for device %d", events, want)
		}
		return events[0]
	}

	if got := tick(0); len(got) != 0 {
		t.Fatalf("first tick published %+v", got)
	}
	ev := only(tick(90*time.Second), sim)
	u := ev.Data.(devices.Update)
	if ev.Type != "device.updated" || u.Status != "offline" || !u.IsSimulated || u.Metrics.RAMPct != 50 ||
		u.Metrics.DiskPct != 40 || !ev.Audience.DemoOnly || ev.Audience.ExcludeDemo {
		t.Fatalf("event = %+v", ev)
	}
	if ev = only(tick(4*time.Minute), id); !ev.Audience.ExcludeDemo || ev.Audience.DemoOnly {
		t.Fatalf("audience = %+v", ev.Audience)
	}
	if got := tick(5 * time.Minute); len(got) != 0 {
		t.Fatalf("published again: %+v", got)
	}
	// Back online, then silent again.
	if _, err := e.pool.Exec(ctx, `UPDATE devices SET last_seen_at = $2 WHERE id = $1`, id, start.Add(6*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if got := tick(6 * time.Minute); len(got) != 0 {
		t.Fatalf("published on recovery: %+v", got)
	}
	only(tick(10*time.Minute), id)
}

func TestSweeperSkipsWhileIdleAndForgets(t *testing.T) {
	ctx := context.Background()
	e := &env{t: t, pool: testutil.NewDB(t)}
	start := time.Now()
	e.device("LAPTOP", "", false, 0, 50, nil)
	pub := &recorder{}
	s := devices.NewSweeper(e.pool, pub)
	step := func(after time.Duration, active bool) {
		t.Helper()
		if err := s.TickIfActive(ctx, start.Add(after), active); err != nil {
			t.Fatal(err)
		}
	}

	step(0, true)
	step(4*time.Minute, false) // Offline by now, but nobody is listening.
	step(5*time.Minute, true)  // Met again: only noted.
	if len(pub.events) != 0 {
		t.Fatalf("published %+v", pub.events)
	}
}

func TestRunOfflineSweeperStopsWithContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	pool := testutil.NewDB(t)
	go func() {
		devices.RunOfflineSweeper(ctx, pool, realtime.NewHub(), time.Millisecond, nil)
		close(done)
	}()
	time.Sleep(20 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("sweeper did not stop")
	}
}
