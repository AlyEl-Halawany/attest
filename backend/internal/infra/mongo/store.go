package mongo

import (
	"context"
	"errors"
	"fmt"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/AlyEl-Halawany/attest/backend/internal/app"
	"github.com/AlyEl-Halawany/attest/backend/internal/domain"
)

// Store implements app.Store on top of MongoDB collections.
type Store struct {
	db *mongo.Database
}

var _ app.Store = (*Store)(nil)

func (s *Store) col(name string) *mongo.Collection { return s.db.Collection(name) }

func notFound(err error) error {
	if errors.Is(err, mongo.ErrNoDocuments) {
		return domain.ErrNotFound
	}
	return err
}

// GetTemplate returns one published version.
func (s *Store) GetTemplate(ctx context.Context, key string, version int) (*domain.Template, error) {
	var t domain.Template
	err := s.col(CollTemplates).FindOne(ctx, bson.M{"key": key, "version": version}).Decode(&t)
	if err != nil {
		return nil, notFound(err)
	}
	return &t, nil
}

// LatestTemplate returns the highest published version for a key.
func (s *Store) LatestTemplate(ctx context.Context, key string) (*domain.Template, error) {
	opts := options.FindOne().SetSort(bson.D{{Key: "version", Value: -1}})
	var t domain.Template
	if err := s.col(CollTemplates).FindOne(ctx, bson.M{"key": key}, opts).Decode(&t); err != nil {
		return nil, notFound(err)
	}
	return &t, nil
}

// PublishTemplate stores a new version. Versions are immutable, so publishing
// the same version twice is refused by the unique index rather than
// overwriting a form that inspections already point at.
func (s *Store) PublishTemplate(ctx context.Context, t *domain.Template) error {
	if err := t.Validate(); err != nil {
		return err
	}
	if _, err := s.col(CollTemplates).InsertOne(ctx, t); err != nil {
		if duplicateKey(err) {
			return domain.Invalid("version", fmt.Sprintf("template %s version %d already exists", t.Key, t.Version))
		}
		return fmt.Errorf("insert template: %w", err)
	}
	return nil
}

// GetSite returns one site.
func (s *Store) GetSite(ctx context.Context, id string) (*domain.Site, error) {
	var site domain.Site
	if err := s.col(CollSites).FindOne(ctx, bson.M{"_id": id}).Decode(&site); err != nil {
		return nil, notFound(err)
	}
	return &site, nil
}

// ListSites returns the active sites, by customer then name.
func (s *Store) ListSites(ctx context.Context) ([]domain.Site, error) {
	opts := options.Find().SetSort(bson.D{{Key: "customer", Value: 1}, {Key: "name", Value: 1}}).SetLimit(500)
	cursor, err := s.col(CollSites).Find(ctx, bson.M{}, opts)
	if err != nil {
		return nil, fmt.Errorf("list sites: %w", err)
	}
	var out []domain.Site
	if err := cursor.All(ctx, &out); err != nil {
		return nil, fmt.Errorf("decode sites: %w", err)
	}
	return out, nil
}

// CreateSite stores a site.
func (s *Store) CreateSite(ctx context.Context, site *domain.Site) error {
	if err := site.Validate(); err != nil {
		return err
	}
	if _, err := s.col(CollSites).InsertOne(ctx, site); err != nil {
		return fmt.Errorf("insert site: %w", err)
	}
	return nil
}

// GetInspection returns one inspection document.
func (s *Store) GetInspection(ctx context.Context, id string) (*domain.Inspection, error) {
	var insp domain.Inspection
	if err := s.col(CollInspections).FindOne(ctx, bson.M{"_id": id}).Decode(&insp); err != nil {
		return nil, notFound(err)
	}
	return &insp, nil
}

// CreateInspection inserts a document a device started while offline. The
// unique _id is what makes a concurrent duplicate push safe: the loser sees
// ErrConflict and reads the winner's document.
func (s *Store) CreateInspection(ctx context.Context, insp *domain.Inspection) error {
	seq, err := s.nextSeq(ctx)
	if err != nil {
		return err
	}
	insp.SyncSeq = seq
	if _, err := s.col(CollInspections).InsertOne(ctx, insp); err != nil {
		if duplicateKey(err) {
			return domain.ErrConflict
		}
		return fmt.Errorf("insert inspection: %w", err)
	}
	return nil
}

// SaveInspection writes the document if, and only if, the stored revision is
// still prevRev. The filter is the concurrency control: two writers that read
// the same revision cannot both match, so one of them gets ErrConflict and
// re-applies its operations against the fresh document.
func (s *Store) SaveInspection(ctx context.Context, insp *domain.Inspection, prevRev int64) (int64, error) {
	seq, err := s.nextSeq(ctx)
	if err != nil {
		return 0, err
	}
	insp.SyncSeq = seq

	replacement := *insp
	result, err := s.col(CollInspections).ReplaceOne(ctx,
		bson.M{"_id": insp.ID, "rev": prevRev}, replacement)
	if err != nil {
		return 0, fmt.Errorf("save inspection: %w", err)
	}
	if result.MatchedCount == 0 {
		return 0, domain.ErrConflict
	}
	return seq, nil
}

// nextSeq hands out the next database-wide sequence. It is a single document
// counter, incremented inside the caller's transaction, which is what makes
// the pull cursor monotonic.
func (s *Store) nextSeq(ctx context.Context) (int64, error) {
	opts := options.FindOneAndUpdate().
		SetUpsert(true).
		SetReturnDocument(options.After)
	var counter struct {
		Value int64 `bson:"value"`
	}
	err := s.col(CollCounters).FindOneAndUpdate(ctx,
		bson.M{"_id": "sync_seq"},
		bson.M{"$inc": bson.M{"value": int64(1)}},
		opts,
	).Decode(&counter)
	if err != nil {
		return 0, fmt.Errorf("next sequence: %w", err)
	}
	return counter.Value, nil
}

// ListInspections returns documents matching a filter, newest first.
func (s *Store) ListInspections(ctx context.Context, f app.InspectionFilter) ([]domain.Inspection, error) {
	filter := bson.M{}
	if f.SiteID != "" {
		filter["site_id"] = f.SiteID
	}
	if f.TechnicianID != "" {
		filter["technician_id"] = f.TechnicianID
	}
	if f.Status != "" {
		filter["status"] = string(f.Status)
	}
	limit := int64(f.Limit)
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	opts := options.Find().SetSort(bson.D{{Key: "updated_at", Value: -1}}).SetLimit(limit)
	cursor, err := s.col(CollInspections).Find(ctx, filter, opts)
	if err != nil {
		return nil, fmt.Errorf("list inspections: %w", err)
	}
	var out []domain.Inspection
	if err := cursor.All(ctx, &out); err != nil {
		return nil, fmt.Errorf("decode inspections: %w", err)
	}
	return out, nil
}

// AppendOperations records what the server did with each operation. The unique
// index on (inspection_id, op_id) is the idempotency guarantee; a duplicate
// here means a concurrent retry won the race, which is exactly what should
// happen and is not an error.
func (s *Store) AppendOperations(ctx context.Context, ops []domain.AppliedOp) error {
	if len(ops) == 0 {
		return nil
	}
	docs := make([]any, 0, len(ops))
	for _, op := range ops {
		docs = append(docs, op)
	}
	_, err := s.col(CollOperations).InsertMany(ctx, docs, options.InsertMany().SetOrdered(false))
	if err != nil && !duplicateKey(err) {
		return fmt.Errorf("append operations: %w", err)
	}
	return nil
}

// OperationResults returns the results already recorded for these operations.
func (s *Store) OperationResults(ctx context.Context, inspectionID string, opIDs []string) (map[string]domain.AppliedOp, error) {
	if len(opIDs) == 0 {
		return map[string]domain.AppliedOp{}, nil
	}
	cursor, err := s.col(CollOperations).Find(ctx, bson.M{
		"inspection_id": inspectionID,
		"op_id":         bson.M{"$in": opIDs},
	})
	if err != nil {
		return nil, fmt.Errorf("read operation results: %w", err)
	}
	var recorded []domain.AppliedOp
	if err := cursor.All(ctx, &recorded); err != nil {
		return nil, fmt.Errorf("decode operation results: %w", err)
	}
	out := make(map[string]domain.AppliedOp, len(recorded))
	for _, op := range recorded {
		out[op.ID] = op
	}
	return out, nil
}

// ChangesSince returns documents written after the given sequence.
func (s *Store) ChangesSince(ctx context.Context, seq int64, limit int) ([]domain.Inspection, int64, error) {
	if limit <= 0 {
		limit = 100
	}
	opts := options.Find().
		SetSort(bson.D{{Key: "sync_seq", Value: 1}}).
		SetLimit(int64(limit))
	cursor, err := s.col(CollInspections).Find(ctx, bson.M{"sync_seq": bson.M{"$gt": seq}}, opts)
	if err != nil {
		return nil, seq, fmt.Errorf("changes since: %w", err)
	}
	var changed []domain.Inspection
	if err := cursor.All(ctx, &changed); err != nil {
		return nil, seq, fmt.Errorf("decode changes: %w", err)
	}
	highest := seq
	for _, doc := range changed {
		if doc.SyncSeq > highest {
			highest = doc.SyncSeq
		}
	}
	return changed, highest, nil
}

// CreatePhoto records a photo's metadata. The bytes are stored by hash, so the
// same photo from two devices is one blob and one row.
func (s *Store) CreatePhoto(ctx context.Context, p *domain.Photo) error {
	if _, err := s.col(CollPhotos).InsertOne(ctx, p); err != nil {
		if duplicateKey(err) {
			return domain.ErrConflict
		}
		return fmt.Errorf("insert photo: %w", err)
	}
	return nil
}

// GetPhoto returns photo metadata by id.
func (s *Store) GetPhoto(ctx context.Context, id string) (*domain.Photo, error) {
	var p domain.Photo
	if err := s.col(CollPhotos).FindOne(ctx, bson.M{"_id": id}).Decode(&p); err != nil {
		return nil, notFound(err)
	}
	return &p, nil
}
