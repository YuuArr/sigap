// Package realtime pushes live updates to signed-in browsers over WebSocket.
package realtime

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/YuuArr/meja-bantu/internal/auth"
	"github.com/coder/websocket"
)

const (
	queueSize    = 32
	pingInterval = 30 * time.Second
	// How long one write or ping may take before the client is given up on.
	ioTimeout = 10 * time.Second
	// A connection is closed after maxAge so that the browser reconnects and
	// the session is checked again; a revoked one then gets no new socket.
	maxAge = 30 * time.Minute
	// maxConnsPerUser bounds the tabs one account keeps open; the oldest
	// connection goes first. Demo accounts are shared by every visitor, so for
	// them the bound is per account and client address.
	maxConnsPerUser = 5
	// StatusTooManyConns closes a connection dropped for the bound above. The
	// browser waits before reconnecting, or else two visitors' tabs would evict
	// each other in a loop.
	StatusTooManyConns websocket.StatusCode = 4008
	reasonTooManyConns                      = "terlalu banyak tab terbuka"
)

// Audience selects who receives an event, matched against the user as signed in
// when the connection was opened.
//
// Roles and UserID add up: a user receives the event if their role is listed OR
// their ID equals UserID, so a ticket event can go to all teknisi and admin and
// also to the karyawan who owns the ticket. With neither set, everyone does.
// ExcludeDemo then removes demo sessions, whatever their role or ID; use it for
// events about real devices. DemoOnly is the opposite and removes every session
// that is not a demo one; use it for events about demo data.
type Audience struct {
	Roles       []string
	UserID      int64
	ExcludeDemo bool
	DemoOnly    bool
}

func (a Audience) includes(u auth.User) bool {
	if (a.ExcludeDemo && u.IsDemo) || (a.DemoOnly && !u.IsDemo) {
		return false
	}
	if len(a.Roles) == 0 && a.UserID == 0 {
		return true
	}
	return slices.Contains(a.Roles, u.Role) || (a.UserID != 0 && a.UserID == u.ID)
}

// Event is one update. Type is device.updated, ticket.updated or ticket.comment.
// Browsers receive {"type": Type, "data": Data}.
type Event struct {
	Type     string   `json:"type"`
	Data     any      `json:"data"`
	Audience Audience `json:"-"`
}

type client struct {
	user auth.User
	// key groups the connections the per-user bound counts together.
	key   string
	queue chan []byte
	// evict is closed when a newer connection of the same key pushes this one
	// out; the connection then ends with StatusTooManyConns.
	evict chan struct{}
	// seq orders the connections by age.
	seq uint64
	// drop ends the connection. It never blocks.
	drop context.CancelFunc
}

// Hub keeps the open connections and fans events out to them.
type Hub struct {
	origins      []string
	identify     func(*http.Request) (auth.User, bool)
	pingInterval time.Duration
	timeout      time.Duration
	maxAge       time.Duration
	trustProxy   bool

	mu      sync.Mutex
	clients map[*client]struct{}
	nextSeq uint64
}

// NewHub returns an empty hub. Browsers may connect from the server's own
// origin and from the origins of the given URLs (the configured base URL).
func NewHub(baseURLs ...string) *Hub {
	h := &Hub{
		identify: func(r *http.Request) (auth.User, bool) {
			return auth.UserFrom(r.Context())
		},
		pingInterval: pingInterval,
		timeout:      ioTimeout,
		maxAge:       maxAge,
		clients:      map[*client]struct{}{},
	}
	for _, raw := range baseURLs {
		u, err := url.Parse(raw)
		if err != nil || u.Scheme == "" || u.Host == "" {
			log.Printf("realtime: ignoring origin %q: not an absolute URL", raw)
			continue
		}
		h.origins = append(h.origins, u.Scheme+"://"+u.Host)
	}
	return h
}

// Publish queues ev for every connection in its audience. It never blocks: a
// client whose queue is full is disconnected.
func (h *Hub) Publish(ev Event) {
	msg, err := json.Marshal(ev)
	if err != nil {
		log.Printf("realtime: encode %s: %v", ev.Type, err)
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.clients {
		if !ev.Audience.includes(c.user) {
			continue
		}
		select {
		case c.queue <- msg:
		default:
			log.Printf("realtime: dropping slow client of user %d", c.user.ID)
			delete(h.clients, c)
			c.drop()
		}
	}
}

// SetMaxAge changes how long a connection may stay open (default 30 minutes).
// Call it before serving.
func (h *Hub) SetMaxAge(d time.Duration) {
	h.maxAge = d
}

// SetTrustProxy makes the client address of demo connections come from
// X-Forwarded-For (config.Config.TrustProxy). Call it before serving.
func (h *Hub) SetTrustProxy(trust bool) {
	h.trustProxy = trust
}

// ClientCount is the number of open connections.
func (h *Hub) ClientCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.clients)
}

// Handler serves the WebSocket endpoint. Mount it behind auth.RequireUser; it
// also refuses anonymous requests itself.
func (h *Hub) Handler() http.Handler {
	return http.HandlerFunc(h.serve)
}

func (h *Hub) serve(w http.ResponseWriter, r *http.Request) {
	user, ok := h.identify(r)
	if !ok {
		http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
		return
	}
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	// Registered before the handshake is answered, so a browser that sees the
	// connection open misses no later event.
	key := strconv.FormatInt(user.ID, 10)
	if user.IsDemo {
		key += "@" + auth.ClientIP(r, h.trustProxy)
	}
	c := &client{user: user, key: key, queue: make(chan []byte, queueSize), evict: make(chan struct{}), drop: cancel}
	h.add(c)
	defer h.remove(c)

	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: h.origins})
	if err != nil {
		log.Printf("realtime: accept: %v", err) // Accept has already answered.
		return
	}
	defer conn.CloseNow()

	go read(ctx, conn, cancel)
	go h.ping(ctx, conn, cancel)

	expire := time.NewTimer(h.maxAge)
	defer expire.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-c.evict:
			if err := conn.Close(StatusTooManyConns, reasonTooManyConns); err != nil {
				log.Printf("realtime: close evicted connection: %v", err)
			}
			return
		case <-expire.C:
			// The browser reconnects, which checks the session again.
			if err := conn.Close(websocket.StatusGoingAway, "reconnect"); err != nil {
				log.Printf("realtime: close expired connection: %v", err)
			}
			return
		case msg := <-c.queue:
			if err := h.write(ctx, conn, msg); err != nil {
				return
			}
		}
	}
}

// read answers close and ping frames, receives pongs, and disconnects a client
// that sends data. Conn.CloseRead is not used: its Close call waits 15 seconds
// for its own goroutine to end.
func read(ctx context.Context, conn *websocket.Conn, drop context.CancelFunc) {
	defer drop()
	if _, _, err := conn.Reader(ctx); err == nil {
		if err := conn.Close(websocket.StatusPolicyViolation, "unexpected data message"); err != nil {
			log.Printf("realtime: close: %v", err)
		}
	}
}

func (h *Hub) write(ctx context.Context, conn *websocket.Conn, msg []byte) error {
	ctx, cancel := context.WithTimeout(ctx, h.timeout)
	defer cancel()
	return conn.Write(ctx, websocket.MessageText, msg)
}

// ping runs beside the writer so that waiting for a pong never delays events.
func (h *Hub) ping(ctx context.Context, conn *websocket.Conn, drop context.CancelFunc) {
	ticker := time.NewTicker(h.pingInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		pingCtx, cancel := context.WithTimeout(ctx, h.timeout)
		err := conn.Ping(pingCtx)
		cancel()
		if err != nil {
			drop()
			return
		}
	}
}

// add registers c and, when its key already has maxConnsPerUser connections,
// evicts the oldest of them.
func (h *Hub) add(c *client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.nextSeq++
	c.seq = h.nextSeq
	var oldest *client
	same := 0
	for other := range h.clients {
		if other.key != c.key {
			continue
		}
		same++
		if oldest == nil || other.seq < oldest.seq {
			oldest = other
		}
	}
	if same >= maxConnsPerUser {
		delete(h.clients, oldest)
		close(oldest.evict)
	}
	h.clients[c] = struct{}{}
}

func (h *Hub) remove(c *client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.clients, c)
}
