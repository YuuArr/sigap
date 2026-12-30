package devices

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/YuuArr/meja-bantu/internal/auth"
	"github.com/YuuArr/meja-bantu/internal/tickets"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	msgBadRequest = "Permintaan tidak valid."
	msgNotFound   = "Perangkat tidak ditemukan."
	msgNoDevice   = "Anda belum memiliki perangkat."
	msgInternal   = "Terjadi kesalahan pada server."
)

// Redacted is all a demo account may learn about a real device.
type Redacted struct {
	ID          int64  `json:"id"`
	Alias       string `json:"alias"`
	Status      string `json:"status"`
	IsSimulated bool   `json:"isSimulated"`
}

// Item is a device in a list, for a caller who may see all of it.
type Item struct {
	Redacted
	Division      string     `json:"division"`
	HostnameAlias string     `json:"hostnameAlias"`
	OwnerName     *string    `json:"ownerName"`
	OSVersion     string     `json:"osVersion"`
	IPLocal       string     `json:"ipLocal"`
	LastSeenAt    *time.Time `json:"lastSeenAt"`
	Metrics       *Summary   `json:"metrics"`
	OpenTickets   int        `json:"openTickets"`
}

// Detail is one device with its newest measurement, its last 24 hours and the
// linked tickets the caller may see (the most recently updated page of them).
type Detail struct {
	Item
	Latest  *Metrics         `json:"latest"`
	History []Summary        `json:"history"`
	Tickets []tickets.Ticket `json:"tickets"`
}

// Counts is the dashboard summary.
type Counts struct {
	Devices     map[string]int `json:"devices"`
	OpenTickets map[string]int `json:"openTickets"`
}

// Handler serves the device dashboard routes. Demo accounts see simulated
// devices in full and real ones redacted; real accounts see only real devices.
type Handler struct {
	pool    *pgxpool.Pool
	tickets *tickets.Store
}

func NewHandler(pool *pgxpool.Pool) *Handler {
	return &Handler{pool: pool, tickets: tickets.NewStore(pool)}
}

// Routes registers the dashboard routes. The router must already use
// auth.Handler.LoadSession and auth.CSRF.
func (h *Handler) Routes(r chi.Router) {
	staff := r.With(auth.RequireRole("teknisi", "admin"))
	staff.Get("/api/devices", h.list)
	staff.Get("/api/devices/{id}", h.get)
	staff.Get("/api/summary", h.summary)
	r.With(auth.RequireRole("karyawan")).Get("/api/my-device", h.mine)
}

// visibleTo is the filter for everything u may know exists.
func visibleTo(u auth.User) filter {
	return filter{Demo: u.IsDemo, RealOnly: !u.IsDemo}
}

func redact(d record, now time.Time) Redacted {
	return Redacted{ID: d.ID, Alias: d.Alias, Status: d.status(now), IsSimulated: d.IsSimulated}
}

// hidden reports whether u gets only the redacted form of d.
func hidden(u auth.User, d record) bool { return u.IsDemo && !d.IsSimulated }

func item(d record, now time.Time) Item {
	it := Item{Redacted: redact(d, now), Division: d.Division, HostnameAlias: d.Hostname, OwnerName: d.OwnerName,
		OSVersion: d.OSVersion, IPLocal: d.IPLocal, LastSeenAt: d.LastSeen, OpenTickets: d.OpenTickets}
	if m := d.Latest; m != nil {
		it.Metrics = &Summary{At: m.At, CPUPct: m.CPUPct, RAMPct: m.RAMPct, DiskPct: MaxDiskPct(m.Disks)}
	}
	return it
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.UserFrom(r.Context())
	q := r.URL.Query()
	status, division, query := q.Get("status"), q.Get("division"), strings.TrimSpace(q.Get("q"))
	statuses := []string{"", StatusOnline, StatusWarning, StatusOffline}
	if !slices.Contains(statuses, status) || !storable(division) || !storable(query) {
		writeError(w, http.StatusBadRequest, msgBadRequest)
		return
	}
	f := visibleTo(u)
	f.Division, f.Query = division, query
	found, err := loadDevices(r.Context(), h.pool, f)
	if err != nil {
		internalError(w, err)
		return
	}
	now := time.Now()
	// Each element is an Item or, when the device is hidden, a Redacted.
	list := []any{}
	for _, d := range found {
		switch {
		case status != "" && d.status(now) != status:
		case hidden(u, d):
			list = append(list, redact(d, now))
		default:
			list = append(list, item(d, now))
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"devices": list})
}

// storable reports whether PostgreSQL accepts s as text.
func storable(s string) bool {
	return utf8.ValidString(s) && !strings.ContainsRune(s, 0)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.UserFrom(r.Context())
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusNotFound, msgNotFound)
		return
	}
	f := visibleTo(u)
	f.ID = id
	h.detail(w, r, u, f, msgNotFound)
}

// mine shows the karyawan's most recently seen device.
func (h *Handler) mine(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.UserFrom(r.Context())
	// Unlike the staff views, a demo karyawan gets no real device at all.
	f := filter{Demo: u.IsDemo, OwnerID: u.ID, SimulatedOnly: u.IsDemo, RealOnly: !u.IsDemo}
	h.detail(w, r, u, f, msgNoDevice)
}

// detail answers with the most recently seen device matching f.
func (h *Handler) detail(w http.ResponseWriter, r *http.Request, u auth.User, f filter, notFound string) {
	found, err := loadDevices(r.Context(), h.pool, f)
	if err != nil {
		internalError(w, err)
		return
	}
	if len(found) == 0 {
		writeError(w, http.StatusNotFound, notFound)
		return
	}
	d := slices.MaxFunc(found, func(a, b record) int { return seenAt(a).Compare(seenAt(b)) })
	now := time.Now()
	if hidden(u, d) {
		writeJSON(w, http.StatusOK, redact(d, now))
		return
	}
	full, err := h.full(r.Context(), u, d, now)
	if err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, full)
}

func seenAt(d record) time.Time {
	if d.LastSeen == nil {
		return time.Time{}
	}
	return *d.LastSeen
}

func (h *Handler) full(ctx context.Context, u auth.User, d record, now time.Time) (Detail, error) {
	points, err := history(ctx, h.pool, d.ID, now)
	if err != nil {
		return Detail{}, err
	}
	// The ticket store applies the ticket visibility rules.
	linked, err := h.tickets.List(ctx, u, tickets.Filter{DeviceID: d.ID})
	if err != nil {
		return Detail{}, err
	}
	return Detail{Item: item(d, now), Latest: d.Latest, History: points, Tickets: linked.Tickets}, nil
}

func (h *Handler) summary(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.UserFrom(r.Context())
	counts := Counts{
		Devices:     map[string]int{StatusOnline: 0, StatusWarning: 0, StatusOffline: 0},
		OpenTickets: map[string]int{"rendah": 0, "sedang": 0, "tinggi": 0, "kritis": 0},
	}
	found, err := loadDevices(r.Context(), h.pool, visibleTo(u))
	if err != nil {
		internalError(w, err)
		return
	}
	now := time.Now()
	for _, d := range found {
		counts.Devices[d.status(now)]++
	}
	// The same tickets as the list filter tickets.StatusOpen, which the
	// dashboard links to.
	rows, err := h.pool.Query(r.Context(),
		`SELECT priority, count(*) FROM tickets WHERE status <> $1 AND is_demo = $2 GROUP BY priority`,
		tickets.StatusDone, u.IsDemo)
	if err != nil {
		internalError(w, err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var priority string
		var n int
		if err := rows.Scan(&priority, &n); err != nil {
			internalError(w, err)
			return
		}
		counts.OpenTickets[priority] = n
	}
	if err := rows.Err(); err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, counts)
}

func internalError(w http.ResponseWriter, err error) {
	log.Printf("devices: %v", err)
	writeError(w, http.StatusInternalServerError, msgInternal)
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		log.Printf("devices: write response: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
