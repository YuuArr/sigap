package realtime

import (
	"testing"
	"time"
)

func TestClientCount(t *testing.T) {
	hub := NewHub()
	srv := newTestServer(t, hub)
	if n := hub.ClientCount(); n != 0 {
		t.Fatalf("count = %d, want 0", n)
	}
	conn := dial(t, srv, admin, nil)
	dial(t, srv, budi, nil)
	if n := hub.ClientCount(); n != 2 {
		t.Fatalf("count = %d, want 2", n)
	}
	conn.CloseNow()
	for deadline := time.Now().Add(testTimeout); hub.ClientCount() != 1; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("count = %d after a close, want 1", hub.ClientCount())
		}
	}
}
