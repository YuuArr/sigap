// Package agentapi serves the PC agent (enrollment and heartbeats) and the
// enrollment tokens admins hand out for it.
package agentapi

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/YuuArr/sigap/internal/audit"
	"github.com/YuuArr/sigap/internal/auth"
	"github.com/YuuArr/sigap/internal/config"
	"github.com/YuuArr/sigap/internal/devices"
	"github.com/YuuArr/sigap/internal/realtime"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	maxRequestBytes = 64 << 10
	// Per agent key for heartbeats, per client IP for enrollment.
	maxAgentRequests = 10
	agentWindow      = time.Minute
	// Per client IP over both agent routes, checked before any database
	// lookup, so one address cannot try key after key.
	maxAgentRequestsPerIP = 30

	defaultTokenDays = 7
	maxTokenDays     = 365
	maxNameLen       = 64
	maxLabelLen      = 100
	secretBytes      = 32
	maxListedTokens  = 100

	msgBadRequest    = "Permintaan tidak valid."
	msgBadToken      = "Token pendaftaran tidak valid, sudah dipakai, atau kedaluwarsa."
	msgBadAgentKey   = "Kunci agen tidak valid."
	msgTooMany       = "Terlalu banyak permintaan. Coba lagi sebentar."
	msgDemoNoEnroll  = "Akun demo tidak bisa mendaftarkan perangkat."
	msgInternal      = "Terjadi kesalahan pada server."
	msgNoToken       = "Token tidak ditemukan."
	msgTokenInactive = "Token sudah tidak aktif: sudah dipakai, dicabut, atau kedaluwarsa."
)

var (
	errBadToken      = errors.New("enrollment token not valid")
	errNoToken       = errors.New("enrollment token not found")
	errTokenInactive = errors.New("enrollment token no longer active")
)

// Publisher is satisfied by *realtime.Hub.
type Publisher interface {
	Publish(realtime.Event)
}

// Handler serves the agent routes.
type Handler struct {
	pool       *pgxpool.Pool
	cfg        config.Config
	pub        Publisher
	enrolls    *auth.Limiter
	heartbeats *auth.Limiter
	perIP      *auth.Limiter
}

// NewHandler returns a handler; with a nil pub no live updates are sent.
func NewHandler(pool *pgxpool.Pool, cfg config.Config, pub Publisher) *Handler {
	return &Handler{pool: pool, cfg: cfg, pub: pub,
		enrolls:    auth.NewLimiter(maxAgentRequests, agentWindow),
		heartbeats: auth.NewLimiter(maxAgentRequests, agentWindow),
		perIP:      auth.NewLimiter(maxAgentRequestsPerIP, agentWindow),
	}
}

// AgentRoutes registers the routes agents call. They carry their own
// credentials, so mount them outside the session and CSRF middleware.
func (h *Handler) AgentRoutes(r chi.Router) {
	r.With(h.limitIP).Post("/agent/enroll", h.enroll)
	r.With(h.limitIP).Post("/agent/heartbeat", h.heartbeat)
}

// limitIP refuses an address that has made too many agent requests.
func (h *Handler) limitIP(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !h.perIP.Allow(auth.ClientIP(r, h.cfg.TrustProxy)) {
			writeError(w, http.StatusTooManyRequests, msgTooMany)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// Routes registers the browser routes. The router must already use
// auth.Handler.LoadSession and auth.CSRF.
func (h *Handler) Routes(r chi.Router) {
	admin := r.With(auth.RequireRole("admin"))
	admin.Post("/api/enroll-tokens", h.createToken)
	admin.Get("/api/enroll-tokens", h.listTokens)
	admin.Post("/api/enroll-tokens/{id}/revoke", h.revokeToken)
}

func (h *Handler) enroll(w http.ResponseWriter, r *http.Request) {
	if !h.enrolls.Allow(auth.ClientIP(r, h.cfg.TrustProxy)) {
		writeError(w, http.StatusTooManyRequests, msgTooMany)
		return
	}
	var req struct {
		Token         string `json:"token"`
		HostnameAlias string `json:"hostnameAlias"`
		Division      string `json:"division"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	alias, division := strings.TrimSpace(req.HostnameAlias), strings.TrimSpace(req.Division)
	if alias == "" || !validText(alias, maxNameLen) || !validText(division, maxNameLen) {
		writeError(w, http.StatusBadRequest, msgBadRequest)
		return
	}
	id, key, err := h.addDevice(r.Context(), req.Token, alias, division)
	switch {
	case errors.Is(err, errBadToken):
		writeError(w, http.StatusUnauthorized, msgBadToken)
	case err != nil:
		internalError(w, err)
	default:
		writeJSON(w, http.StatusCreated, map[string]any{"deviceId": id, "agentKey": key})
	}
}

// addDevice checks the token and creates a real device with a fresh key.
func (h *Handler) addDevice(ctx context.Context, token, alias, division string) (int64, string, error) {
	key, err := newSecret()
	if err != nil {
		return 0, "", err
	}
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		return 0, "", fmt.Errorf("enroll: %w", err)
	}
	defer tx.Rollback(ctx) // No-op after Commit.

	var tokenID, deviceID int64
	// A token enrolls one PC. Claiming it in one UPDATE locks the row, so a
	// second enrollment or a revocation waits and then finds it spent.
	err = tx.QueryRow(ctx, `UPDATE enroll_tokens SET used_at = now()
		WHERE token_hash = $1 AND NOT revoked AND used_at IS NULL AND expires_at > now()
		RETURNING id`, hashSecret(token)).Scan(&tokenID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, "", errBadToken
	}
	if err != nil {
		return 0, "", fmt.Errorf("enroll: claim token: %w", err)
	}
	err = tx.QueryRow(ctx, `INSERT INTO devices (alias, hostname_alias, division, agent_key_hash, is_simulated)
		VALUES ($1, $1, $2, $3, false) RETURNING id`, alias, division, hashSecret(key)).Scan(&deviceID)
	if err != nil {
		return 0, "", fmt.Errorf("enroll: add device: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE enroll_tokens SET used_device_id = $2 WHERE id = $1`, tokenID, deviceID); err != nil {
		return 0, "", fmt.Errorf("enroll: record token use: %w", err)
	}
	err = audit.Log(ctx, tx, nil, "agent.enroll", "device:"+strconv.FormatInt(deviceID, 10),
		map[string]any{"tokenId": tokenID, "alias": alias, "division": division})
	if err != nil {
		return 0, "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, "", fmt.Errorf("enroll: %w", err)
	}
	return deviceID, key, nil
}

func (h *Handler) heartbeat(w http.ResponseWriter, r *http.Request) {
	key, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || key == "" {
		writeError(w, http.StatusUnauthorized, msgBadAgentKey)
		return
	}
	keyHash := hashSecret(key)
	if !h.heartbeats.Allow(string(keyHash)) {
		writeError(w, http.StatusTooManyRequests, msgTooMany)
		return
	}
	var d devices.Ref
	err := h.pool.QueryRow(r.Context(),
		`SELECT id, alias, is_simulated, owner_user_id FROM devices WHERE agent_key_hash = $1`, keyHash).
		Scan(&d.ID, &d.Alias, &d.IsSimulated, &d.OwnerID)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusUnauthorized, msgBadAgentKey)
		return
	}
	if err != nil {
		internalError(w, fmt.Errorf("find device: %w", err))
		return
	}
	// A pointer, so that a body of "null" is told apart from an object.
	var hb *devices.Heartbeat
	if !readJSON(w, r, &hb) {
		return
	}
	if hb == nil {
		writeError(w, http.StatusBadRequest, msgBadRequest)
		return
	}
	status, err := devices.RecordHeartbeat(r.Context(), h.pool, d.ID, *hb)
	switch {
	case errors.Is(err, devices.ErrInvalid):
		writeError(w, http.StatusBadRequest, msgBadRequest)
		return
	case err != nil:
		internalError(w, err)
		return
	}
	if h.pub != nil {
		h.pub.Publish(devices.UpdatedEvent(d, status, *hb, time.Now()))
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) createToken(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.UserFrom(r.Context())
	// A token enrolls real PCs, which demo accounts must never act on.
	if u.IsDemo {
		writeError(w, http.StatusForbidden, msgDemoNoEnroll)
		return
	}
	var req struct {
		Label string `json:"label"`
		Days  int    `json:"days"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	label := strings.TrimSpace(req.Label)
	if req.Days == 0 {
		req.Days = defaultTokenDays
	}
	if label == "" || !validText(label, maxLabelLen) || req.Days < 1 || req.Days > maxTokenDays {
		writeError(w, http.StatusBadRequest, msgBadRequest)
		return
	}
	token, err := newSecret()
	if err != nil {
		internalError(w, err)
		return
	}
	expiresAt := time.Now().AddDate(0, 0, req.Days)
	id, err := h.addToken(r.Context(), u.ID, token, label, req.Days, expiresAt)
	if err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "token": token, "label": label, "expiresAt": expiresAt})
}

func (h *Handler) addToken(ctx context.Context, actorID int64, token, label string, days int, expiresAt time.Time) (int64, error) {
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("create enroll token: %w", err)
	}
	defer tx.Rollback(ctx) // No-op after Commit.

	var id int64
	err = tx.QueryRow(ctx, `INSERT INTO enroll_tokens (token_hash, label, expires_at, created_by)
		VALUES ($1, $2, $3, $4) RETURNING id`, hashSecret(token), label, expiresAt, actorID).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("create enroll token: %w", err)
	}
	err = audit.Log(ctx, tx, &audit.Actor{ID: actorID}, "enroll_token.create", "enroll_token:"+strconv.FormatInt(id, 10),
		map[string]any{"label": label, "days": days})
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("create enroll token: %w", err)
	}
	return id, nil
}

// tokenRow is an enrollment token as admins see it: never the secret itself.
type tokenRow struct {
	ID          int64      `json:"id"`
	Label       string     `json:"label"`
	Status      string     `json:"status"`
	CreatedAt   time.Time  `json:"createdAt"`
	ExpiresAt   time.Time  `json:"expiresAt"`
	UsedAt      *time.Time `json:"usedAt"`
	DeviceID    *int64     `json:"deviceId"`
	DeviceAlias *string    `json:"deviceAlias"`
}

func (h *Handler) listTokens(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.UserFrom(r.Context())
	// Demo visitors share one admin account; real tokens are none of theirs.
	if u.IsDemo {
		writeError(w, http.StatusForbidden, msgDemoNoEnroll)
		return
	}
	rows, err := h.pool.Query(r.Context(), `SELECT t.id, t.label,
			CASE WHEN t.revoked THEN 'dicabut'
			     WHEN t.used_at IS NOT NULL THEN 'terpakai'
			     WHEN t.expires_at <= now() THEN 'kedaluwarsa'
			     ELSE 'aktif' END,
			t.created_at, t.expires_at, t.used_at, t.used_device_id, d.alias
		FROM enroll_tokens t LEFT JOIN devices d ON d.id = t.used_device_id
		ORDER BY t.created_at DESC, t.id DESC LIMIT $1`, maxListedTokens)
	if err != nil {
		internalError(w, fmt.Errorf("list enroll tokens: %w", err))
		return
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (tokenRow, error) {
		var t tokenRow
		err := row.Scan(&t.ID, &t.Label, &t.Status, &t.CreatedAt, &t.ExpiresAt, &t.UsedAt, &t.DeviceID, &t.DeviceAlias)
		return t, err
	})
	if err != nil {
		internalError(w, fmt.Errorf("list enroll tokens: %w", err))
		return
	}
	if list == nil {
		list = []tokenRow{} // "[]", not "null"
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *Handler) revokeToken(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.UserFrom(r.Context())
	if u.IsDemo {
		writeError(w, http.StatusForbidden, msgDemoNoEnroll)
		return
	}
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id < 1 {
		writeError(w, http.StatusNotFound, msgNoToken)
		return
	}
	err = h.revoke(r.Context(), &audit.Actor{ID: u.ID}, id)
	switch {
	case errors.Is(err, errNoToken):
		writeError(w, http.StatusNotFound, msgNoToken)
	case errors.Is(err, errTokenInactive):
		writeError(w, http.StatusConflict, msgTokenInactive)
	case err != nil:
		internalError(w, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// revoke stops an active token from enrolling. A used, expired or already
// revoked token is left as it is, so its history stays true.
func (h *Handler) revoke(ctx context.Context, actor *audit.Actor, id int64) error {
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("revoke enroll token: %w", err)
	}
	defer tx.Rollback(ctx) // No-op after Commit.

	tag, err := tx.Exec(ctx, `UPDATE enroll_tokens SET revoked = true
		WHERE id = $1 AND NOT revoked AND used_at IS NULL AND expires_at > now()`, id)
	if err != nil {
		return fmt.Errorf("revoke enroll token: %w", err)
	}
	if tag.RowsAffected() == 0 {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM enroll_tokens WHERE id = $1)`, id).Scan(&exists); err != nil {
			return fmt.Errorf("revoke enroll token: %w", err)
		}
		if !exists {
			return errNoToken
		}
		return errTokenInactive
	}
	if err := audit.Log(ctx, tx, actor, "enroll_token.revoke", "enroll_token:"+strconv.FormatInt(id, 10), nil); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("revoke enroll token: %w", err)
	}
	return nil
}

// newSecret returns an agent key or enrollment token.
func newSecret() (string, error) {
	b := make([]byte, secretBytes)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("random secret: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// hashSecret is what the database stores.
func hashSecret(secret string) []byte {
	sum := sha256.Sum256([]byte(secret))
	return sum[:]
}

// validText reports whether s is short enough and storable.
func validText(s string, maxLen int) bool {
	return utf8.RuneCountInString(s) <= maxLen && !strings.ContainsRune(s, 0)
}

// readJSON decodes a whole body of at most 64 KiB, answering 400 itself when it
// cannot. Unknown fields are accepted, so newer agents keep working.
func readJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRequestBytes))
	if err == nil {
		err = json.Unmarshal(raw, dst)
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, msgBadRequest)
		return false
	}
	return true
}

func internalError(w http.ResponseWriter, err error) {
	log.Printf("agentapi: %v", err)
	writeError(w, http.StatusInternalServerError, msgInternal)
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		log.Printf("agentapi: write response: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
