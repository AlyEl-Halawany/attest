package domain

import (
	"fmt"
	"time"
)

// InspectionStatus is where an inspection is in its life. Draft is the only
// state a device may write to; the rest are server decisions.
type InspectionStatus string

const (
	StatusDraft     InspectionStatus = "draft"
	StatusSubmitted InspectionStatus = "submitted"
	StatusReviewed  InspectionStatus = "reviewed"
	StatusRejected  InspectionStatus = "rejected"
)

// Severity is the reviewer's verdict on a submitted inspection.
type Severity string

const (
	SeverityPass     Severity = "pass"
	SeverityMinor    Severity = "minor"
	SeverityMajor    Severity = "major"
	SeverityCritical Severity = "critical"
)

func (s Severity) Valid() bool {
	switch s {
	case SeverityPass, SeverityMinor, SeverityMajor, SeverityCritical:
		return true
	}
	return false
}

// GeoPoint is where a capture happened, as the device recorded it.
type GeoPoint struct {
	Lat       float64 `bson:"lat" json:"lat"`
	Lon       float64 `bson:"lon" json:"lon"`
	AccuracyM float64 `bson:"accuracy_m" json:"accuracy_m"`
}

// Value is one answer. Only the member matching the field's type is set; the
// rest stay nil, which is why the API validates against the template rather
// than trusting the shape it was sent.
type Value struct {
	Text      *string   `bson:"text,omitempty" json:"text,omitempty"`
	Number    *float64  `bson:"number,omitempty" json:"number,omitempty"`
	Bool      *bool     `bson:"bool,omitempty" json:"bool,omitempty"`
	Choice    *string   `bson:"choice,omitempty" json:"choice,omitempty"`
	Photos    []string  `bson:"photos,omitempty" json:"photos,omitempty"`
	Signature *string   `bson:"signature,omitempty" json:"signature,omitempty"`
	Geo       *GeoPoint `bson:"geo,omitempty" json:"geo,omitempty"`
	Note      string    `bson:"note,omitempty" json:"note,omitempty"`
	// CapturedAt is the device clock at capture. It is kept as evidence, not
	// used for ordering: ordering is the server's.
	CapturedAt *time.Time `bson:"captured_at,omitempty" json:"captured_at,omitempty"`
}

// Empty reports whether the answer carries nothing.
func (v Value) Empty() bool {
	return v.Text == nil && v.Number == nil && v.Bool == nil && v.Choice == nil &&
		len(v.Photos) == 0 && v.Signature == nil && v.Geo == nil
}

// Conflict records a field where two devices wrote from different base
// revisions. The losing answer is kept: the operation log still holds it, and
// this record points at both so a supervisor can see what was overwritten.
type Conflict struct {
	FieldKey     string    `bson:"field_key" json:"field_key"`
	LosingValue  Value     `bson:"losing_value" json:"losing_value"`
	WinningValue Value     `bson:"winning_value" json:"winning_value"`
	LosingOpID   string    `bson:"losing_op_id" json:"losing_op_id"`
	WinningOpID  string    `bson:"winning_op_id" json:"winning_op_id"`
	ClientID     string    `bson:"client_id" json:"client_id"`
	DetectedAt   time.Time `bson:"detected_at" json:"detected_at"`
	Resolution   string    `bson:"resolution" json:"resolution"`
}

// Inspection is the document a technician fills in on site. It is materialised
// from the operation log: Rev and FieldRev are what let a device say "I edited
// this field when it was at revision 3" and have the server notice that
// somebody else got there first.
type Inspection struct {
	ID           string           `bson:"_id" json:"id"`
	SiteID       string           `bson:"site_id" json:"site_id"`
	AssetID      string           `bson:"asset_id,omitempty" json:"asset_id,omitempty"`
	Template     TemplateRef      `bson:"template" json:"template"`
	TechnicianID string           `bson:"technician_id" json:"technician_id"`
	Status       InspectionStatus `bson:"status" json:"status"`
	Values       map[string]Value `bson:"values" json:"values"`
	FieldRev     map[string]int64 `bson:"field_rev" json:"field_rev"`
	Conflicts    []Conflict       `bson:"conflicts,omitempty" json:"conflicts,omitempty"`
	Rev          int64            `bson:"rev" json:"rev"`
	// SyncSeq is the server sequence of the last write. Devices pull with the
	// highest value they have seen, so it has to be monotonic across the whole
	// database, not per document.
	SyncSeq      int64             `bson:"sync_seq" json:"sync_seq"`
	StartedAt    time.Time         `bson:"started_at" json:"started_at"`
	SubmittedAt  *time.Time        `bson:"submitted_at,omitempty" json:"submitted_at,omitempty"`
	ReviewedAt   *time.Time        `bson:"reviewed_at,omitempty" json:"reviewed_at,omitempty"`
	ReviewedBy   string            `bson:"reviewed_by,omitempty" json:"reviewed_by,omitempty"`
	Severity     Severity          `bson:"severity,omitempty" json:"severity,omitempty"`
	UpdatedAt    time.Time         `bson:"updated_at" json:"updated_at"`
	Location     *GeoPoint         `bson:"location,omitempty" json:"location,omitempty"`
	SiteSnapshot map[string]string `bson:"site_snapshot,omitempty" json:"site_snapshot,omitempty"`
}

// NewInspection starts a draft pinned to one template version.
func NewInspection(id, siteID, assetID, technicianID string, ref TemplateRef, at time.Time) (*Inspection, error) {
	if id == "" {
		return nil, Invalid("id", "inspection id is required")
	}
	if siteID == "" {
		return nil, Invalid("site_id", "site_id is required")
	}
	if ref.Key == "" || ref.Version < 1 {
		return nil, Invalid("template", "template key and version are required")
	}
	return &Inspection{
		ID:           id,
		SiteID:       siteID,
		AssetID:      assetID,
		Template:     ref,
		TechnicianID: technicianID,
		Status:       StatusDraft,
		Values:       map[string]Value{},
		FieldRev:     map[string]int64{},
		Rev:          1,
		StartedAt:    at.UTC(),
		UpdatedAt:    at.UTC(),
	}, nil
}

// ValidateValue checks one answer against the field definition it belongs to.
func ValidateValue(field TemplateField, v Value) error {
	switch field.Type {
	case FieldText, FieldSignature:
		if v.Text == nil && v.Signature == nil {
			return Invalid(field.Key, "expected text")
		}
	case FieldNumber:
		if v.Number == nil {
			return Invalid(field.Key, "expected a number")
		}
	case FieldBool:
		if v.Bool == nil {
			return Invalid(field.Key, "expected true or false")
		}
	case FieldSelect:
		if v.Choice == nil {
			return Invalid(field.Key, "expected one of the listed options")
		}
		allowed := false
		for _, option := range field.Options {
			if option == *v.Choice {
				allowed = true
				break
			}
		}
		if !allowed {
			return Invalid(field.Key, fmt.Sprintf("%q is not one of the listed options", *v.Choice))
		}
	case FieldPhoto:
		if len(v.Photos) == 0 {
			return Invalid(field.Key, "expected at least one photo")
		}
	case FieldGeo:
		if v.Geo == nil {
			return Invalid(field.Key, "expected a location")
		}
		if v.Geo.Lat < -90 || v.Geo.Lat > 90 || v.Geo.Lon < -180 || v.Geo.Lon > 180 {
			return Invalid(field.Key, "location is out of range")
		}
	}
	return nil
}

// SetValue writes one answer and advances the field revision. It refuses to
// write to a submitted inspection: after submission the record is evidence.
func (i *Inspection) SetValue(field TemplateField, v Value, at time.Time) error {
	if i.Status != StatusDraft {
		return fmt.Errorf("%w: cannot edit a %s inspection", ErrClosed, i.Status)
	}
	if err := ValidateValue(field, v); err != nil {
		return err
	}
	if i.Values == nil {
		i.Values = map[string]Value{}
	}
	if i.FieldRev == nil {
		i.FieldRev = map[string]int64{}
	}
	i.Values[field.Key] = v
	i.FieldRev[field.Key]++
	i.Rev++
	i.UpdatedAt = at.UTC()
	return nil
}

// AttachPhoto adds a photo id to a photo field. Repeating the same photo id is
// a no-op, so a device retrying an upload cannot duplicate it.
func (i *Inspection) AttachPhoto(field TemplateField, photoID string, at time.Time) (bool, error) {
	if i.Status != StatusDraft {
		return false, fmt.Errorf("%w: cannot edit a %s inspection", ErrClosed, i.Status)
	}
	if field.Type != FieldPhoto {
		return false, Invalid(field.Key, "not a photo field")
	}
	if photoID == "" {
		return false, Invalid(field.Key, "photo id is required")
	}
	current := i.Values[field.Key]
	for _, existing := range current.Photos {
		if existing == photoID {
			return false, nil
		}
	}
	current.Photos = append(current.Photos, photoID)
	return true, i.SetValue(field, current, at)
}

// MissingRequired lists required fields with no answer, in template order.
func (i *Inspection) MissingRequired(t Template) []string {
	var missing []string
	for _, f := range t.Fields {
		if !f.Required {
			continue
		}
		v, ok := i.Values[f.Key]
		if !ok || v.Empty() {
			missing = append(missing, f.Key)
		}
	}
	return missing
}

// Submit closes the inspection. Every required field has to be answered first:
// a submission is the technician attesting the record is complete.
func (i *Inspection) Submit(t Template, at time.Time) error {
	if i.Status != StatusDraft {
		return fmt.Errorf("%w: already %s", ErrClosed, i.Status)
	}
	if missing := i.MissingRequired(t); len(missing) > 0 {
		return fmt.Errorf("%w: %v", ErrIncomplete, missing)
	}
	i.Status = StatusSubmitted
	submitted := at.UTC()
	i.SubmittedAt = &submitted
	i.Rev++
	i.UpdatedAt = submitted
	return nil
}

// Review records a supervisor's verdict on a submitted inspection.
func (i *Inspection) Review(reviewerID string, severity Severity, note string, at time.Time) error {
	if i.Status != StatusSubmitted {
		return fmt.Errorf("%w: cannot review a %s inspection", ErrClosed, i.Status)
	}
	if !severity.Valid() {
		return Invalid("severity", "unknown severity "+string(severity))
	}
	i.Status = StatusReviewed
	i.Severity = severity
	i.ReviewedBy = reviewerID
	reviewed := at.UTC()
	i.ReviewedAt = &reviewed
	i.Rev++
	i.UpdatedAt = reviewed
	return nil
}
