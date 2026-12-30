package realtime

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/YuuArr/meja-bantu/internal/auth"
	"github.com/coder/websocket"
)

const testTimeout = 5 * time.Second

var (
	admin       = auth.User{ID: 1, Role: "admin"}
	teknisi     = auth.User{ID: 2, Role: "teknisi"}
	budi        = auth.User{ID: 3, Role: "karyawan"}
	sari        = auth.User{ID: 4, Role: "karyawan"}
	demoTeknisi = auth.User{ID: 5, Role: "teknisi", IsDemo: true}
)

// newTestServer serves a hub that takes the user from the query string instead
// of the session, which only the auth package can put into a context.
func newTestServer(t *testing.T, hub *Hub) *httptest.Server {
	t.Helper()
	hub.identify = func(r *http.Request) (auth.User, bool) {
		q := r.URL.Query()
		id, err := strconv.ParseInt(q.Get("id"), 10, 64)
		if err != nil {
			return auth.User{}, false
		}
		return auth.User{ID: id, Role: q.Get("role"), IsDemo: q.Get("demo") == "true"}, true
	}
	srv := httptest.NewServer(hub.Handler())
	t.Cleanup(srv.Close)
	return srv
}

func testContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), testTimeout)
	t.Cleanup(cancel)
	return ctx
}

func dial(t *testing.T, srv *httptest.Server, u auth.User, opts *websocket.DialOptions) *websocket.Conn {
	t.Helper()
	url := srv.URL + "?id=" + strconv.FormatInt(u.ID, 10) + "&role=" + u.Role + "&demo=" + strconv.FormatBool(u.IsDemo)
	conn, _, err := websocket.Dial(testContext(t), url, opts)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { conn.CloseNow() })
	return conn
}

func readMessage(t *testing.T, conn *websocket.Conn) string {
	t.Helper()
	typ, data, err := conn.Read(testContext(t))
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if typ != websocket.MessageText {
		t.Fatalf("message type = %v, want text", typ)
	}
	return string(data)
}

// received publishes ev and then a marker for everybody, and reports whether
// conn got ev before the marker. No timeouts are needed to prove absence.
func received(t *testing.T, hub *Hub, conns map[string]*websocket.Conn, ev Event) map[string]bool {
	t.Helper()
	hub.Publish(ev)
	hub.Publish(Event{Type: "penanda"})
	got := map[string]bool{}
	for name, conn := range conns {
		var msg struct{ Type string }
		for {
			if err := json.Unmarshal([]byte(readMessage(t, conn)), &msg); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if msg.Type == "penanda" {
				break
			}
			got[name] = true
		}
	}
	return got
}

func (h *Hub) clientCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.clients)
}

func waitForClients(t *testing.T, hub *Hub, want int) {
	t.Helper()
	deadline := time.Now().Add(testTimeout)
	for hub.clientCount() != want {
		if time.Now().After(deadline) {
			t.Fatalf("clients = %d, want %d", hub.clientCount(), want)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func dialEveryone(t *testing.T, srv *httptest.Server) map[string]*websocket.Conn {
	t.Helper()
	return map[string]*websocket.Conn{
		"admin":       dial(t, srv, admin, nil),
		"teknisi":     dial(t, srv, teknisi, nil),
		"budi":        dial(t, srv, budi, nil),
		"sari":        dial(t, srv, sari, nil),
		"demoTeknisi": dial(t, srv, demoTeknisi, nil),
	}
}

func assertReceivers(t *testing.T, got map[string]bool, want ...string) {
	t.Helper()
	wanted := map[string]bool{}
	for _, name := range want {
		wanted[name] = true
	}
	for _, name := range []string{"admin", "teknisi", "budi", "sari", "demoTeknisi"} {
		if got[name] != wanted[name] {
			t.Errorf("%s received = %v, want %v", name, got[name], wanted[name])
		}
	}
}

func TestPublishReachesSubscriber(t *testing.T) {
	hub := NewHub()
	conn := dial(t, newTestServer(t, hub), budi, nil)

	hub.Publish(Event{Type: "ticket.updated", Data: map[string]int{"id": 7}})

	if got, want := readMessage(t, conn), `{"type":"ticket.updated","data":{"id":7}}`; got != want {
		t.Fatalf("message = %s, want %s", got, want)
	}
}

func TestAudienceEmptyReachesEveryone(t *testing.T) {
	hub := NewHub()
	conns := dialEveryone(t, newTestServer(t, hub))

	got := received(t, hub, conns, Event{Type: "device.updated"})

	assertReceivers(t, got, "admin", "teknisi", "budi", "sari", "demoTeknisi")
}

func TestAudienceByUserID(t *testing.T) {
	hub := NewHub()
	conns := dialEveryone(t, newTestServer(t, hub))

	got := received(t, hub, conns, Event{Type: "ticket.updated", Audience: Audience{UserID: budi.ID}})

	assertReceivers(t, got, "budi")
}

func TestAudienceByRole(t *testing.T) {
	hub := NewHub()
	conns := dialEveryone(t, newTestServer(t, hub))

	got := received(t, hub, conns, Event{Type: "device.updated", Audience: Audience{Roles: []string{"teknisi", "admin"}}})

	assertReceivers(t, got, "admin", "teknisi", "demoTeknisi")
}

func TestAudienceRolesOrUserID(t *testing.T) {
	hub := NewHub()
	conns := dialEveryone(t, newTestServer(t, hub))

	got := received(t, hub, conns, Event{Type: "ticket.comment",
		Audience: Audience{Roles: []string{"teknisi", "admin"}, UserID: budi.ID}})

	assertReceivers(t, got, "admin", "teknisi", "budi", "demoTeknisi")
}

func TestExcludeDemoSkipsDemoSession(t *testing.T) {
	hub := NewHub()
	conns := dialEveryone(t, newTestServer(t, hub))

	all := received(t, hub, conns, Event{Type: "device.updated", Audience: Audience{ExcludeDemo: true}})
	staff := received(t, hub, conns, Event{Type: "device.updated",
		Audience: Audience{Roles: []string{"teknisi"}, UserID: demoTeknisi.ID, ExcludeDemo: true}})

	assertReceivers(t, all, "admin", "teknisi", "budi", "sari")
	assertReceivers(t, staff, "teknisi")
}

func TestDemoOnlyReachesOnlyDemoSessions(t *testing.T) {
	hub := NewHub()
	conns := dialEveryone(t, newTestServer(t, hub))

	all := received(t, hub, conns, Event{Type: "device.updated", Audience: Audience{DemoOnly: true}})
	// Roles and UserID still apply.
	owner := received(t, hub, conns, Event{Type: "ticket.updated", Audience: Audience{UserID: demoTeknisi.ID, DemoOnly: true}})
	other := received(t, hub, conns, Event{Type: "ticket.updated",
		Audience: Audience{Roles: []string{"admin"}, UserID: budi.ID, DemoOnly: true}})

	assertReceivers(t, all, "demoTeknisi")
	assertReceivers(t, owner, "demoTeknisi")
	assertReceivers(t, other)
}

func TestSlowClientDropped(t *testing.T) {
	hub := NewHub()
	srv := newTestServer(t, hub)
	fast := dial(t, srv, admin, nil)
	fast.SetReadLimit(-1)
	slow := dial(t, srv, budi, nil) // never reads until it has been dropped
	slow.SetReadLimit(-1)
	big := Event{Type: "device.updated", Data: strings.Repeat("x", 256<<10)}

	for i := 0; hub.clientCount() == 2; i++ {
		if i == 500 {
			t.Fatal("slow client was not dropped")
		}
		start := time.Now()
		hub.Publish(big)
		if d := time.Since(start); d > time.Second {
			t.Fatalf("Publish blocked for %v", d)
		}
		readMessage(t, fast)
	}

	hub.Publish(Event{Type: "penanda"})
	if got := readMessage(t, fast); got != `{"type":"penanda","data":null}` {
		t.Fatalf("fast client got %.80s", got)
	}
	ctx := testContext(t)
	for {
		if _, _, err := slow.Read(ctx); err != nil {
			break
		}
	}
	if ctx.Err() != nil {
		t.Fatal("slow client was not disconnected")
	}
}

func TestClosedClientIsRemoved(t *testing.T) {
	hub := NewHub()
	conn := dial(t, newTestServer(t, hub), budi, nil)
	waitForClients(t, hub, 1)

	go conn.Close(websocket.StatusNormalClosure, "")

	waitForClients(t, hub, 0)
}

func TestClientMessageDisconnects(t *testing.T) {
	hub := NewHub()
	conn := dial(t, newTestServer(t, hub), budi, nil)

	if err := conn.Write(testContext(t), websocket.MessageText, []byte("halo")); err != nil {
		t.Fatal(err)
	}

	_, _, err := conn.Read(testContext(t))
	if got := websocket.CloseStatus(err); got != websocket.StatusPolicyViolation {
		t.Fatalf("close status = %v (%v), want policy violation", got, err)
	}
	waitForClients(t, hub, 0)
}

func TestPingsClient(t *testing.T) {
	hub := NewHub()
	hub.pingInterval = 10 * time.Millisecond
	pinged := make(chan struct{}, 1)
	conn := dial(t, newTestServer(t, hub), budi, &websocket.DialOptions{
		OnPingReceived: func(context.Context, []byte) bool {
			select {
			case pinged <- struct{}{}:
			default:
			}
			return true
		},
	})
	conn.CloseRead(testContext(t))

	select {
	case <-pinged:
	case <-time.After(testTimeout):
		t.Fatal("no ping")
	}
}

func TestSilentClientDropped(t *testing.T) {
	hub := NewHub()
	hub.pingInterval, hub.timeout = 10*time.Millisecond, 50*time.Millisecond
	dial(t, newTestServer(t, hub), budi, nil) // never reads, so never answers pings

	waitForClients(t, hub, 0)
}

func TestAnonymousRefused(t *testing.T) {
	srv := httptest.NewServer(NewHub().Handler())
	t.Cleanup(srv.Close)

	_, res, err := websocket.Dial(testContext(t), srv.URL, nil)

	if err == nil || res == nil || res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("response = %v, err = %v, want 401", res, err)
	}
}

func TestOriginCheck(t *testing.T) {
	hub := NewHub("https://meja.example.com/app")
	srv := newTestServer(t, hub)
	tests := []struct {
		name, origin string
		allowed      bool
	}{
		{"same origin", srv.URL, true},
		{"base URL", "https://meja.example.com", true},
		{"base URL host on another scheme", "http://meja.example.com", false},
		{"other site", "https://jahat.example.com", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conn, _, err := websocket.Dial(testContext(t), srv.URL+"?id=1&role=admin",
				&websocket.DialOptions{HTTPHeader: http.Header{"Origin": {tt.origin}}})
			if conn != nil {
				conn.CloseNow()
			}
			if (err == nil) != tt.allowed {
				t.Fatalf("err = %v, want allowed = %v", err, tt.allowed)
			}
		})
	}
	waitForClients(t, hub, 0)
}
