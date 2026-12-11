package app

import (
	"context"

	"github.com/AlyEl-Halawany/attest/backend/internal/domain"
)

// Store is the persistence the application needs. MongoDB implements it; the
// application layer never imports the driver.
type Store interface {
	GetTemplate(ctx context.Context, key string, version int) (*domain.Template, error)
	LatestTemplate(ctx context.Context, key string) (*domain.Template, error)
	PublishTemplate(ctx context.Context, t *domain.Template) error

	GetSite(ctx context.Context, id string) (*domain.Site, error)
	ListSites(ctx context.Context) ([]domain.Site, error)
	CreateSite(ctx context.Context, s *domain.Site) error

	GetInspection(ctx context.Context, id string) (*domain.Inspection, error)
	// CreateInspection inserts a document a device started offline, stamped
	// with the sequence the caller allocated.
	CreateInspection(ctx context.Context, i *domain.Inspection, seq int64) error
	// NextSeq allocates the next sync sequence. It is deliberately not called
	// inside a transaction: a counter document touched by every write
	// transaction would make every pair of concurrent writes conflict, which
	// is a database-wide lock with extra steps. Gaps are harmless, because the
	// cursor only has to move forward.
	NextSeq(ctx context.Context) (int64, error)
	// SaveInspection writes the document only if the stored revision still
	// equals prevRev, and assigns it a new sync sequence. It returns
	// domain.ErrConflict when another writer moved the document first.
	SaveInspection(ctx context.Context, i *domain.Inspection, prevRev int64, seq int64) error
	ListInspections(ctx context.Context, f InspectionFilter) ([]domain.Inspection, error)

	AppendOperations(ctx context.Context, ops []domain.AppliedOp) error
	OperationResults(ctx context.Context, inspectionID string, opIDs []string) (map[string]domain.AppliedOp, error)

	// ChangesSince returns documents whose sync sequence is greater than seq,
	// in sequence order, and the highest sequence it saw.
	ChangesSince(ctx context.Context, seq int64, limit int) ([]domain.Inspection, int64, error)

	CreatePhoto(ctx context.Context, p *domain.Photo) error
	GetPhoto(ctx context.Context, id string) (*domain.Photo, error)
}

// Transactor runs a function inside one database transaction. MongoDB
// transactions need a replica set, which is why the local development server
// runs as a single-node one.
type Transactor interface {
	InTx(ctx context.Context, fn func(ctx context.Context, s Store) error) error
}

// InspectionFilter narrows a listing.
type InspectionFilter struct {
	SiteID       string
	TechnicianID string
	Status       domain.InspectionStatus
	Limit        int
}
