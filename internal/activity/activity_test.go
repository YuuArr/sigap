package activity

import (
	"testing"
	"time"
)

type clients int

func (c *clients) ClientCount() int { return int(*c) }

func TestActive(t *testing.T) {
	var n clients
	tr := NewTracker(&n)
	start := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	tr.now = func() time.Time { return start }

	if tr.Active(start) {
		t.Fatal("active before any request")
	}
	n = 1
	if !tr.Active(start) {
		t.Fatal("inactive with a connected client")
	}
	n = 0
	tr.Touch()
	if !tr.Active(start.Add(IdleAfter)) {
		t.Fatal("inactive 15 minutes after a request")
	}
	if tr.Active(start.Add(IdleAfter + time.Second)) {
		t.Fatal("active after the idle window")
	}
}
