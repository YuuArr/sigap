// Package httpapi assembles the HTTP routes of the server.
package httpapi

import (
	"context"
	"encoding/json"
	"io/fs"
	"log"
	"net/http"
	"time"

	"github.com/YuuArr/meja-bantu/internal/activity"
	"github.com/YuuArr/meja-bantu/internal/agentapi"
	"github.com/YuuArr/meja-bantu/internal/auth"
	"github.com/YuuArr/meja-bantu/internal/config"
	"github.com/YuuArr/meja-bantu/internal/devices"
	"github.com/YuuArr/meja-bantu/internal/realtime"
	"github.com/YuuArr/meja-bantu/internal/tickets"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Long enough for a sleeping Neon database to wake up.
const healthTimeout = 5 * time.Second

type Deps struct {
	Pool   *pgxpool.Pool
	Config config.Config
	// Hub serves GET /api/ws; the route is absent when nil.
	Hub *realtime.Hub
	// Activity notes the API requests that keep background jobs running; may be nil.
	Activity *activity.Tracker
	// Static holds the built dashboard (web/dist). Without index.html a short
	// "frontend belum dibangun" page is served instead.
	Static fs.FS
}

func NewRouter(d Deps) http.Handler {
	r := chi.NewRouter()
	r.Use(securityHeaders(d.Config.CookieSecure), logForwardedOnce(d.Config.TrustProxy))
	r.Get("/healthz", healthz(d.Pool))
	r.Get("/livez", livez)
	r.Get("/api/config", publicConfig(d.Config))
	r.NotFound(notFound(d.Static))
	r.MethodNotAllowed(methodNotAllowed(d.Static))

	// Browser API: routes registered here know the signed-in user and are CSRF
	// protected. Guard them with auth.RequireUser or auth.RequireRole.
	authHandler := auth.NewHandler(d.Pool, d.Config)
	// A nil *Hub must not become a non-nil Publisher.
	var publisher tickets.Publisher
	if d.Hub != nil {
		publisher = d.Hub
	}
	// Agents have their own credentials: no session, no CSRF.
	agents := agentapi.NewHandler(d.Pool, d.Config, publisher)
	r.Group(func(agentRoutes chi.Router) {
		agentRoutes.Use(requireJSON)
		agents.AgentRoutes(agentRoutes)
	})

	r.Group(func(api chi.Router) {
		api.Use(requireJSON, authHandler.LoadSession, touchSignedIn(d.Activity), auth.CSRF)
		authHandler.Routes(api)
		agents.Routes(api)
		tickets.NewHandler(d.Pool, publisher, d.Config.TrustProxy).Routes(api)
		devices.NewHandler(d.Pool).Routes(api)
		if d.Hub != nil {
			api.With(auth.RequireUser).Method(http.MethodGet, "/api/ws", d.Hub.Handler())
		}
	})
	return r
}

// touchSignedIn notes requests of signed-in users only. Anonymous requests,
// health checks and agents never stop calling, so they must not keep the
// background jobs, and the database, awake.
func touchSignedIn(t *activity.Tracker) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if _, ok := auth.UserFrom(r.Context()); ok && t != nil {
				t.Touch()
			}
			next.ServeHTTP(w, r)
		})
	}
}

// publicConfig tells the login page which options the server offers. It needs
// no session and reveals nothing secret.
func publicConfig(cfg config.Config) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]bool{"demo": cfg.DemoEnabled})
	}
}

// methodNotAllowed keeps the JSON error shape on API paths.
func methodNotAllowed(static fs.FS) http.HandlerFunc {
	spa := spaHandler(static)
	return func(w http.ResponseWriter, r *http.Request) {
		if isAPIPath(r.URL.Path) {
			writeJSONError(w, http.StatusMethodNotAllowed, "Metode tidak diizinkan.")
			return
		}
		spa(w, r)
	}
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		log.Printf("httpapi: write response: %v", err)
	}
}

func writeJSONError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

// livez says the process serves requests. Health checks and uptime pings use it
// so that they never wake a suspended database.
func livez(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

type health struct {
	OK bool   `json:"ok"`
	DB string `json:"db"`
}

func healthz(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), healthTimeout)
		defer cancel()

		status, body := http.StatusOK, health{OK: true, DB: "up"}
		if err := pool.Ping(ctx); err != nil {
			log.Printf("healthz: database ping: %v", err)
			status, body = http.StatusServiceUnavailable, health{OK: false, DB: "down"}
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		if err := json.NewEncoder(w).Encode(body); err != nil {
			log.Printf("healthz: write response: %v", err)
		}
	}
}
