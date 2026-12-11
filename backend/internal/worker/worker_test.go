package worker_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/AlyEl-Halawany/attest/backend/internal/app"
	"github.com/AlyEl-Halawany/attest/backend/internal/domain"
	"github.com/AlyEl-Halawany/attest/backend/internal/infra/mongo/mongotest"
	"github.com/AlyEl-Halawany/attest/backend/internal/worker"
)

type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t }

// flakyReporter fails a fixed number of times, so the retry path is exercised
// rather than assumed.
type flakyReporter struct {
	failures int
	calls    int
}

func (r *flakyReporter) SiteCompliance(context.Context, time.Time) ([]app.SiteCompliance, error) {
	r.calls++
	if r.calls <= r.failures {
		return nil, errors.New("transient aggregation failure")
	}
	return []app.SiteCompliance{{SiteID: "site-1", SiteName: "North Wing", Inspections: 3}}, nil
}

func TestDailySnapshotIsWrittenOnce(t *testing.T) {
	db := mongotest.Setup(t)
	ctx := context.Background()
	now := time.Date(2026, 3, 2, 9, 0, 0, 0, time.UTC)
	clk := fixedClock{t: now}

	reporter := &flakyReporter{}
	snapshots := app.NewSnapshotService(reporter, db.Store(), clk)
	w := worker.New(snapshots, clk, nil, worker.Config{Interval: time.Hour})

	created, err := w.DailySnapshot(ctx)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	if created != 1 {
		t.Fatalf("first run created %d snapshots", created)
	}

	// A restart on the same day must not produce a second snapshot.
	created, err = w.DailySnapshot(ctx)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if created != 0 {
		t.Fatalf("second run created %d snapshots", created)
	}

	recent, err := snapshots.Recent(ctx, 10)
	if err != nil {
		t.Fatalf("recent: %v", err)
	}
	if len(recent) != 1 {
		t.Fatalf("store holds %d snapshots", len(recent))
	}
	if recent[0].ID != "2026-03-02" {
		t.Fatalf("snapshot id is %q", recent[0].ID)
	}
	if len(recent[0].Sites) != 1 || recent[0].Sites[0].Inspections != 3 {
		t.Fatalf("snapshot content: %+v", recent[0].Sites)
	}
}

func TestSnapshotCoversTheDayItRunsFor(t *testing.T) {
	db := mongotest.Setup(t)
	ctx := context.Background()

	// One inspection captured today, one from last week.
	store := db.Store()
	if err := store.PublishTemplate(ctx, &domain.Template{
		Key: "fire-extinguisher", Version: 1, Title: "Check",
		Fields: []domain.TemplateField{{Key: "notes", Type: domain.FieldText}},
	}); err != nil {
		t.Fatalf("template: %v", err)
	}
	now := time.Date(2026, 3, 2, 9, 0, 0, 0, time.UTC)
	for i, captured := range []time.Time{now, now.Add(-7 * 24 * time.Hour)} {
		insp, err := domain.NewInspection(
			[]string{"insp-today", "insp-last-week"}[i], "site-1", "", "tech-1",
			domain.TemplateRef{Key: "fire-extinguisher", Version: 1}, captured)
		if err != nil {
			t.Fatalf("inspection: %v", err)
		}
		seq, err := store.NextSeq(ctx)
		if err != nil {
			t.Fatalf("next sequence: %v", err)
		}
		if err := store.CreateInspection(ctx, insp, seq); err != nil {
			t.Fatalf("create inspection: %v", err)
		}
	}

	clk := fixedClock{t: now}
	snapshots := app.NewSnapshotService(store, store, clk)
	w := worker.New(snapshots, clk, nil, worker.Config{})

	if _, err := w.DailySnapshot(ctx); err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	recent, err := snapshots.Recent(ctx, 5)
	if err != nil {
		t.Fatalf("recent: %v", err)
	}
	if len(recent) != 1 || len(recent[0].Sites) != 1 {
		t.Fatalf("snapshot rows: %+v", recent)
	}
	// The snapshot covers the day it runs for, so the inspection captured a
	// week ago is not in it.
	if recent[0].Sites[0].Inspections != 1 {
		t.Fatalf("the report for today counted %d inspections, want 1", recent[0].Sites[0].Inspections)
	}
}

func TestAFailingJobIsRetriedThenReported(t *testing.T) {
	db := mongotest.Setup(t)
	ctx := context.Background()
	now := time.Date(2026, 3, 2, 9, 0, 0, 0, time.UTC)
	clk := fixedClock{t: now}

	reporter := &flakyReporter{failures: 1}
	snapshots := app.NewSnapshotService(reporter, db.Store(), clk)
	w := worker.New(snapshots, clk, nil, worker.Config{MaxAttempts: 3, BaseBackoff: time.Millisecond})

	if err := w.RunOnce(ctx); err != nil {
		t.Fatalf("run once: %v", err)
	}
	if reporter.calls != 2 {
		t.Fatalf("reporter was called %d times, want 2", reporter.calls)
	}
}
