// Package activity tells whether anybody is using the server. Background jobs
// rest while nobody is, so that the free database may suspend its compute.
package activity

import (
	"sync"
	"time"
)

// IdleAfter is how long after the last signed-in request the server still counts as
// in use.
const IdleAfter = 15 * time.Minute

// Clients is satisfied by *realtime.Hub.
type Clients interface {
	ClientCount() int
}

// Tracker remembers the last request of a signed-in user. It is safe for concurrent use.
type Tracker struct {
	clients Clients
	now     func() time.Time

	mu   sync.Mutex
	last time.Time
}

func NewTracker(clients Clients) *Tracker {
	return &Tracker{clients: clients, now: time.Now}
}

// Touch records a request.
func (t *Tracker) Touch() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.last = t.now()
}

// Active reports whether a browser is connected or a request arrived within
// IdleAfter of now.
func (t *Tracker) Active(now time.Time) bool {
	if t.clients.ClientCount() > 0 {
		return true
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return !t.last.IsZero() && now.Sub(t.last) <= IdleAfter
}
