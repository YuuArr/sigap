package devices

import (
	"context"
	"log"
	"time"

	"github.com/YuuArr/meja-bantu/internal/realtime"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Publisher is satisfied by *realtime.Hub.
type Publisher interface {
	Publish(realtime.Event)
}

// Sweeper announces devices that went offline. Going offline is the absence of
// heartbeats, so nothing else would tell the browsers. It is not safe for
// concurrent use.
type Sweeper struct {
	pool *pgxpool.Pool
	pub  Publisher
	// offline is each device's status at the previous tick.
	offline map[int64]bool
}

func NewSweeper(pool *pgxpool.Pool, pub Publisher) *Sweeper {
	return &Sweeper{pool: pool, pub: pub, offline: map[int64]bool{}}
}

// Tick publishes device.updated for every device that was not offline at the
// previous tick and is at now. A device met for the first time is only noted.
func (s *Sweeper) Tick(ctx context.Context, now time.Time) error {
	found, err := loadDevices(ctx, s.pool, filter{})
	if err != nil {
		return err
	}
	next := make(map[int64]bool, len(found))
	for _, d := range found {
		offline := d.status(now) == StatusOffline
		next[d.ID] = offline
		if was, known := s.offline[d.ID]; !known || was || !offline {
			continue
		}
		var hb Heartbeat
		at := seenAt(d)
		if m := d.Latest; m != nil {
			hb, at = Heartbeat{CPUPct: m.CPUPct, RAMPct: m.RAMPct, Disks: m.Disks}, m.At
		}
		ref := Ref{ID: d.ID, Alias: d.Alias, IsSimulated: d.IsSimulated, OwnerID: d.OwnerID}
		s.pub.Publish(UpdatedEvent(ref, StatusOffline, hb, at))
	}
	s.offline = next
	return nil
}

// TickIfActive is Tick while somebody is using the server. Otherwise it leaves
// the database alone and forgets what it saw: nobody was listening, and the
// simulated devices stop reporting too, which must not be announced later.
func (s *Sweeper) TickIfActive(ctx context.Context, now time.Time, active bool) error {
	if !active {
		clear(s.offline)
		return nil
	}
	return s.Tick(ctx, now)
}

// RunOfflineSweeper ticks now and then every interval until ctx ends. It skips
// the ticks at which active reports false; a nil active means always.
func RunOfflineSweeper(ctx context.Context, pool *pgxpool.Pool, hub *realtime.Hub, every time.Duration,
	active func(time.Time) bool) {
	s := NewSweeper(pool, hub)
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		now := time.Now()
		if err := s.TickIfActive(ctx, now, active == nil || active(now)); err != nil && ctx.Err() == nil {
			log.Printf("devices: offline sweep: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
