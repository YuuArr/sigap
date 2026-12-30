package auth

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Limiter allows max hits per key within a fixed window that starts at the
// key's first hit. It lives in memory and is safe for concurrent use.
type Limiter struct {
	max    int
	window time.Duration
	now    func() time.Time

	mu      sync.Mutex
	entries map[string]limiterEntry
	sweepAt time.Time
}

type limiterEntry struct {
	hits    int
	resetAt time.Time
}

func NewLimiter(max int, window time.Duration) *Limiter {
	return &Limiter{max: max, window: window, now: time.Now, entries: map[string]limiterEntry{}}
}

// Allow counts a hit for key and reports whether it is within the limit.
func (l *Limiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	l.sweep(now)

	e, ok := l.entries[key]
	if !ok || !now.Before(e.resetAt) {
		e = limiterEntry{resetAt: now.Add(l.window)}
	}
	if e.hits >= l.max {
		return false
	}
	e.hits++
	l.entries[key] = e
	return true
}

// Refund takes back one hit, for callers that only want failures to count:
// Allow before the attempt, Refund if it succeeds. Counting up front keeps
// parallel attempts from slipping past the limit.
func (l *Limiter) Refund(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if e, ok := l.entries[key]; ok && e.hits > 0 {
		e.hits--
		l.entries[key] = e
	}
}

// sweep drops expired keys, at most once per window, so memory stays bounded.
func (l *Limiter) sweep(now time.Time) {
	if now.Before(l.sweepAt) {
		return
	}
	for key, e := range l.entries {
		if !now.Before(e.resetAt) {
			delete(l.entries, key)
		}
	}
	l.sweepAt = now.Add(l.window)
}

// ClientIP returns the address to rate limit. X-Forwarded-For is read only
// behind a trusted proxy, and only its last entry: that one was added by the
// proxy, while earlier ones can be forged by the client.
func ClientIP(r *http.Request, trustProxy bool) string {
	if trustProxy {
		forwarded := strings.Join(r.Header.Values("X-Forwarded-For"), ",")
		last := strings.TrimSpace(forwarded[strings.LastIndex(forwarded, ",")+1:])
		if last != "" {
			return last
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
