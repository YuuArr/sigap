package tickets

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/YuuArr/meja-bantu/internal/auth"
	"github.com/YuuArr/meja-bantu/internal/realtime"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	// Room for a full-length body even when every character is JSON-escaped.
	maxRequestBytes = 64 << 10
	maxPage         = 1_000_000
	// New tickets, comments and changes share this budget per user; demo
	// accounts, which everybody shares, have it per user and client address.
	maxWrites   = 30
	writeWindow = 15 * time.Minute

	msgBadRequest = "Permintaan tidak valid."
	msgNotFound   = "Tiket tidak ditemukan."
	msgForbidden  = "Anda tidak memiliki akses."
	msgInternal   = "Terjadi kesalahan pada server."
	msgTooMany    = "Terlalu banyak perubahan tiket. Coba lagi dalam 15 menit."
)

// Publisher is satisfied by *realtime.Hub.
type Publisher interface {
	Publish(realtime.Event)
}

// Handler serves the ticket routes.
type Handler struct {
	store *Store
	pub   Publisher
	// writes stops one account, or one visitor of a shared demo account, from
	// filling the free database.
	writes     *auth.Limiter
	trustProxy bool
}

// NewHandler returns a handler; with a nil pub no live updates are sent.
// trustProxy is config.Config.TrustProxy, for the client address.
func NewHandler(pool *pgxpool.Pool, pub Publisher, trustProxy bool) *Handler {
	return &Handler{store: NewStore(pool), pub: pub, writes: auth.NewLimiter(maxWrites, writeWindow), trustProxy: trustProxy}
}

// Routes registers the ticket routes. The router must already use
// auth.Handler.LoadSession and auth.CSRF.
func (h *Handler) Routes(r chi.Router) {
	user := r.With(auth.RequireUser)
	user.Get("/api/tickets", h.list)
	user.With(h.limitWrites).Post("/api/tickets", h.create)
	user.Get("/api/tickets/{id}", h.get)
	user.With(h.limitWrites).Post("/api/tickets/{id}/comments", h.comment)
	r.With(auth.RequireRole(staffRoles...), h.limitWrites).Patch("/api/tickets/{id}", h.update)
}

// limitWrites must run after auth.RequireUser.
func (h *Handler) limitWrites(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, _ := auth.UserFrom(r.Context())
		key := strconv.FormatInt(u.ID, 10)
		if u.IsDemo {
			key += "@" + auth.ClientIP(r, h.trustProxy)
		}
		if !h.writes.Allow(key) {
			writeError(w, http.StatusTooManyRequests, msgTooMany)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.UserFrom(r.Context())
	q := r.URL.Query()
	f := Filter{Status: q.Get("status"), Priority: q.Get("priority"), Query: q.Get("q")}
	if raw := q.Get("assignee"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			writeError(w, http.StatusBadRequest, msgBadRequest)
			return
		}
		f.Assignee = id
	}
	if raw := q.Get("page"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > maxPage {
			writeError(w, http.StatusBadRequest, msgBadRequest)
			return
		}
		f.Page = n
	}
	page, err := h.store.List(r.Context(), u, f)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.UserFrom(r.Context())
	var in NewTicket
	if !readJSON(w, r, &in) {
		return
	}
	t, err := h.store.Create(r.Context(), u, in)
	if err != nil {
		fail(w, err)
		return
	}
	h.publish("ticket.updated", t, t)
	writeJSON(w, http.StatusCreated, t)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.UserFrom(r.Context())
	id, ok := ticketID(w, r)
	if !ok {
		return
	}
	d, err := h.store.Get(r.Context(), u, id)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.UserFrom(r.Context())
	id, ok := ticketID(w, r)
	if !ok {
		return
	}
	var req struct {
		Status   *string `json:"status"`
		Priority *string `json:"priority"`
		// Raw, to tell an absent assignee from an explicit null.
		AssigneeID json.RawMessage `json:"assigneeId"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	p := Patch{Status: req.Status, Priority: req.Priority, SetAssignee: req.AssigneeID != nil}
	if p.SetAssignee {
		if err := json.Unmarshal(req.AssigneeID, &p.AssigneeID); err != nil {
			writeError(w, http.StatusBadRequest, msgBadRequest)
			return
		}
	}
	t, changed, err := h.store.Update(r.Context(), u, id, p)
	if err != nil {
		fail(w, err)
		return
	}
	if changed {
		h.publish("ticket.updated", t, t)
	}
	writeJSON(w, http.StatusOK, t)
}

func (h *Handler) comment(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.UserFrom(r.Context())
	id, ok := ticketID(w, r)
	if !ok {
		return
	}
	var req struct {
		Body string `json:"body"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	c, t, err := h.store.AddComment(r.Context(), u, id, req.Body)
	if err != nil {
		fail(w, err)
		return
	}
	h.publish("ticket.comment", t, c)
	h.publish("ticket.updated", t, t)
	writeJSON(w, http.StatusCreated, c)
}

// publish sends Change(kind, t, data). Call it only after the change is committed.
func (h *Handler) publish(kind string, t Ticket, data any) {
	if h.pub == nil {
		return
	}
	h.pub.Publish(Change(kind, t, data))
}

// Change is the realtime event that tells the staff and the requester about t. Real tickets never reach
// demo sessions, and demo tickets reach nobody else.
func Change(kind string, t Ticket, data any) realtime.Event {
	return realtime.Event{Type: kind, Data: data, Audience: realtime.Audience{
		Roles:       staffRoles,
		UserID:      t.RequesterID,
		ExcludeDemo: !t.IsDemo,
		DemoOnly:    t.IsDemo,
	}}
}

// ticketID reads {id}; anything that cannot be a ticket is simply not found.
func ticketID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusNotFound, msgNotFound)
		return 0, false
	}
	return id, true
}

// readJSON decodes a small request body, answering 400 itself when it cannot.
func readJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBytes)).Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, msgBadRequest)
		return false
	}
	return true
}

func fail(w http.ResponseWriter, err error) {
	var invalid ValidationError
	switch {
	case errors.As(err, &invalid):
		writeError(w, http.StatusBadRequest, invalid.Error())
	case errors.Is(err, ErrNotFound):
		writeError(w, http.StatusNotFound, msgNotFound)
	case errors.Is(err, ErrForbidden):
		writeError(w, http.StatusForbidden, msgForbidden)
	default:
		log.Printf("tickets: %v", err)
		writeError(w, http.StatusInternalServerError, msgInternal)
	}
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		log.Printf("tickets: write response: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
