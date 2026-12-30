package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/YuuArr/meja-bantu/internal/audit"
	"github.com/YuuArr/meja-bantu/internal/config"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	maxLoginFailures = 5
	loginWindow      = 15 * time.Minute
	// Demo login needs no password and every call writes rows, so all calls count.
	maxDemoLogins   = 20
	maxBodyBytes    = 4 << 10
	demoEmailDomain = "@demo.mejabantu"

	msgBadRequest    = "Permintaan tidak valid."
	msgTooManyLogins = "Terlalu banyak percobaan masuk. Coba lagi dalam 15 menit."
)

var roles = []string{"karyawan", "teknisi", "admin"}

// dummyHash is checked for unknown emails so they take as long as wrong passwords.
var dummyHash = sync.OnceValue(func() string {
	hash, err := HashPassword("bukan-kata-sandi")
	if err != nil {
		log.Printf("auth: dummy hash: %v", err)
	}
	return hash
})

// Handler serves the login routes.
type Handler struct {
	pool   *pgxpool.Pool
	cfg    config.Config
	logins *Limiter
	demos  *Limiter
}

func NewHandler(pool *pgxpool.Pool, cfg config.Config) *Handler {
	return &Handler{pool: pool, cfg: cfg,
		logins: NewLimiter(maxLoginFailures, loginWindow),
		demos:  NewLimiter(maxDemoLogins, loginWindow),
	}
}

// Routes registers the auth routes. The router must already use LoadSession and CSRF.
func (h *Handler) Routes(r chi.Router) {
	r.Post(loginPath, h.login)
	if h.cfg.DemoEnabled {
		r.Post(demoLoginPath, h.demoLogin)
	}
	r.With(RequireUser).Post("/api/logout", h.logout)
	r.With(RequireUser).Get("/api/me", h.me)
	r.With(RequireRole("teknisi", "admin")).Get("/api/staff", h.staff)
}

type sessionResponse struct {
	User      User   `json:"user"`
	CSRFToken string `json:"csrfToken"`
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	ip := ClientIP(r, h.cfg.TrustProxy)
	if !h.logins.Allow(ip) {
		writeError(w, http.StatusTooManyRequests, msgTooManyLogins)
		return
	}

	email := strings.ToLower(strings.TrimSpace(req.Email))
	var u User
	var hash string
	err := h.pool.QueryRow(r.Context(),
		`SELECT id, email, name, role, division, is_demo, password_hash FROM users WHERE email = $1`, email).
		Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.Division, &u.IsDemo, &hash)
	found := err == nil
	if errors.Is(err, pgx.ErrNoRows) {
		hash = dummyHash()
	} else if err != nil {
		h.logins.Refund(ip)
		serverError(w, fmt.Errorf("find user: %w", err))
		return
	}
	if !CheckPassword(hash, req.Password) || !found {
		writeError(w, http.StatusUnauthorized, "Email atau kata sandi salah.")
		return
	}
	h.logins.Refund(ip)
	h.startSession(w, r, u, nil)
}

func (h *Handler) demoLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Role string `json:"role"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if !slices.Contains(roles, req.Role) {
		writeError(w, http.StatusBadRequest, msgBadRequest)
		return
	}

	if !h.demos.Allow(ClientIP(r, h.cfg.TrustProxy)) {
		writeError(w, http.StatusTooManyRequests, msgTooManyLogins)
		return
	}

	var u User
	err := h.pool.QueryRow(r.Context(),
		`SELECT id, email, name, role, division, is_demo FROM users WHERE email = $1 AND role = $2 AND is_demo`,
		req.Role+demoEmailDomain, req.Role).
		Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.Division, &u.IsDemo)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "Akun demo belum tersedia.")
		return
	}
	if err != nil {
		serverError(w, fmt.Errorf("find demo user: %w", err))
		return
	}
	h.startSession(w, r, u, map[string]bool{"demo": true})
}

// startSession creates the session and its audit entry together, then answers.
func (h *Handler) startSession(w http.ResponseWriter, r *http.Request, u User, auditData any) {
	var token, csrfToken string
	err := pgx.BeginFunc(r.Context(), h.pool, func(tx pgx.Tx) error {
		var err error
		if token, csrfToken, err = insertSession(r.Context(), tx, u.ID); err != nil {
			return err
		}
		return logUser(r.Context(), tx, u, "auth.login", auditData)
	})
	if err != nil {
		serverError(w, fmt.Errorf("start session: %w", err))
		return
	}
	http.SetCookie(w, sessionCookie(token, int(sessionLifetime.Seconds()), h.cfg.CookieSecure))
	writeJSON(w, http.StatusOK, sessionResponse{User: u, CSRFToken: csrfToken})
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	s, _ := sessionFrom(r.Context())
	err := pgx.BeginFunc(r.Context(), h.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(r.Context(), `DELETE FROM sessions WHERE token_hash = $1`, s.tokenHash); err != nil {
			return err
		}
		return logUser(r.Context(), tx, s.user, "auth.logout", nil)
	})
	if err != nil {
		serverError(w, fmt.Errorf("logout: %w", err))
		return
	}
	http.SetCookie(w, sessionCookie("", -1, h.cfg.CookieSecure))
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	s, _ := sessionFrom(r.Context())
	writeJSON(w, http.StatusOK, sessionResponse{User: s.user, CSRFToken: s.csrfToken})
}

func logUser(ctx context.Context, q audit.Execer, u User, action string, data any) error {
	return audit.Log(ctx, q, &audit.Actor{ID: u.ID, IsDemo: u.IsDemo}, action, "user:"+strconv.FormatInt(u.ID, 10), data)
}

// readJSON decodes a small request body, answering 400 itself when it cannot.
func readJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes)).Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, msgBadRequest)
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		log.Printf("auth: write response: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func serverError(w http.ResponseWriter, err error) {
	log.Printf("auth: %v", err)
	writeError(w, http.StatusInternalServerError, msgInternal)
}
