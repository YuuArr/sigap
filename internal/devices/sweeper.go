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

// RunOfflineSweeper ticks now and then every interval until ctx ends.
func RunOfflineSweeper(ctx context.Context, pool *pgxpool.Pool, hub *realtime.Hub, every time.Duration) {
	s := NewSweeper(pool, hub)
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		if err := s.Tick(ctx, time.Now()); err != nil && ctx.Err() == nil {
			log.Printf("devices: offline sweep: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
