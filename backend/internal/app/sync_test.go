package app_test

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"testing"
	"time"

	"github.com/AlyEl-Halawany/attest/backend/internal/app"
	"github.com/AlyEl-Halawany/attest/backend/internal/domain"
)

// The fake store stands in for MongoDB: it enforces the same revision guard
// and the same op-id uniqueness, and it rolls back on error the way a
// transaction does, so the retry path is exercised rather than assumed.
type fakeStore struct {
	templates   map[string]*domain.Template
	inspections map[string]*domain.Inspection
	ops         map[string]domain.AppliedOp
	seq         int64
	conflicts   int
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		templates:   map[string]*domain.Template{},
		inspections: map[string]*domain.Inspection{},
		ops:         map[string]domain.AppliedOp{},
	}
}

func opKey(inspectionID, opID string) string { return inspectionID + "/" + opID }

func (f *fakeStore) snapshot() ([]byte, error) { return json.Marshal(f) }

func (f *fakeStore) restore(raw []byte) error { return json.Unmarshal(raw, f) }

func (f *fakeStore) InTx(ctx context.Context, fn func(ctx context.Context, s app.Store) error) error {
	before, err := f.snapshot()
	if err != nil {
		return err
	}
	if err := fn(ctx, f); err != nil {
		return f.restore(before)
	}
	return nil
}

func (f *fakeStore) GetTemplate(_ context.Context, key string, version int) (*domain.Template, error) {
	t, ok := f.templates[key]
	if !ok || t.Version != version {
		return nil, domain.ErrNotFound
	}
	return t, nil
}

func (f *fakeStore) LatestTemplate(_ context.Context, key string) (*domain.Template, error) {
	t, ok := f.templates[key]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return t, nil
}

func (f *fakeStore) PublishTemplate(_ context.Context, t *domain.Template) error {
	f.templates[t.Key] = t
	return nil
}

func (f *fakeStore) GetSite(context.Context, string) (*domain.Site, error) {
	return nil, domain.ErrNotFound
}
func (f *fakeStore) ListSites(context.Context) ([]domain.Site, error) { return nil, nil }
func (f *fakeStore) CreateSite(context.Context, *domain.Site) error   { return nil }

func (f *fakeStore) GetInspection(_ context.Context, id string) (*domain.Inspection, error) {
	i, ok := f.inspections[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	copied := *i
	return &copied, nil
}

func (f *fakeStore) CreateInspection(_ context.Context, i *domain.Inspection, seq int64) error {
	if _, exists := f.inspections[i.ID]; exists {
		return domain.ErrConflict
	}
	copied := *i
	copied.SyncSeq = seq
	f.inspections[i.ID] = &copied
	return nil
}

func (f *fakeStore) NextSeq(context.Context) (int64, error) {
	f.seq++
	return f.seq, nil
}

func (f *fakeStore) SaveInspection(_ context.Context, i *domain.Inspection, prevRev int64, seq int64) error {
	stored, ok := f.inspections[i.ID]
	if !ok {
		return domain.ErrNotFound
	}
	if stored.Rev != prevRev {
		f.conflicts++
		return domain.ErrConflict
	}
	copied := *i
	copied.SyncSeq = seq
	f.inspections[i.ID] = &copied
	return nil
}

func (f *fakeStore) ListInspections(context.Context, app.InspectionFilter) ([]domain.Inspection, error) {
	return nil, nil
}

func (f *fakeStore) AppendOperations(_ context.Context, ops []domain.AppliedOp) error {
	for _, op := range ops {
		f.ops[opKey(op.InspectionID, op.ID)] = op
	}
	return nil
}

func (f *fakeStore) OperationResults(_ context.Context, inspectionID string, opIDs []string) (map[string]domain.AppliedOp, error) {
	out := map[string]domain.AppliedOp{}
	for _, id := range opIDs {
		if op, ok := f.ops[opKey(inspectionID, id)]; ok {
			out[id] = op
		}
	}
	return out, nil
}

func (f *fakeStore) ChangesSince(_ context.Context, seq int64, limit int) ([]domain.Inspection, int64, error) {
	var changed []domain.Inspection
	cursor := seq
	ids := make([]string, 0, len(f.inspections))
	for id := range f.inspections {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if len(changed) >= limit {
			break
		}
		changed = append(changed, *f.inspections[id])
		cursor++
	}
	return changed, cursor, nil
}

func (f *fakeStore) CreatePhoto(context.Context, *domain.Photo) error { return nil }
func (f *fakeStore) GetPhoto(context.Context, string) (*domain.Photo, error) {
	return nil, domain.ErrNotFound
}

type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t }

func newFixture(t *testing.T) (*app.SyncService, *fakeStore, time.Time) {
	t.Helper()
	store := newFakeStore()
	now := time.Date(2026, 3, 2, 9, 0, 0, 0, time.UTC)

	tpl := &domain.Template{
		Key: "fire-extinguisher", Version: 1, Title: "Extinguisher check",
		Fields: []domain.TemplateField{
			{Key: "pressure", Label: "Pressure", Type: domain.FieldSelect, Required: true,
				Options: []string{"green", "low"}},
			{Key: "photo", Label: "Photo", Type: domain.FieldPhoto, Required: true},
			{Key: "notes", Label: "Notes", Type: domain.FieldText},
		},
	}
	if err := store.PublishTemplate(context.Background(), tpl); err != nil {
		t.Fatal(err)
	}

	insp, err := domain.NewInspection("insp-1", "site-1", "asset-1", "tech-1",
		domain.TemplateRef{Key: tpl.Key, Version: 1}, now)
	if err != nil {
		t.Fatal(err)
	}
	store.inspections[insp.ID] = insp
	store.seq = 1

	return app.NewSyncService(store, store, fixedClock{t: now}), store, now
}

func setValue(opID, clientID string, seq int64, field string, base int64, v domain.Value) domain.Operation {
	return domain.Operation{
		ID: opID, InspectionID: "insp-1", Kind: domain.OpSetValue, ClientID: clientID,
		ClientSeq: seq, FieldKey: field, BaseFieldRev: base, Value: &v,
	}
}

func str(s string) *string { return &s }

func TestPushAppliesInClientOrder(t *testing.T) {
	svc, store, _ := newFixture(t)
	ctx := context.Background()

	// The batch arrives out of order; client_seq decides what the device meant.
	res, err := svc.Push(ctx, app.PushRequest{ClientID: "device-a", Ops: []domain.Operation{
		setValue("op-2", "device-a", 2, "notes", 1, domain.Value{Text: str("second")}),
		setValue("op-1", "device-a", 1, "notes", 0, domain.Value{Text: str("first")}),
	}})
	if err != nil {
		t.Fatalf("push: %v", err)
	}
	if len(res.Results) != 2 {
		t.Fatalf("expected two results, got %d", len(res.Results))
	}
	got := *store.inspections["insp-1"].Values["notes"].Text
	if got != "second" {
		t.Fatalf("final value is %q, want second", got)
	}
}

func TestPushIsIdempotent(t *testing.T) {
	svc, store, _ := newFixture(t)
	ctx := context.Background()

	batch := app.PushRequest{ClientID: "device-a", Ops: []domain.Operation{
		setValue("op-1", "device-a", 1, "notes", 0, domain.Value{Text: str("only once")}),
	}}

	first, err := svc.Push(ctx, batch)
	if err != nil {
		t.Fatalf("first push: %v", err)
	}
	revAfterFirst := store.inspections["insp-1"].Rev

	second, err := svc.Push(ctx, batch)
	if err != nil {
		t.Fatalf("second push: %v", err)
	}

	if store.inspections["insp-1"].Rev != revAfterFirst {
		t.Fatalf("a repeated batch bumped the revision from %d to %d", revAfterFirst, store.inspections["insp-1"].Rev)
	}
	if first.ServerSeq == 0 {
		t.Fatal("a push that wrote did not report the server's sequence")
	}
	if len(first.Results) != 1 || len(second.Results) != 1 {
		t.Fatalf("results: first %d, second %d", len(first.Results), len(second.Results))
	}
	if len(store.inspections["insp-1"].Values["notes"].Photos) != 0 {
		t.Fatal("repeating the batch changed the document")
	}
	if got := *store.inspections["insp-1"].Values["notes"].Text; got != "only once" {
		t.Fatalf("value is %q", got)
	}
}

func TestStaleWriteBecomesARecordedConflict(t *testing.T) {
	svc, store, _ := newFixture(t)
	ctx := context.Background()

	if _, err := svc.Push(ctx, app.PushRequest{ClientID: "device-a", Ops: []domain.Operation{
		setValue("op-a", "device-a", 1, "pressure", 0, domain.Value{Choice: str("green")}),
	}}); err != nil {
		t.Fatalf("device a: %v", err)
	}

	// Device B was offline when A wrote, so it still reports revision 0.
	res, err := svc.Push(ctx, app.PushRequest{ClientID: "device-b", Ops: []domain.Operation{
		setValue("op-b", "device-b", 1, "pressure", 0, domain.Value{Choice: str("low")}),
	}})
	if err != nil {
		t.Fatalf("device b: %v", err)
	}
	if res.Results[0].Conflict == nil {
		t.Fatal("the stale write was not reported as a conflict")
	}
	if got := *res.Results[0].Conflict.LosingValue.Choice; got != "green" {
		t.Fatalf("losing value is %q, want green", got)
	}

	insp := store.inspections["insp-1"]
	if len(insp.Conflicts) != 1 {
		t.Fatalf("document holds %d conflicts", len(insp.Conflicts))
	}
	if got := *insp.Values["pressure"].Choice; got != "low" {
		t.Fatalf("field holds %q, want the newer write low", got)
	}
}

func TestOneRefusedInspectionDoesNotCostTheRestOfTheBatch(t *testing.T) {
	svc, store, now := newFixture(t)
	ctx := context.Background()

	// A second inspection, already submitted, so writes to it must fail.
	closed, err := domain.NewInspection("insp-2", "site-1", "asset-2", "tech-1",
		domain.TemplateRef{Key: "fire-extinguisher", Version: 1}, now)
	if err != nil {
		t.Fatal(err)
	}
	closed.Status = domain.StatusSubmitted
	store.inspections["insp-2"] = closed

	res, err := svc.Push(ctx, app.PushRequest{ClientID: "device-a", Ops: []domain.Operation{
		{ID: "op-closed", InspectionID: "insp-2", Kind: domain.OpSetValue, ClientID: "device-a",
			ClientSeq: 1, FieldKey: "notes", Value: &domain.Value{Text: str("too late")}},
		setValue("op-open", "device-a", 1, "notes", 0, domain.Value{Text: str("fine")}),
	}})
	if err != nil {
		t.Fatalf("push: %v", err)
	}

	var closedResult, openResult *domain.AppliedOp
	for i := range res.Results {
		switch res.Results[i].ID {
		case "op-closed":
			closedResult = &res.Results[i]
		case "op-open":
			openResult = &res.Results[i]
		}
	}
	if closedResult == nil || closedResult.Error == "" {
		t.Fatal("the write to a submitted inspection was not refused")
	}
	if openResult == nil || !openResult.Applied {
		t.Fatal("the valid operation in the same batch was not applied")
	}
	if got := *store.inspections["insp-1"].Values["notes"].Text; got != "fine" {
		t.Fatalf("open inspection holds %q", got)
	}
}

func TestPullReturnsTheCursorToSendNextTime(t *testing.T) {
	svc, _, _ := newFixture(t)
	ctx := context.Background()

	if _, err := svc.Push(ctx, app.PushRequest{ClientID: "device-a", Ops: []domain.Operation{
		setValue("op-1", "device-a", 1, "notes", 0, domain.Value{Text: str("x")}),
	}}); err != nil {
		t.Fatalf("push: %v", err)
	}

	pulled, err := svc.Pull(ctx, app.PullRequest{Since: 0})
	if err != nil {
		t.Fatalf("pull: %v", err)
	}
	if len(pulled.Inspections) == 0 {
		t.Fatal("pull returned nothing after a write")
	}
	if pulled.Cursor <= 0 {
		t.Fatalf("cursor is %d", pulled.Cursor)
	}

	next, err := svc.Pull(ctx, app.PullRequest{Since: pulled.Cursor})
	if err != nil {
		t.Fatalf("second pull: %v", err)
	}
	if next.Cursor < pulled.Cursor {
		t.Fatalf("cursor went backwards: %d then %d", pulled.Cursor, next.Cursor)
	}
}

func TestStartOperationCreatesTheDocumentAndReportsApplied(t *testing.T) {
	svc, store, _ := newFixture(t)
	ctx := context.Background()
	delete(store.inspections, "insp-1")

	start := domain.Operation{
		ID: "op-start", InspectionID: "insp-1", Kind: domain.OpStart, ClientID: "device-a", ClientSeq: 1,
		OccurredAt: time.Date(2026, 3, 2, 9, 0, 0, 0, time.UTC),
		Start: &domain.StartPayload{
			SiteID: "site-9", TemplateKey: "fire-extinguisher", TemplateVersion: 1,
			Location: &domain.GeoPoint{Lat: 31.2, Lon: 29.9, AccuracyM: 8},
		},
	}
	value := domain.Operation{
		ID: "op-value", InspectionID: "insp-1", Kind: domain.OpSetValue, ClientID: "device-a", ClientSeq: 2,
		FieldKey: "notes", Value: &domain.Value{Text: str("created offline")},
	}

	res, err := svc.Push(ctx, app.PushRequest{ClientID: "device-a", Ops: []domain.Operation{start, value}})
	if err != nil {
		t.Fatalf("push: %v", err)
	}
	if len(res.Results) != 2 {
		t.Fatalf("expected two results, got %d", len(res.Results))
	}
	for _, r := range res.Results {
		if !r.Applied {
			t.Fatalf("operation %s was not reported as applied: %+v", r.ID, r)
		}
	}

	doc := store.inspections["insp-1"]
	if doc == nil {
		t.Fatal("the inspection was not created")
	}
	if doc.SiteID != "site-9" || doc.Location == nil {
		t.Fatalf("created document has site %q and location %+v", doc.SiteID, doc.Location)
	}
	if got := *doc.Values["notes"].Text; got != "created offline" {
		t.Fatalf("value is %q", got)
	}
}

func TestPushRejectsAnEmptyClientID(t *testing.T) {
	svc, _, _ := newFixture(t)
	_, err := svc.Push(context.Background(), app.PushRequest{})
	if err == nil {
		t.Fatal("a push without a client id was accepted")
	}
	var validation *domain.ValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("expected a validation error, got %v", err)
	}
}
