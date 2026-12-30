// Package httpapi assembles the HTTP routes of the server.
package httpapi

import (
	"context"
	"encoding/json"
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
}

func NewRouter(d Deps) http.Handler {
	r := chi.NewRouter()
	if d.Activity != nil {
		r.Use(d.Activity.Middleware)
	}
	r.Get("/healthz", healthz(d.Pool))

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
	agents.AgentRoutes(r)

	r.Group(func(api chi.Router) {
		api.Use(authHandler.LoadSession, auth.CSRF)
		authHandler.Routes(api)
		agents.Routes(api)
		tickets.NewHandler(d.Pool, publisher).Routes(api)
		devices.NewHandler(d.Pool).Routes(api)
		if d.Hub != nil {
			api.With(auth.RequireUser).Method(http.MethodGet, "/api/ws", d.Hub.Handler())
		}
	})
	return r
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
