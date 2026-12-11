package mongo

import (
	"context"
	"fmt"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/AlyEl-Halawany/attest/backend/internal/app"
)

// SaveSnapshot stores one day's report. The document id is the date, so the
// unique _id index is what makes a second run for the same day a no-op rather
// than a duplicate.
func (s *Store) SaveSnapshot(ctx context.Context, snapshot *app.Snapshot) (bool, error) {
	_, err := s.col(CollSnapshots).InsertOne(ctx, snapshot)
	if err != nil {
		if duplicateKey(err) {
			return false, nil
		}
		return false, fmt.Errorf("insert snapshot: %w", err)
	}
	return true, nil
}

// ListSnapshots returns the newest snapshots first.
func (s *Store) ListSnapshots(ctx context.Context, limit int) ([]app.Snapshot, error) {
	opts := options.Find().SetSort(bson.D{{Key: "_id", Value: -1}}).SetLimit(int64(limit))
	cursor, err := s.col(CollSnapshots).Find(ctx, bson.M{}, opts)
	if err != nil {
		return nil, fmt.Errorf("list snapshots: %w", err)
	}
	var out []app.Snapshot
	if err := cursor.All(ctx, &out); err != nil {
		return nil, fmt.Errorf("decode snapshots: %w", err)
	}
	return out, nil
}

var _ app.SnapshotStore = (*Store)(nil)
