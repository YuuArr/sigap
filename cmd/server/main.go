// Command server runs the Meja Bantu web server.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math/rand/v2"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata" // The distroless image has no zone database.

	"github.com/YuuArr/meja-bantu/internal/activity"
	"github.com/YuuArr/meja-bantu/internal/auth"
	"github.com/YuuArr/meja-bantu/internal/config"
	"github.com/YuuArr/meja-bantu/internal/db"
	"github.com/YuuArr/meja-bantu/internal/demo"
	"github.com/YuuArr/meja-bantu/internal/devices"
	"github.com/YuuArr/meja-bantu/internal/httpapi"
	"github.com/YuuArr/meja-bantu/internal/realtime"
	"github.com/YuuArr/meja-bantu/web"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	readHeaderTimeout = 10 * time.Second
	shutdownTimeout   = 10 * time.Second
	offlineSweepEvery = 30 * time.Second
	// Long enough for a suspended database to wake up and migrate.
	startupTimeout = 60 * time.Second
	// demoMaxAge is how old demo data may be at boot before it is reset.
	demoMaxAge = 24 * time.Hour
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	openCtx, cancelOpen := context.WithTimeout(ctx, startupTimeout)
	pool, err := db.Open(openCtx, cfg.DatabaseURL)
	cancelOpen()
	if err != nil {
		return fmt.Errorf("database: %w", err)
	}
	defer pool.Close()

	if cfg.AdminEmail != "" {
		created, err := auth.EnsureAdmin(ctx, pool, cfg.AdminEmail, cfg.AdminPassword)
		if err != nil {
			return err
		}
		if created {
			log.Print("admin account created")
		}
	}

	hub := realtime.NewHub(cfg.BaseURL)
	hub.SetTrustProxy(cfg.TrustProxy)
	// Background jobs rest while nobody uses the app, so the free database can
	// suspend its compute.
	tracker := activity.NewTracker(hub)
	go devices.RunOfflineSweeper(ctx, pool, hub, offlineSweepEvery, tracker.Active)
	go runDailyMaintenance(ctx, pool)
	if cfg.DemoEnabled {
		startDemo(ctx, pool, hub, tracker)
	}

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           httpapi.NewRouter(httpapi.Deps{Pool: pool, Config: cfg, Hub: hub, Activity: tracker, Static: web.Dist()}),
		ReadHeaderTimeout: readHeaderTimeout,
	}
	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.ListenAndServe() }()
	log.Printf("listening on %s", srv.Addr)

	select {
	case err := <-serveErr:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("shutdown: %w", err)
	}
	return nil
}

// startDemo creates the demo company if it is missing, resets it if a nightly
// reset was missed, then runs its simulator
// and nightly reset until ctx ends. A failed seed only costs the demo: the
// server keeps serving, and the nightly reset seeds again.
func startDemo(ctx context.Context, pool *pgxpool.Pool, hub *realtime.Hub, tracker *activity.Tracker) {
	if err := demo.SeedIfEmpty(ctx, pool); err != nil {
		log.Printf("demo: seed: %v", err)
	}
	// A server asleep at 03:00 missed the nightly reset; catch up on boot.
	if reset, err := demo.ResetIfStale(ctx, pool, demoMaxAge); err != nil {
		log.Printf("demo: catch-up reset: %v", err)
	} else if reset {
		log.Print("demo: missed nightly reset done")
	}
	seed := uint64(time.Now().UnixNano())
	sim := demo.NewSimulator(pool, hub, rand.New(rand.NewPCG(seed, seed)))
	sim.Active = tracker.Active
	go sim.Run(ctx)
	go demo.RunNightlyReset(ctx, pool)
}
