package domain

import "time"

// Site is a place that gets inspected: a building, a plant room, a warehouse.
// Sites carry their own form template because a hospital's extinguisher check
// and a warehouse's are not the same form.
type Site struct {
	ID          string    `bson:"_id" json:"id"`
	Name        string    `bson:"name" json:"name"`
	Customer    string    `bson:"customer" json:"customer"`
	Address     string    `bson:"address" json:"address"`
	Location    *GeoPoint `bson:"location,omitempty" json:"location,omitempty"`
	TimeZone    string    `bson:"time_zone" json:"time_zone"`
	TemplateKey string    `bson:"template_key" json:"template_key"`
	Active      bool      `bson:"active" json:"active"`
	CreatedAt   time.Time `bson:"created_at" json:"created_at"`
}

// Validate checks a site can be stored.
func (s Site) Validate() error {
	if s.Name == "" {
		return Invalid("name", "site name is required")
	}
	if s.TemplateKey == "" {
		return Invalid("template_key", "a site needs a form template")
	}
	return nil
}

// Photo is one image captured on site. The bytes live in a blob store keyed by
// their SHA-256, so the same photo uploaded twice from two devices is stored
// once.
type Photo struct {
	ID           string    `bson:"_id" json:"id"`
	InspectionID string    `bson:"inspection_id" json:"inspection_id"`
	FieldKey     string    `bson:"field_key" json:"field_key"`
	SHA256       string    `bson:"sha256" json:"sha256"`
	ContentType  string    `bson:"content_type" json:"content_type"`
	Size         int64     `bson:"size" json:"size"`
	Geo          *GeoPoint `bson:"geo,omitempty" json:"geo,omitempty"`
	CapturedAt   time.Time `bson:"captured_at" json:"captured_at"`
	UploadedAt   time.Time `bson:"uploaded_at" json:"uploaded_at"`
	UploadedBy   string    `bson:"uploaded_by" json:"uploaded_by"`
}
