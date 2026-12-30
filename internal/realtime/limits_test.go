package realtime

import (
	"net/http"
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
	_, _, err := first.Read(testContext(t))
	if got := websocket.CloseStatus(err); got != StatusTooManyConns {
		t.Fatalf("oldest connection: close status = %v (err %v), want 4008", got, err)
	}
	waitForClients(t, hub, maxConnsPerUser+1)
}

// Everybody shares the demo accounts: one visitor's tabs must not push out
// another's, or their browsers would evict each other in a loop.
func TestDemoConnectionCapIsPerClientAddress(t *testing.T) {
	hub := NewHub()
	hub.SetTrustProxy(true)
	srv := newTestServer(t, hub)
	from := func(ip string) *websocket.DialOptions {
		return &websocket.DialOptions{HTTPHeader: http.Header{"X-Forwarded-For": {ip}}}
	}
	first := dial(t, srv, demoTeknisi, from("203.0.113.1"))
	for range maxConnsPerUser - 1 {
		dial(t, srv, demoTeknisi, from("203.0.113.1"))
	}
	other := dial(t, srv, demoTeknisi, from("198.51.100.2"))
	for range maxConnsPerUser - 1 {
		dial(t, srv, demoTeknisi, from("198.51.100.2"))
	}
	waitForClients(t, hub, 2*maxConnsPerUser)

	dial(t, srv, demoTeknisi, from("203.0.113.1"))
	_, _, err := first.Read(testContext(t))
	if got := websocket.CloseStatus(err); got != StatusTooManyConns {
		t.Fatalf("same address: close status = %v (err %v), want 4008", got, err)
	}
	waitForClients(t, hub, 2*maxConnsPerUser)

	// The other visitor's oldest tab is untouched: it still receives events.
	hub.Publish(Event{Type: "penanda"})
	if got := readMessage(t, other); got != `{"type":"penanda","data":null}` {
		t.Fatalf("other visitor got %s", got)
	}
}
