// Package worker runs the scheduled jobs: the daily compliance snapshot, and
// nothing else yet. Each run is idempotent for its day, retried with backoff,
// and stops cleanly when the context is cancelled.
package worker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/AlyEl-Halawany/attest/backend/internal/app"
)

// Config controls the loop.
type Config struct {
	// Interval is how often the loop ticks.
	Interval time.Duration
	// MaxAttempts is how many times one run is tried before it is logged as
	// failed.
	MaxAttempts int
	// BaseBackoff is the delay before the first retry; it doubles per attempt.
	BaseBackoff time.Duration
}

func (c Config) withDefaults() Config {
	if c.Interval <= 0 {
		c.Interval = 10 * time.Second
	}
	if c.MaxAttempts <= 0 {
		c.MaxAttempts = 3
	}
	if c.BaseBackoff <= 0 {
		c.BaseBackoff = 250 * time.Millisecond
	}
	return c
}

// Worker is the background loop.
type Worker struct {
	snapshots *app.SnapshotService
	clock     app.Clock
	log       *slog.Logger
	cfg       Config
}

// New builds a worker.
func New(snapshots *app.SnapshotService, clock app.Clock, log *slog.Logger, cfg Config) *Worker {
	if log == nil {
		log = slog.Default()
	}
	return &Worker{snapshots: snapshots, clock: clock, log: log, cfg: cfg.withDefaults()}
}

// Run ticks until the context is cancelled.
func (w *Worker) Run(ctx context.Context) error {
	ticker := time.NewTicker(w.cfg.Interval)
	defer ticker.Stop()

	w.log.InfoContext(ctx, "worker started", "interval", w.cfg.Interval.String())
	for {
		select {
		case <-ctx.Done():
			w.log.InfoContext(context.WithoutCancel(ctx), "worker stopping")
			return nil
		case <-ticker.C:
			w.tick(ctx)
		}
	}
}

func (w *Worker) tick(ctx context.Context) {
	if err := w.RunOnce(ctx); err != nil {
		w.log.ErrorContext(ctx, "job run failed", "error", err.Error())
	}
}

// RunOnce runs every job once, with retries. It is what the loop calls on each
// tick, and what a test or an operator calls to run the jobs without waiting
// for the ticker.
func (w *Worker) RunOnce(ctx context.Context) error {
	if _, err := w.runJob(ctx, "daily_snapshot", w.DailySnapshot); err != nil {
		return err
	}
	return nil
}

// DailySnapshot materialises today's report. Building it again on the same day
// is a no-op at the store, so a restart does not create a second snapshot.
func (w *Worker) DailySnapshot(ctx context.Context) (int, error) {
	created, err := w.snapshots.BuildDay(ctx, w.clock.Now().UTC())
	if err != nil {
		return 0, err
	}
	if created {
		return 1, nil
	}
	return 0, nil
}

// runJob retries one job with exponential backoff, and gives up when the
// context is cancelled rather than sleeping through a shutdown.
func (w *Worker) runJob(ctx context.Context, name string, job func(context.Context) (int, error)) (int, error) {
	var lastErr error
	for attempt := 1; attempt <= w.cfg.MaxAttempts; attempt++ {
		n, err := job(ctx)
		if err == nil {
			if n > 0 {
				w.log.InfoContext(ctx, "job completed", "job", name, "rows", n, "attempt", attempt)
			}
			return n, nil
		}
		lastErr = err
		w.log.WarnContext(ctx, "job attempt failed", "job", name, "attempt", attempt, "error", err.Error())

		delay := w.cfg.BaseBackoff << (attempt - 1)
		select {
		case <-ctx.Done():
			return 0, errors.Join(ctx.Err(), lastErr)
		case <-time.After(delay):
		}
	}
	return 0, fmt.Errorf("%s failed after %d attempts: %w", name, w.cfg.MaxAttempts, lastErr)
}
