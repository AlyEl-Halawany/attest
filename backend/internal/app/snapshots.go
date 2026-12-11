package app

import (
	"context"
	"time"
)

// Snapshot is one day's compliance picture, materialised so a report can be
// read without re-running the aggregation over a year of inspections.
type Snapshot struct {
	ID          string           `bson:"_id" json:"id"`
	GeneratedAt time.Time        `bson:"generated_at" json:"generated_at"`
	Sites       []SiteCompliance `bson:"sites" json:"sites"`
}

// SnapshotStore keeps daily snapshots.
type SnapshotStore interface {
	// SaveSnapshot stores the snapshot unless one already exists for its id.
	// The bool reports whether this call created it.
	SaveSnapshot(ctx context.Context, s *Snapshot) (bool, error)
	ListSnapshots(ctx context.Context, limit int) ([]Snapshot, error)
}

// SnapshotService builds snapshots from the reporter.
type SnapshotService struct {
	reporter  Reporter
	snapshots SnapshotStore
	clock     Clock
}

// NewSnapshotService wires the service.
func NewSnapshotService(reporter Reporter, snapshots SnapshotStore, clock Clock) *SnapshotService {
	return &SnapshotService{reporter: reporter, snapshots: snapshots, clock: clock}
}

// BuildDay materialises one day's snapshot, covering the inspections captured
// that day. Running it twice for the same day is a no-op.
func (s *SnapshotService) BuildDay(ctx context.Context, day time.Time) (bool, error) {
	start := day.UTC().Truncate(24 * time.Hour)
	rows, err := s.reporter.SiteCompliance(ctx, start)
	if err != nil {
		return false, err
	}
	snapshot := &Snapshot{
		ID:          start.Format("2006-01-02"),
		GeneratedAt: s.clock.Now().UTC(),
		Sites:       rows,
	}
	return s.snapshots.SaveSnapshot(ctx, snapshot)
}

// Recent returns the newest snapshots.
func (s *SnapshotService) Recent(ctx context.Context, limit int) ([]Snapshot, error) {
	if limit <= 0 || limit > 90 {
		limit = 30
	}
	return s.snapshots.ListSnapshots(ctx, limit)
}
