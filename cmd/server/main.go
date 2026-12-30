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

	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("database: %w", err)
	}
	defer pool.Close()

	hub := realtime.NewHub(cfg.BaseURL)
	// Background jobs rest while nobody uses the app, so the free database can
	// suspend its compute.
	tracker := activity.NewTracker(hub)
	go devices.RunOfflineSweeper(ctx, pool, hub, offlineSweepEvery, tracker.Active)
	if cfg.DemoEnabled {
		if err := startDemo(ctx, pool, hub, tracker); err != nil {
			return fmt.Errorf("demo: %w", err)
		}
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

// startDemo creates the demo company if it is missing, then runs its simulator
// and nightly reset until ctx ends.
func startDemo(ctx context.Context, pool *pgxpool.Pool, hub *realtime.Hub, tracker *activity.Tracker) error {
	if err := demo.SeedIfEmpty(ctx, pool); err != nil {
		return err
	}
	seed := uint64(time.Now().UnixNano())
	sim := demo.NewSimulator(pool, hub, rand.New(rand.NewPCG(seed, seed)))
	sim.Active = tracker.Active
	go sim.Run(ctx)
	go demo.RunNightlyReset(ctx, pool)
	return nil
}
