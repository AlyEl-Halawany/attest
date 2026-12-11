package app

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"github.com/AlyEl-Halawany/attest/backend/internal/domain"
)

// SyncService is the offline protocol. A device collects operations while it
// has no signal, then pushes them in one batch and pulls everything that
// changed since the cursor it last saw.
type SyncService struct {
	tx    Transactor
	store Store
	clock Clock
}

// NewSyncService wires the service.
func NewSyncService(tx Transactor, store Store, clock Clock) *SyncService {
	return &SyncService{tx: tx, store: store, clock: clock}
}

// PushRequest is one device's batch of offline work.
type PushRequest struct {
	ClientID string
	Ops      []domain.Operation
}

// PushResult answers each operation individually. A device clears an operation
// from its outbox only when it has a result for it.
type PushResult struct {
	Results   []domain.AppliedOp `json:"results"`
	ServerSeq int64              `json:"server_seq"`
}

// Push applies a batch of operations. Operations for different inspections are
// independent, so one refused operation does not cost the device the rest of
// its batch.
//
// Each inspection is folded inside one transaction, and the write is guarded
// by the revision that was read, so two devices pushing at once cannot both
// win the same revision. When that guard trips, the batch is re-applied
// against the fresh document: the operations are idempotent by id, so a retry
// is safe.
func (s *SyncService) Push(ctx context.Context, req PushRequest) (PushResult, error) {
	if req.ClientID == "" {
		return PushResult{}, domain.Invalid("client_id", "client_id is required")
	}
	if len(req.Ops) > 200 {
		return PushResult{}, domain.Invalid("ops", "a batch carries at most 200 operations")
	}

	byInspection := make(map[string][]domain.Operation)
	var order []string
	for _, op := range req.Ops {
		if op.ClientID == "" {
			op.ClientID = req.ClientID
		}
		if _, seen := byInspection[op.InspectionID]; !seen {
			order = append(order, op.InspectionID)
		}
		byInspection[op.InspectionID] = append(byInspection[op.InspectionID], op)
	}

	var (
		results   []domain.AppliedOp
		serverSeq int64
	)
	for _, inspectionID := range order {
		ops := byInspection[inspectionID]
		sort.SliceStable(ops, func(a, b int) bool { return ops[a].ClientSeq < ops[b].ClientSeq })

		applied, seq, err := s.pushOne(ctx, req.ClientID, inspectionID, ops)
		if err != nil {
			// A refused batch is reported per operation so the device can drop
			// exactly the operations that will never succeed.
			for _, op := range ops {
				results = append(results, domain.AppliedOp{
					ID: op.ID, InspectionID: op.InspectionID, Kind: op.Kind,
					Error: err.Error(), At: s.clock.Now().UTC(),
				})
			}
			continue
		}
		results = append(results, applied...)
		if seq > serverSeq {
			serverSeq = seq
		}
	}

	return PushResult{Results: results, ServerSeq: serverSeq}, nil
}

func (s *SyncService) pushOne(ctx context.Context, clientID, inspectionID string, ops []domain.Operation) ([]domain.AppliedOp, int64, error) {
	const maxAttempts = 3

	var lastErr error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		results, seq, err := s.pushOnce(ctx, clientID, inspectionID, ops)
		if err == nil {
			return results, seq, nil
		}
		if !errors.Is(err, domain.ErrConflict) {
			return nil, 0, err
		}
		// Another writer moved the document between the read and the write.
		// Re-applying is safe because operations are idempotent by id.
		lastErr = err
	}
	return nil, 0, fmt.Errorf("gave up after %d attempts: %w", maxAttempts, lastErr)
}

func (s *SyncService) pushOnce(ctx context.Context, clientID, inspectionID string, ops []domain.Operation) ([]domain.AppliedOp, int64, error) {
	var (
		results []domain.AppliedOp
		seq     int64
	)
	err := s.tx.InTx(ctx, func(ctx context.Context, store Store) error {
		// The sequence is allocated inside the transaction on purpose. Allocating
		// it outside would be faster and would be wrong: a document could then
		// commit with a sequence lower than one a device has already pulled
		// past, and that device would never see it. The assignment is to the
		// outer variable, which is what the caller reports as the server's
		// position after the batch.
		var err error
		seq, err = store.NextSeq(ctx)
		if err != nil {
			return err
		}

		created := false
		inspection, err := store.GetInspection(ctx, inspectionID)
		if errors.Is(err, domain.ErrNotFound) {
			// The device started this inspection with no signal, so the first
			// time the server hears about it is this push.
			inspection, err = s.startInspection(ctx, store, clientID, inspectionID, ops, seq)
			if err != nil {
				return err
			}
			created = true
		} else if err != nil {
			return err
		}
		template, err := store.GetTemplate(ctx, inspection.Template.Key, inspection.Template.Version)
		if err != nil {
			return err
		}

		opIDs := make([]string, 0, len(ops))
		for _, op := range ops {
			opIDs = append(opIDs, op.ID)
		}
		already, err := store.OperationResults(ctx, inspectionID, opIDs)
		if err != nil {
			return err
		}

		previousRev := inspection.Rev
		now := s.clock.Now().UTC()
		fresh := make([]domain.AppliedOp, 0, len(ops))

		for _, op := range ops {
			if done, ok := already[op.ID]; ok {
				// The device is retrying an operation the server already
				// applied. Answer with the original result.
				fresh = append(fresh, done)
				continue
			}
			if err := op.Validate(); err != nil {
				refused := domain.AppliedOp{
					ID: op.ID, InspectionID: op.InspectionID, Kind: op.Kind,
					Error: err.Error(), Rev: inspection.Rev, At: now,
				}
				fresh = append(fresh, refused)
				continue
			}
			if op.Kind == domain.OpStart {
				// Starting is what created the document on this push, so it is
				// applied; on a later push the document already exists and the
				// repeat is a no-op.
				fresh = append(fresh, domain.AppliedOp{
					ID: op.ID, InspectionID: op.InspectionID, Kind: op.Kind,
					Applied: created, Rev: inspection.Rev, At: now,
				})
				continue
			}
			result, err := inspection.Apply(op, *template, now)
			if err != nil {
				refused := domain.AppliedOp{
					ID: op.ID, InspectionID: op.InspectionID, Kind: op.Kind,
					Error: err.Error(), Rev: inspection.Rev, At: now,
				}
				fresh = append(fresh, refused)
				continue
			}
			fresh = append(fresh, result)
		}

		// Only write when an operation applied now changed something: a batch
		// the server has already seen must not bump the revision or the sync
		// sequence, or every retry would look like news to the other devices.
		changed := false
		for _, r := range fresh {
			if _, recorded := already[r.ID]; recorded {
				continue
			}
			if r.Applied {
				changed = true
				break
			}
		}
		if changed {
			if err := store.SaveInspection(ctx, inspection, previousRev, seq); err != nil {
				return err
			}
		}

		// Operations the server already recorded are not inserted again: a
		// duplicate insert would abort the transaction, and a retried batch is
		// the normal case after a dropped response.
		toAppend := make([]domain.AppliedOp, 0, len(fresh))
		for _, result := range fresh {
			if _, recorded := already[result.ID]; recorded {
				continue
			}
			toAppend = append(toAppend, result)
		}
		if err := store.AppendOperations(ctx, toAppend); err != nil {
			return err
		}
		results = fresh
		return nil
	})
	if err != nil {
		return nil, 0, err
	}
	return results, seq, nil
}

// startInspection creates the document from the device's first operation.
// Starting twice is not an error: the second call sees the document already
// exists and leaves it alone.
func (s *SyncService) startInspection(ctx context.Context, store Store, clientID, inspectionID string, ops []domain.Operation, seq int64) (*domain.Inspection, error) {
	var start *domain.Operation
	for i := range ops {
		if ops[i].Kind == domain.OpStart {
			if start == nil || ops[i].ClientSeq < start.ClientSeq {
				start = &ops[i]
			}
		}
	}
	if start == nil {
		return nil, fmt.Errorf("%w: inspection %s is unknown and the batch does not start it", domain.ErrNotFound, inspectionID)
	}
	if err := start.Validate(); err != nil {
		return nil, err
	}

	startedAt := start.OccurredAt
	if startedAt.IsZero() {
		startedAt = s.clock.Now().UTC()
	}
	inspection, err := domain.NewInspection(inspectionID, start.Start.SiteID, start.Start.AssetID, clientID,
		domain.TemplateRef{Key: start.Start.TemplateKey, Version: start.Start.TemplateVersion}, startedAt)
	if err != nil {
		return nil, err
	}
	inspection.Location = start.Start.Location

	if err := store.CreateInspection(ctx, inspection, seq); err != nil {
		if errors.Is(err, domain.ErrConflict) {
			// Another device created it between our read and our insert.
			return store.GetInspection(ctx, inspectionID)
		}
		return nil, err
	}
	return inspection, nil
}

// PullRequest asks for everything that changed after a cursor.
type PullRequest struct {
	Since int64
	Limit int
}

// PullResult carries the documents and the cursor to send next time.
type PullResult struct {
	Inspections []domain.Inspection `json:"inspections"`
	Cursor      int64               `json:"cursor"`
}

// Pull returns the inspections that changed after the device's cursor. The
// cursor is a monotonic server sequence, not a timestamp: two writes in the
// same millisecond must not be able to hide behind each other.
func (s *SyncService) Pull(ctx context.Context, req PullRequest) (PullResult, error) {
	limit := req.Limit
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	if req.Since < 0 {
		return PullResult{}, domain.Invalid("since", "since must not be negative")
	}

	changed, cursor, err := s.store.ChangesSince(ctx, req.Since, limit)
	if err != nil {
		return PullResult{}, err
	}
	if cursor < req.Since {
		cursor = req.Since
	}
	return PullResult{Inspections: changed, Cursor: cursor}, nil
}
