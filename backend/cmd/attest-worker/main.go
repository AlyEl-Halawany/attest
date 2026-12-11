// Command attest-worker runs the scheduled jobs.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/AlyEl-Halawany/attest/backend/internal/app"
	"github.com/AlyEl-Halawany/attest/backend/internal/clock"
	"github.com/AlyEl-Halawany/attest/backend/internal/config"
	"github.com/AlyEl-Halawany/attest/backend/internal/infra/mongo"
	"github.com/AlyEl-Halawany/attest/backend/internal/worker"
)

func main() {
	if err := run(); err != nil {
		println("attest-worker: " + err.Error())
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	logger := cfg.Logger()
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	startupCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	db, err := mongo.Open(startupCtx, cfg.MongoURI, cfg.MongoDatabase)
	if err != nil {
		return err
	}
	defer db.Close(context.WithoutCancel(ctx))

	if err := db.EnsureIndexes(startupCtx); err != nil {
		return err
	}

	clk := clock.System{}
	store := db.Store()
	snapshots := app.NewSnapshotService(store, store, clk)
	w := worker.New(snapshots, clk, logger, worker.Config{
		Interval: cfg.WorkerInterval,
	})

	logger.Info("worker starting", "interval", cfg.WorkerInterval.String())
	return w.Run(ctx)
}
