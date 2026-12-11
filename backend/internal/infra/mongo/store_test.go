package mongo_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/AlyEl-Halawany/attest/backend/internal/app"
	"github.com/AlyEl-Halawany/attest/backend/internal/domain"
	"github.com/AlyEl-Halawany/attest/backend/internal/infra/mongo/mongotest"
)

// These tests run against a real mongod. The behaviour they pin - the
// revision guard, the idempotent operation log and the monotonic pull cursor -
// is behaviour of the database, not of a struct, so a fake would prove nothing.

type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t }

func seed(t *testing.T) (context.Context, *app.SyncService, app.Store, time.Time) {
	t.Helper()
	db := mongotest.Setup(t)
	ctx := context.Background()

	tpl := &domain.Template{
		Key: "fire-extinguisher", Version: 1, Title: "Extinguisher check",
		Fields: []domain.TemplateField{
			{Key: "pressure", Label: "Pressure", Type: domain.FieldSelect, Required: true,
				Options: []string{"green", "low"}},
			{Key: "notes", Label: "Notes", Type: domain.FieldText},
		},
	}
	if err := db.Store().PublishTemplate(ctx, tpl); err != nil {
		t.Fatalf("publish template: %v", err)
	}

	now := time.Date(2026, 3, 2, 9, 0, 0, 0, time.UTC)
	insp, err := domain.NewInspection("insp-1", "site-1", "asset-1", "tech-1",
		domain.TemplateRef{Key: tpl.Key, Version: 1}, now)
	if err != nil {
		t.Fatalf("new inspection: %v", err)
	}
	seq, err := db.Store().NextSeq(ctx)
	if err != nil {
		t.Fatalf("next sequence: %v", err)
	}
	if err := db.Store().CreateInspection(ctx, insp, seq); err != nil {
		t.Fatalf("seed inspection: %v", err)
	}

	return ctx, app.NewSyncService(db, db.Store(), fixedClock{t: now}), db.Store(), now
}

func setOp(id, client string, seq int64, field string, base int64, v domain.Value) domain.Operation {
	return domain.Operation{
		ID: id, InspectionID: "insp-1", Kind: domain.OpSetValue, ClientID: client,
		ClientSeq: seq, FieldKey: field, BaseFieldRev: base, Value: &v,
	}
}

func str(s string) *string { return &s }

func TestSyncRoundTripAgainstMongo(t *testing.T) {
	ctx, svc, store, _ := seed(t)

	pushed, err := svc.Push(ctx, app.PushRequest{ClientID: "device-a", Ops: []domain.Operation{
		setOp("op-1", "device-a", 1, "notes", 0, domain.Value{Text: str("gauge at 12 bar")}),
	}})
	if err != nil {
		t.Fatalf("push: %v", err)
	}
	if !pushed.Results[0].Applied {
		t.Fatalf("operation was not applied: %+v", pushed.Results[0])
	}

	pulled, err := svc.Pull(ctx, app.PullRequest{Since: 0})
	if err != nil {
		t.Fatalf("pull: %v", err)
	}
	if len(pulled.Inspections) != 1 {
		t.Fatalf("pull returned %d documents", len(pulled.Inspections))
	}
	if got := *pulled.Inspections[0].Values["notes"].Text; got != "gauge at 12 bar" {
		t.Fatalf("pulled value is %q", got)
	}
	if pulled.Cursor != pulled.Inspections[0].SyncSeq {
		t.Fatalf("cursor %d does not match the document sequence %d", pulled.Cursor, pulled.Inspections[0].SyncSeq)
	}

	// Pulling again from the new cursor returns nothing.
	again, err := svc.Pull(ctx, app.PullRequest{Since: pulled.Cursor})
	if err != nil {
		t.Fatalf("second pull: %v", err)
	}
	if len(again.Inspections) != 0 {
		t.Fatalf("second pull returned %d documents", len(again.Inspections))
	}

	if _, err := store.GetInspection(ctx, "insp-1"); err != nil {
		t.Fatalf("read back: %v", err)
	}
}

func TestRepeatedBatchIsAppliedOnce(t *testing.T) {
	ctx, svc, store, _ := seed(t)

	batch := app.PushRequest{ClientID: "device-a", Ops: []domain.Operation{
		setOp("op-1", "device-a", 1, "notes", 0, domain.Value{Text: str("once")}),
	}}
	if _, err := svc.Push(ctx, batch); err != nil {
		t.Fatalf("first push: %v", err)
	}
	after, err := store.GetInspection(ctx, "insp-1")
	if err != nil {
		t.Fatalf("read: %v", err)
	}

	if _, err := svc.Push(ctx, batch); err != nil {
		t.Fatalf("second push: %v", err)
	}
	again, err := store.GetInspection(ctx, "insp-1")
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if again.Rev != after.Rev || again.SyncSeq != after.SyncSeq {
		t.Fatalf("a repeated batch wrote again: rev %d->%d, seq %d->%d",
			after.Rev, again.Rev, after.SyncSeq, again.SyncSeq)
	}
	if n := countOps(t, ctx, store); n != 1 {
		t.Fatalf("operation log holds %d rows", n)
	}
}

func countOps(t *testing.T, ctx context.Context, store app.Store) int {
	t.Helper()
	results, err := store.OperationResults(ctx, "insp-1", []string{"op-1"})
	if err != nil {
		t.Fatalf("operation results: %v", err)
	}
	return len(results)
}

func TestTwoDevicesWritingTheSameFieldFromTheSameRevision(t *testing.T) {
	ctx, svc, store, _ := seed(t)

	var wg sync.WaitGroup
	start := make(chan struct{})
	results := make([][]domain.AppliedOp, 2)
	clients := []string{"device-a", "device-b"}

	for i, client := range clients {
		wg.Add(1)
		go func(i int, client string) {
			defer wg.Done()
			<-start
			value := "green"
			if client == "device-b" {
				value = "low"
			}
			pushed, err := svc.Push(ctx, app.PushRequest{ClientID: client, Ops: []domain.Operation{
				setOp("op-"+client, client, 1, "pressure", 0, domain.Value{Choice: str(value)}),
			}})
			if err != nil {
				t.Errorf("%s push: %v", client, err)
				return
			}
			results[i] = pushed.Results
		}(i, client)
	}
	close(start)
	wg.Wait()

	doc, err := store.GetInspection(ctx, "insp-1")
	if err != nil {
		t.Fatalf("read: %v", err)
	}

	// Both operations are in the log whatever the outcome: that is the promise
	// that a conflict is resolved rather than lost.
	recorded, err := store.OperationResults(ctx, "insp-1", []string{"op-device-a", "op-device-b"})
	if err != nil {
		t.Fatalf("operation results: %v", err)
	}
	if len(recorded) != 2 {
		t.Fatalf("the log holds %d of the 2 operations", len(recorded))
	}

	// The document has one value, and if the two writes disagreed the loser is
	// recorded as a conflict.
	if doc.Values["pressure"].Choice == nil {
		t.Fatal("pressure has no value after two writes")
	}
	if len(doc.Conflicts) > 1 {
		t.Fatalf("document recorded %d conflicts", len(doc.Conflicts))
	}
	if len(doc.Conflicts) == 1 && doc.Conflicts[0].LosingValue.Choice == nil {
		t.Fatal("the conflict record lost the overwritten value")
	}
}

func TestSaveInspectionRefusesAStaleRevision(t *testing.T) {
	ctx, _, store, _ := seed(t)

	doc, err := store.GetInspection(ctx, "insp-1")
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	doc.Values["notes"] = domain.Value{Text: str("first writer")}
	seq, err := store.NextSeq(ctx)
	if err != nil {
		t.Fatalf("next sequence: %v", err)
	}
	if err := store.SaveInspection(ctx, doc, doc.Rev, seq); err != nil {
		t.Fatalf("first save: %v", err)
	}

	// A second writer that read the same revision must lose.
	stale, err := store.GetInspection(ctx, "insp-1")
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	stale.Rev = doc.Rev - 1
	staleSeq, err := store.NextSeq(ctx)
	if err != nil {
		t.Fatalf("next sequence: %v", err)
	}
	if err := store.SaveInspection(ctx, stale, stale.Rev, staleSeq); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected ErrConflict, got %v", err)
	}
}

// Concurrent pushes must all land, and the pull cursor must never skip a
// document. Allocating the sequence inside the transaction is what guarantees
// the second half of that: allocation order and commit order are the same.
func TestConcurrentPushesAllLandAndAreAllPullable(t *testing.T) {
	ctx, svc, store, now := seed(t)

	const writers = 8
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < writers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			client := fmt.Sprintf("device-%d", i)
			inspectionID := fmt.Sprintf("insp-concurrent-%d", i)
			_, err := svc.Push(ctx, app.PushRequest{ClientID: client, Ops: []domain.Operation{
				{
					ID: "op-start", InspectionID: inspectionID, Kind: domain.OpStart,
					ClientID: client, ClientSeq: 1, OccurredAt: now,
					Start: &domain.StartPayload{SiteID: "site-1", TemplateKey: "fire-extinguisher", TemplateVersion: 1},
				},
				{
					ID: "op-value", InspectionID: inspectionID, Kind: domain.OpSetValue,
					ClientID: client, ClientSeq: 2, FieldKey: "notes",
					Value: &domain.Value{Text: str(fmt.Sprintf("writer %d", i))},
				},
			}})
			if err != nil {
				t.Errorf("%s push: %v", client, err)
			}
		}(i)
	}
	close(start)
	wg.Wait()

	if t.Failed() {
		return
	}

	// Every document is visible to a puller starting from zero, and the cursor
	// after a full sweep is the highest sequence in the collection.
	pulled, err := svc.Pull(ctx, app.PullRequest{Since: 0, Limit: 500})
	if err != nil {
		t.Fatalf("pull: %v", err)
	}
	seen := map[string]bool{}
	highest := int64(0)
	for _, doc := range pulled.Inspections {
		seen[doc.ID] = true
		if doc.SyncSeq > highest {
			highest = doc.SyncSeq
		}
	}
	for i := 0; i < writers; i++ {
		id := fmt.Sprintf("insp-concurrent-%d", i)
		if !seen[id] {
			t.Fatalf("%s was written but a puller from zero did not see it", id)
		}
	}
	if pulled.Cursor != highest {
		t.Fatalf("cursor %d is not the highest sequence %d", pulled.Cursor, highest)
	}

	if _, err := store.GetInspection(ctx, "insp-concurrent-0"); err != nil {
		t.Fatalf("read back: %v", err)
	}
}
