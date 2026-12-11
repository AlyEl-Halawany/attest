package app

import (
	"context"
	"time"
)

// SiteCompliance is one row of the compliance report: how many inspections a
// site has, how many are submitted or reviewed, and how many findings were
// raised by severity.
type SiteCompliance struct {
	SiteID        string     `json:"site_id" bson:"site_id"`
	SiteName      string     `json:"site_name" bson:"site_name"`
	Customer      string     `json:"customer" bson:"customer"`
	Inspections   int        `json:"inspections" bson:"inspections"`
	Submitted     int        `json:"submitted" bson:"submitted"`
	Reviewed      int        `json:"reviewed" bson:"reviewed"`
	OpenConflicts int        `json:"open_conflicts" bson:"open_conflicts"`
	Major         int        `json:"major" bson:"major"`
	Critical      int        `json:"critical" bson:"critical"`
	LastCaptured  *time.Time `json:"last_captured" bson:"last_captured"`
}

// Reporter is the read model the reporting endpoints use. The aggregation runs
// in the database, not in Go: shipping every inspection into the process to
// count it would not survive a real customer's data.
type Reporter interface {
	SiteCompliance(ctx context.Context, since time.Time) ([]SiteCompliance, error)
}

// ReportService answers reporting questions.
type ReportService struct {
	reporter Reporter
	clock    Clock
}

// NewReportService wires the service.
func NewReportService(reporter Reporter, clock Clock) *ReportService {
	return &ReportService{reporter: reporter, clock: clock}
}

// SiteCompliance returns one row per site for inspections captured since the
// given time. A zero time means everything.
func (s *ReportService) SiteCompliance(ctx context.Context, since time.Time) ([]SiteCompliance, error) {
	if since.IsZero() {
		since = time.Time{}
	}
	return s.reporter.SiteCompliance(ctx, since)
}
