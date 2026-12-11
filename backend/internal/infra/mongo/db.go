// Package mongo is the MongoDB implementation of the application's store.
//
// The driver never leaks past this package: the application layer depends on
// the interfaces in internal/app, and the transport layer sees domain types.
package mongo

import (
	"context"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

// Collection names, in one place so the indexes and the code cannot drift.
const (
	CollUsers       = "users"
	CollSessions    = "sessions"
	CollTemplates   = "templates"
	CollSites       = "sites"
	CollInspections = "inspections"
	CollOperations  = "operations"
	CollPhotos      = "photos"
	CollCounters    = "counters"
	CollAudit       = "audit"
	CollSnapshots   = "report_snapshots"
)

// DB is a connected MongoDB database.
type DB struct {
	client   *mongo.Client
	database *mongo.Database
}

// Open connects and verifies the server answers. It does not migrate: MongoDB
// has no schema to migrate, only indexes to create.
func Open(ctx context.Context, uri, name string) (*DB, error) {
	client, err := mongo.Connect(options.Client().ApplyURI(uri).SetTimeout(10 * time.Second))
	if err != nil {
		return nil, fmt.Errorf("connect: %w", err)
	}
	if err := client.Ping(ctx, readpref.Primary()); err != nil {
		_ = client.Disconnect(context.WithoutCancel(ctx))
		return nil, fmt.Errorf("ping: %w", err)
	}
	return &DB{client: client, database: client.Database(name)}, nil
}

// Close disconnects.
func (db *DB) Close(ctx context.Context) error { return db.client.Disconnect(ctx) }

// Ping is what the readiness endpoint calls.
func (db *DB) Ping(ctx context.Context) error { return db.client.Ping(ctx, readpref.Primary()) }

// Store returns the store bound to the database. It is the concrete type so
// the binaries can hand it to the application as its store, its auth store and
// its reporter without three wrappers.
func (db *DB) Store() *Store { return &Store{db: db.database} }

// Collection exposes a collection for the reporting pipelines, which build
// aggregation pipelines rather than going through the store.
func (db *DB) Collection(name string) *mongo.Collection { return db.database.Collection(name) }

// EnsureIndexes creates the indexes the queries depend on. It is idempotent
// and runs at start-up, before the API takes traffic.
func (db *DB) EnsureIndexes(ctx context.Context) error {
	type index struct {
		collection string
		models     []mongo.IndexModel
	}
	unique := func(keys bson.D, name string) mongo.IndexModel {
		return mongo.IndexModel{Keys: keys, Options: options.Index().SetName(name).SetUnique(true)}
	}
	plain := func(keys bson.D, name string) mongo.IndexModel {
		return mongo.IndexModel{Keys: keys, Options: options.Index().SetName(name)}
	}

	indexes := []index{
		{CollUsers, []mongo.IndexModel{
			unique(bson.D{{Key: "email", Value: 1}}, "users_email_unique"),
		}},
		{CollSessions, []mongo.IndexModel{
			unique(bson.D{{Key: "token_hash", Value: 1}}, "sessions_token_unique"),
			plain(bson.D{{Key: "user_id", Value: 1}, {Key: "expires_at", Value: 1}}, "sessions_user"),
		}},
		{CollTemplates, []mongo.IndexModel{
			unique(bson.D{{Key: "key", Value: 1}, {Key: "version", Value: 1}}, "templates_key_version_unique"),
		}},
		{CollSites, []mongo.IndexModel{
			plain(bson.D{{Key: "customer", Value: 1}, {Key: "name", Value: 1}}, "sites_customer_name"),
		}},
		{CollInspections, []mongo.IndexModel{
			// The pull query: everything newer than the device's cursor.
			plain(bson.D{{Key: "sync_seq", Value: 1}}, "inspections_sync_seq"),
			plain(bson.D{{Key: "site_id", Value: 1}, {Key: "updated_at", Value: -1}}, "inspections_site"),
			plain(bson.D{{Key: "technician_id", Value: 1}, {Key: "status", Value: 1}}, "inspections_technician"),
			plain(bson.D{{Key: "status", Value: 1}, {Key: "submitted_at", Value: -1}}, "inspections_status"),
		}},
		{CollOperations, []mongo.IndexModel{
			// Idempotency: one row per device operation, forever.
			unique(bson.D{{Key: "inspection_id", Value: 1}, {Key: "op_id", Value: 1}}, "operations_idempotency"),
		}},
		{CollPhotos, []mongo.IndexModel{
			unique(bson.D{{Key: "sha256", Value: 1}}, "photos_sha_unique"),
			plain(bson.D{{Key: "inspection_id", Value: 1}}, "photos_inspection"),
		}},
		{CollSnapshots, []mongo.IndexModel{
			plain(bson.D{{Key: "generated_at", Value: -1}}, "snapshots_generated"),
		}},
		{CollAudit, []mongo.IndexModel{
			plain(bson.D{{Key: "subject_id", Value: 1}, {Key: "at", Value: 1}}, "audit_subject"),
		}},
	}

	for _, group := range indexes {
		if _, err := db.database.Collection(group.collection).Indexes().CreateMany(ctx, group.models); err != nil {
			return fmt.Errorf("create indexes on %s: %w", group.collection, err)
		}
	}
	return nil
}
