package domain

import "fmt"

// FieldType is the shape of one answer on a form.
type FieldType string

const (
	FieldText      FieldType = "text"
	FieldNumber    FieldType = "number"
	FieldBool      FieldType = "bool"
	FieldSelect    FieldType = "select"
	FieldPhoto     FieldType = "photo"
	FieldSignature FieldType = "signature"
	FieldGeo       FieldType = "geo"
)

func (t FieldType) Valid() bool {
	switch t {
	case FieldText, FieldNumber, FieldBool, FieldSelect, FieldPhoto, FieldSignature, FieldGeo:
		return true
	}
	return false
}

// TemplateField is one question on a form. Forms differ per site and per
// equipment kind, which is the reason the inspection is stored as a document:
// a table would need a column per question and a migration per site.
type TemplateField struct {
	Key      string    `bson:"key" json:"key"`
	Label    string    `bson:"label" json:"label"`
	Type     FieldType `bson:"type" json:"type"`
	Required bool      `bson:"required" json:"required"`
	Options  []string  `bson:"options,omitempty" json:"options,omitempty"`
	// Help is shown under the label on the device, which is where the
	// technician reads it: there is no signal on site.
	Help string `bson:"help,omitempty" json:"help,omitempty"`
}

// Template is one version of a form. Published versions are immutable: a site
// that changes its form gets version n+1, and inspections already captured
// keep pointing at the version they were filled against.
type Template struct {
	Key      string          `bson:"key" json:"key"`
	Version  int             `bson:"version" json:"version"`
	Title    string          `bson:"title" json:"title"`
	Fields   []TemplateField `bson:"fields" json:"fields"`
	Checksum string          `bson:"checksum" json:"checksum"`
}

// TemplateRef pins an inspection to the exact form version it was filled
// against.
type TemplateRef struct {
	Key     string `bson:"key" json:"key"`
	Version int    `bson:"version" json:"version"`
}

// Validate checks the template is internally consistent. It runs when a
// template version is published, not on every inspection.
func (t Template) Validate() error {
	if t.Key == "" {
		return Invalid("key", "template key is required")
	}
	if t.Version < 1 {
		return Invalid("version", "template version starts at 1")
	}
	if len(t.Fields) == 0 {
		return Invalid("fields", "a template needs at least one field")
	}
	seen := make(map[string]bool, len(t.Fields))
	for i, f := range t.Fields {
		if f.Key == "" {
			return Invalid(fmt.Sprintf("fields[%d].key", i), "field key is required")
		}
		if seen[f.Key] {
			return Invalid(fmt.Sprintf("fields[%d].key", i), "duplicate field key "+f.Key)
		}
		seen[f.Key] = true
		if !f.Type.Valid() {
			return Invalid(fmt.Sprintf("fields[%d].type", i), "unknown field type "+string(f.Type))
		}
		if f.Type == FieldSelect && len(f.Options) == 0 {
			return Invalid(fmt.Sprintf("fields[%d].options", i), "a select field needs options")
		}
	}
	return nil
}

// Field returns the field with this key.
func (t Template) Field(key string) (TemplateField, bool) {
	for _, f := range t.Fields {
		if f.Key == key {
			return f, true
		}
	}
	return TemplateField{}, false
}
