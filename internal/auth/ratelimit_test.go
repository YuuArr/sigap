package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestLimiterBlocksPerKeyUntilWindowPasses(t *testing.T) {
	now := time.Unix(1000, 0)
	l := NewLimiter(2, time.Minute)
	l.now = func() time.Time { return now }

	if !l.Allow("a") || !l.Allow("a") {
		t.Fatal("first two hits must pass")
	}
	if l.Allow("a") {
		t.Fatal("third hit must be blocked")
	}
	if !l.Allow("b") {
		t.Fatal("other key must not be affected")
	}
	now = now.Add(time.Minute)
	if !l.Allow("a") {
		t.Fatal("window passed, hit must pass")
	}
	if len(l.entries) != 1 {
		t.Fatalf("expired keys not removed: %d entries", len(l.entries))
	}
}

func TestLimiterRefund(t *testing.T) {
	l := NewLimiter(1, time.Minute)
	l.Refund("unknown")

	for range 3 {
		if !l.Allow("a") {
			t.Fatal("refunded hit must not count")
		}
		l.Refund("a")
	}
}

func TestClientIP(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "10.0.0.1:5555"
	r.Header.Add("X-Forwarded-For", "1.1.1.1")
	r.Header.Add("X-Forwarded-For", "2.2.2.2, 3.3.3.3")

	if got := ClientIP(r, false); got != "10.0.0.1" {
		t.Fatalf("untrusted: %q", got)
	}
	if got := ClientIP(r, true); got != "3.3.3.3" {
		t.Fatalf("trusted: %q", got)
	}
	r.Header.Del("X-Forwarded-For")
	if got := ClientIP(r, true); got != "10.0.0.1" {
		t.Fatalf("trusted without header: %q", got)
	}
}

func TestClientIPWithTwoProxyHops(t *testing.T) {
	SetProxyHops(2)
	defer SetProxyHops(1)
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "10.0.0.1:5555"
	// The client forged 9.9.9.9; the first proxy added the real client
	// 4.4.4.4, the second proxy added its own address 5.5.5.5.
	r.Header.Set("X-Forwarded-For", "9.9.9.9, 4.4.4.4, 5.5.5.5")
	if got := ClientIP(r, true); got != "4.4.4.4" {
		t.Fatalf("two hops: %q", got)
	}
	r.Header.Set("X-Forwarded-For", "5.5.5.5")
	if got := ClientIP(r, true); got != "10.0.0.1" {
		t.Fatalf("fewer entries than hops falls back to RemoteAddr: %q", got)
	}
}
