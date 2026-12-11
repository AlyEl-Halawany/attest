package domain

import (
	"fmt"
	"time"
)

// OpKind is the kind of change a device reports. Devices never send a whole
// document: they send the operations they performed while offline, and the
// server folds them into the inspection. That is what makes a sync repeatable
// and what keeps both sides of a conflict.
type OpKind string

const (
	OpStart    OpKind = "inspection.started"
	OpSetValue OpKind = "value.set"
	OpAddPhoto OpKind = "photo.attached"
	OpSubmit   OpKind = "inspection.submitted"
	OpReview   OpKind = "inspection.reviewed"
)

func (k OpKind) Valid() bool {
	switch k {
	case OpStart, OpSetValue, OpAddPhoto, OpSubmit, OpReview:
		return true
	}
	return false
}

// Operation is one unit of offline work, as the device recorded it.
//
// ID is generated on the device and is the idempotency key: a device that
// loses the response to a push retries the same operations, and the server
// recognises them rather than applying them twice. BaseFieldRev is the field
// revision the device had when it made the change; the server compares it with
// its own to detect that another device got there first.
type Operation struct {
	ID           string   `bson:"op_id" json:"op_id"`
	InspectionID string   `bson:"inspection_id" json:"inspection_id"`
	Kind         OpKind   `bson:"kind" json:"kind"`
	ClientID     string   `bson:"client_id" json:"client_id"`
	ClientSeq    int64    `bson:"client_seq" json:"client_seq"`
	FieldKey     string   `bson:"field_key,omitempty" json:"field_key,omitempty"`
	BaseFieldRev int64    `bson:"base_field_rev,omitempty" json:"base_field_rev,omitempty"`
	Value        *Value   `bson:"value,omitempty" json:"value,omitempty"`
	PhotoID      string   `bson:"photo_id,omitempty" json:"photo_id,omitempty"`
	Severity     Severity `bson:"severity,omitempty" json:"severity,omitempty"`
	// Start carries what the device needs to create the inspection while it
	// has no signal: which site, which form version, and where it was.
	Start *StartPayload `bson:"start,omitempty" json:"start,omitempty"`
	Note  string        `bson:"note,omitempty" json:"note,omitempty"`
	// ReviewerID is the authenticated account that made a review, filled in by
	// the API rather than trusted from the device: a device id is not a person.
	ReviewerID string    `bson:"reviewer_id,omitempty" json:"-"`
	OccurredAt time.Time `bson:"occurred_at" json:"occurred_at"`
}

// StartPayload is the first operation's content: an inspection begun offline.
type StartPayload struct {
	SiteID          string    `bson:"site_id" json:"site_id"`
	AssetID         string    `bson:"asset_id,omitempty" json:"asset_id,omitempty"`
	TemplateKey     string    `bson:"template_key" json:"template_key"`
	TemplateVersion int       `bson:"template_version" json:"template_version"`
	Location        *GeoPoint `bson:"location,omitempty" json:"location,omitempty"`
}

// Validate checks the operation is well formed before it reaches a document.
func (o Operation) Validate() error {
	if o.ID == "" {
		return Invalid("op_id", "every operation needs an id")
	}
	if o.InspectionID == "" {
		return Invalid("inspection_id", "inspection_id is required")
	}
	if o.ClientID == "" {
		return Invalid("client_id", "client_id is required")
	}
	if !o.Kind.Valid() {
		return Invalid("kind", "unknown operation kind "+string(o.Kind))
	}
	switch o.Kind {
	case OpStart:
		if o.Start == nil {
			return Invalid("start", "inspection.started needs the site and the template version")
		}
		if o.Start.SiteID == "" {
			return Invalid("start.site_id", "site_id is required")
		}
		if o.Start.TemplateKey == "" || o.Start.TemplateVersion < 1 {
			return Invalid("start.template", "template key and version are required")
		}
	case OpSetValue:
		if o.FieldKey == "" {
			return Invalid("field_key", "value.set needs a field_key")
		}
		if o.Value == nil {
			return Invalid("value", "value.set needs a value")
		}
	case OpAddPhoto:
		if o.FieldKey == "" || o.PhotoID == "" {
			return Invalid("field_key", "photo.attached needs a field_key and a photo_id")
		}
	case OpReview:
		if !o.Severity.Valid() {
			return Invalid("severity", "review needs a severity")
		}
	}
	return nil
}

// AppliedOp is what the server did with one operation. It is returned to the
// device so the device can clear its outbox with certainty rather than hope.
type AppliedOp struct {
	ID           string `bson:"op_id" json:"op_id"`
	InspectionID string `bson:"inspection_id" json:"inspection_id"`
	Kind         OpKind `bson:"kind" json:"kind"`
	// Applied is false when the operation was a duplicate or a no-op.
	Applied  bool      `bson:"applied" json:"applied"`
	Conflict *Conflict `bson:"conflict,omitempty" json:"conflict,omitempty"`
	Rev      int64     `bson:"rev" json:"rev"`
	// Error is set when the server refused this operation; the rest of the
	// batch still applies.
	Error string    `bson:"error,omitempty" json:"error,omitempty"`
	At    time.Time `bson:"at" json:"at"`
}

// Apply folds one operation into the inspection. The template is the version
// the inspection was started against.
//
// The conflict rule is deliberate and documented in ADR 0003: when a device
// writes a field from a revision older than the current one, the server keeps
// the newer value as the winner, records both values in a Conflict, and keeps
// the losing operation in the log. Nothing is silently dropped, and the
// reviewer sees exactly what was overwritten.
func (i *Inspection) Apply(op Operation, t Template, at time.Time) (AppliedOp, error) {
	result := AppliedOp{ID: op.ID, InspectionID: i.ID, Kind: op.Kind, Rev: i.Rev, At: at.UTC()}

	switch op.Kind {
	case OpStart:
		// Starting is the act of creating the document; a repeat is a no-op.
		result.Applied = false
		return result, nil

	case OpSetValue:
		field, ok := t.Field(op.FieldKey)
		if !ok {
			return result, Invalid("field_key", fmt.Sprintf("template %s v%d has no field %q", t.Key, t.Version, op.FieldKey))
		}
		current := i.FieldRev[op.FieldKey]
		if op.BaseFieldRev < current {
			// Someone else wrote this field since the device last saw it.
			conflict := Conflict{
				FieldKey:     op.FieldKey,
				LosingValue:  i.Values[op.FieldKey],
				WinningValue: *op.Value,
				LosingOpID:   op.ID,
				ClientID:     op.ClientID,
				DetectedAt:   at.UTC(),
				Resolution:   "last writer wins; the losing value is kept in the operation log",
			}
			if err := i.SetValue(field, *op.Value, at); err != nil {
				return result, err
			}
			conflict.WinningValue = i.Values[op.FieldKey]
			i.Conflicts = append(i.Conflicts, conflict)
			result.Applied = true
			result.Conflict = &conflict
			result.Rev = i.Rev
			return result, nil
		}
		if err := i.SetValue(field, *op.Value, at); err != nil {
			return result, err
		}
		result.Applied = true
		result.Rev = i.Rev
		return result, nil

	case OpAddPhoto:
		field, ok := t.Field(op.FieldKey)
		if !ok {
			return result, Invalid("field_key", fmt.Sprintf("template %s v%d has no field %q", t.Key, t.Version, op.FieldKey))
		}
		added, err := i.AttachPhoto(field, op.PhotoID, at)
		if err != nil {
			return result, err
		}
		result.Applied = added
		result.Rev = i.Rev
		return result, nil

	case OpSubmit:
		if err := i.Submit(t, at); err != nil {
			return result, err
		}
		result.Applied = true
		result.Rev = i.Rev
		return result, nil

	case OpReview:
		if op.ReviewerID == "" {
			return result, Invalid("reviewer", "a review needs an authenticated reviewer")
		}
		if err := i.Review(op.ReviewerID, op.Severity, op.Note, at); err != nil {
			return result, err
		}
		result.Applied = true
		result.Rev = i.Rev
		return result, nil
	}

	return result, Invalid("kind", "unhandled operation kind")
}
