package realtime

import (
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestOldConnectionClosedAfterMaxAge(t *testing.T) {
	hub := NewHub()
	hub.SetMaxAge(100 * time.Millisecond)
	srv := newTestServer(t, hub)
	conn := dial(t, srv, budi, nil)

	_, _, err := conn.Read(testContext(t))
	if got := websocket.CloseStatus(err); got != websocket.StatusGoingAway {
		t.Fatalf("close status = %v (err %v), want going away", got, err)
	}
	waitForClients(t, hub, 0)
}

func TestPerUserConnectionCapDropsOldest(t *testing.T) {
	hub := NewHub()
	srv := newTestServer(t, hub)
	first := dial(t, srv, budi, nil)
	for range maxConnsPerUser - 1 {
		dial(t, srv, budi, nil)
	}
	dial(t, srv, sari, nil)
	waitForClients(t, hub, maxConnsPerUser+1)

	dial(t, srv, budi, nil)
	if _, _, err := first.Read(testContext(t)); err == nil {
		t.Fatal("oldest connection still open")
	}
	waitForClients(t, hub, maxConnsPerUser+1)
}
