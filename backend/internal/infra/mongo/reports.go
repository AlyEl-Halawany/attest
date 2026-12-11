package mongo

import (
	"context"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/AlyEl-Halawany/attest/backend/internal/app"
)

// SiteCompliance builds the compliance report in one aggregation pipeline.
//
// The counting happens in the database, next to the data, for the same reason
// a SQL report would be a GROUP BY: pulling every inspection into the API to
// count it is the thing that stops working when a customer has a year of
// records.
func (s *Store) SiteCompliance(ctx context.Context, since time.Time) ([]app.SiteCompliance, error) {
	match := bson.M{}
	if !since.IsZero() {
		match["started_at"] = bson.M{"$gte": since}
	}

	pipeline := bson.A{
		bson.M{"$match": match},
		bson.M{"$lookup": bson.M{
			"from":         CollSites,
			"localField":   "site_id",
			"foreignField": "_id",
			"as":           "site",
		}},
		bson.M{"$unwind": bson.M{"path": "$site", "preserveNullAndEmptyArrays": true}},
		bson.M{"$group": bson.M{
			"_id":         "$site_id",
			"site_name":   bson.M{"$first": "$site.name"},
			"customer":    bson.M{"$first": "$site.customer"},
			"inspections": bson.M{"$sum": 1},
			"submitted": bson.M{"$sum": bson.M{"$cond": bson.A{
				bson.M{"$in": bson.A{"$status", bson.A{"submitted", "reviewed"}}}, 1, 0,
			}}},
			"reviewed": bson.M{"$sum": bson.M{"$cond": bson.A{
				bson.M{"$eq": bson.A{"$status", "reviewed"}}, 1, 0,
			}}},
			"open_conflicts": bson.M{"$sum": bson.M{"$size": bson.M{"$ifNull": bson.A{"$conflicts", bson.A{}}}}},
			"major": bson.M{"$sum": bson.M{"$cond": bson.A{
				bson.M{"$eq": bson.A{"$severity", "major"}}, 1, 0,
			}}},
			"critical": bson.M{"$sum": bson.M{"$cond": bson.A{
				bson.M{"$eq": bson.A{"$severity", "critical"}}, 1, 0,
			}}},
			"last_captured": bson.M{"$max": "$started_at"},
		}},
		bson.M{"$project": bson.M{
			"_id":            0,
			"site_id":        "$_id",
			"site_name":      1,
			"customer":       1,
			"inspections":    1,
			"submitted":      1,
			"reviewed":       1,
			"open_conflicts": 1,
			"major":          1,
			"critical":       1,
			"last_captured":  1,
		}},
		bson.M{"$sort": bson.M{"critical": -1, "major": -1, "inspections": -1}},
	}

	cursor, err := s.col(CollInspections).Aggregate(ctx, pipeline)
	if err != nil {
		return nil, fmt.Errorf("site compliance pipeline: %w", err)
	}
	var rows []app.SiteCompliance
	if err := cursor.All(ctx, &rows); err != nil {
		return nil, fmt.Errorf("decode site compliance: %w", err)
	}
	return rows, nil
}

var _ app.Reporter = (*Store)(nil)
