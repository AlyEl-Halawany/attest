package domain_test

import (
	"errors"
	"testing"
	"time"

	"github.com/AlyEl-Halawany/attest/backend/internal/domain"
)

func testTemplate() domain.Template {
	return domain.Template{
		Key:     "fire-extinguisher",
		Version: 2,
		Title:   "Extinguisher inspection",
		Fields: []domain.TemplateField{
			{Key: "pressure", Label: "Pressure gauge", Type: domain.FieldSelect, Required: true,
				Options: []string{"green", "low", "high"}},
			{Key: "seal", Label: "Tamper seal intact", Type: domain.FieldBool, Required: true},
			{Key: "weight_kg", Label: "Weight", Type: domain.FieldNumber},
			{Key: "photo", Label: "Photo of the gauge", Type: domain.FieldPhoto, Required: true},
			{Key: "notes", Label: "Notes", Type: domain.FieldText},
		},
	}
}

func ptr[T any](v T) *T { return &v }

func newDraft(t *testing.T, at time.Time) *domain.Inspection {
	t.Helper()
	insp, err := domain.NewInspection("insp-1", "site-1", "asset-1", "tech-1",
		domain.TemplateRef{Key: "fire-extinguisher", Version: 2}, at)
	if err != nil {
		t.Fatalf("new inspection: %v", err)
	}
	return insp
}

func TestTemplateValidate(t *testing.T) {
	if err := testTemplate().Validate(); err != nil {
		t.Fatalf("valid template rejected: %v", err)
	}

	duplicate := testTemplate()
	duplicate.Fields[1].Key = "pressure"
	if err := duplicate.Validate(); err == nil {
		t.Fatal("duplicate field keys accepted")
	}

	selectWithoutOptions := testTemplate()
	selectWithoutOptions.Fields[0].Options = nil
	if err := selectWithoutOptions.Validate(); err == nil {
		t.Fatal("select field without options accepted")
	}

	unknownType := testTemplate()
	unknownType.Fields[2].Type = "date"
	if err := unknownType.Validate(); err == nil {
		t.Fatal("unknown field type accepted")
	}
}

func TestValidateValueMatchesFieldType(t *testing.T) {
	tpl := testTemplate()
	pressure, _ := tpl.Field("pressure")
	weight, _ := tpl.Field("weight_kg")

	cases := []struct {
		name  string
		field domain.TemplateField
		value domain.Value
		ok    bool
	}{
		{"select option", pressure, domain.Value{Choice: ptr("green")}, true},
		{"select outside options", pressure, domain.Value{Choice: ptr("purple")}, false},
		{"number", weight, domain.Value{Number: ptr(4.2)}, true},
		{"number given text", weight, domain.Value{Text: ptr("4.2")}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := domain.ValidateValue(tc.field, tc.value)
			if tc.ok && err != nil {
				t.Fatalf("expected a valid value, got %v", err)
			}
			if !tc.ok && err == nil {
				t.Fatal("expected a validation error")
			}
		})
	}
}

func TestSubmitRequiresEveryRequiredField(t *testing.T) {
	at := time.Date(2026, 3, 2, 9, 0, 0, 0, time.UTC)
	insp := newDraft(t, at)
	tpl := testTemplate()

	err := insp.Submit(tpl, at)
	if !errors.Is(err, domain.ErrIncomplete) {
		t.Fatalf("expected ErrIncomplete, got %v", err)
	}

	pressure, _ := tpl.Field("pressure")
	seal, _ := tpl.Field("seal")
	photo, _ := tpl.Field("photo")
	must(t, insp.SetValue(pressure, domain.Value{Choice: ptr("green")}, at))
	must(t, insp.SetValue(seal, domain.Value{Bool: ptr(true)}, at))
	_, err = insp.AttachPhoto(photo, "photo-1", at)
	must(t, err)

	if err := insp.Submit(tpl, at); err != nil {
		t.Fatalf("submit with every required field answered: %v", err)
	}
	if insp.Status != domain.StatusSubmitted {
		t.Fatalf("status after submit is %s", insp.Status)
	}

	// The record is evidence once submitted; editing it has to fail.
	if err := insp.SetValue(pressure, domain.Value{Choice: ptr("low")}, at); !errors.Is(err, domain.ErrClosed) {
		t.Fatalf("editing a submitted inspection: %v", err)
	}
}

func TestConflictingWriteKeepsBothValues(t *testing.T) {
	at := time.Date(2026, 3, 2, 9, 0, 0, 0, time.UTC)
	insp := newDraft(t, at)
	tpl := testTemplate()

	// Device A writes from revision 0: no conflict.
	result, err := insp.Apply(domain.Operation{
		ID: "op-a", InspectionID: insp.ID, Kind: domain.OpSetValue, ClientID: "device-a",
		FieldKey: "pressure", BaseFieldRev: 0, Value: &domain.Value{Choice: ptr("green")},
	}, tpl, at)
	must(t, err)
	if result.Conflict != nil {
		t.Fatal("first write reported a conflict")
	}

	// Device B still believes the field is at revision 0. Its write wins by
	// arrival, and the value it overwrote is recorded rather than dropped.
	result, err = insp.Apply(domain.Operation{
		ID: "op-b", InspectionID: insp.ID, Kind: domain.OpSetValue, ClientID: "device-b",
		FieldKey: "pressure", BaseFieldRev: 0, Value: &domain.Value{Choice: ptr("low")},
	}, tpl, at)
	must(t, err)
	if result.Conflict == nil {
		t.Fatal("stale write was not reported as a conflict")
	}
	if got := *result.Conflict.LosingValue.Choice; got != "green" {
		t.Fatalf("losing value is %q, want green", got)
	}
	if got := *result.Conflict.WinningValue.Choice; got != "low" {
		t.Fatalf("winning value is %q, want low", got)
	}
	if len(insp.Conflicts) != 1 {
		t.Fatalf("inspection has %d conflicts", len(insp.Conflicts))
	}

	// A device that knows the current revision writes without a conflict.
	result, err = insp.Apply(domain.Operation{
		ID: "op-c", InspectionID: insp.ID, Kind: domain.OpSetValue, ClientID: "device-b",
		FieldKey: "pressure", BaseFieldRev: insp.FieldRev["pressure"], Value: &domain.Value{Choice: ptr("high")},
	}, tpl, at)
	must(t, err)
	if result.Conflict != nil {
		t.Fatal("an up-to-date write reported a conflict")
	}
	if got := *insp.Values["pressure"].Choice; got != "high" {
		t.Fatalf("field holds %q after the third write", got)
	}
}

func TestAttachingTheSamePhotoTwiceIsANoOp(t *testing.T) {
	at := time.Date(2026, 3, 2, 9, 0, 0, 0, time.UTC)
	insp := newDraft(t, at)
	tpl := testTemplate()
	photo, _ := tpl.Field("photo")

	first, err := insp.AttachPhoto(photo, "photo-1", at)
	must(t, err)
	if !first {
		t.Fatal("first attach was reported as a no-op")
	}
	second, err := insp.AttachPhoto(photo, "photo-1", at)
	must(t, err)
	if second {
		t.Fatal("attaching the same photo twice changed the document")
	}
	if len(insp.Values["photo"].Photos) != 1 {
		t.Fatalf("photo list holds %d entries", len(insp.Values["photo"].Photos))
	}
}

func TestUnknownFieldIsRefused(t *testing.T) {
	at := time.Date(2026, 3, 2, 9, 0, 0, 0, time.UTC)
	insp := newDraft(t, at)
	_, err := insp.Apply(domain.Operation{
		ID: "op-x", InspectionID: insp.ID, Kind: domain.OpSetValue, ClientID: "device-a",
		FieldKey: "not_on_this_form", BaseFieldRev: 0, Value: &domain.Value{Text: ptr("x")},
	}, testTemplate(), at)
	if err == nil {
		t.Fatal("a field outside the pinned template version was accepted")
	}
}

func TestReviewRequiresASubmission(t *testing.T) {
	at := time.Date(2026, 3, 2, 9, 0, 0, 0, time.UTC)
	insp := newDraft(t, at)
	if err := insp.Review("supervisor-1", domain.SeverityPass, "", at); !errors.Is(err, domain.ErrClosed) {
		t.Fatalf("reviewing a draft: %v", err)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
