// Package mongotest gives integration tests a throwaway MongoDB database.
//
// It talks to the server named by ATTEST_TEST_MONGO_URI and skips when that is
// unset, so `go test ./...` works without a database. Each test gets its own
// database, dropped when the test ends.
package mongotest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	attestmongo "github.com/AlyEl-Halawany/attest/backend/internal/infra/mongo"
)

// EnvMongoURI names the environment variable holding the test server's URI.
const EnvMongoURI = "ATTEST_TEST_MONGO_URI"

// Setup returns a connected, indexed database that is dropped afterwards.
func Setup(t *testing.T) *attestmongo.DB {
	t.Helper()

	uri := os.Getenv(EnvMongoURI)
	if uri == "" {
		t.Skipf("%s is not set; skipping integration test", EnvMongoURI)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	// A single-node replica set that has not been initiated yet reports itself
	// as a ghost member, and a normal connection refuses to select it. Talking
	// to it directly is what lets the first test initiate the set.
	client, err := mongo.Connect(options.Client().ApplyURI(uri).SetDirect(true))
	if err != nil {
		t.Fatalf("connect to test server: %v", err)
	}
	if err := client.Ping(ctx, nil); err != nil {
		t.Fatalf("ping test server: %v", err)
	}
	ensureReplicaSet(t, ctx, client)
	if err := client.Disconnect(ctx); err != nil {
		t.Fatalf("disconnect: %v", err)
	}

	name := "attest_test_" + randomSuffix(t)
	db, err := attestmongo.Open(ctx, uri, name)
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	if err := db.EnsureIndexes(ctx); err != nil {
		t.Fatalf("create indexes: %v", err)
	}

	t.Cleanup(func() {
		dropCtx, dropCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer dropCancel()
		dropClient, err := mongo.Connect(options.Client().ApplyURI(uri).SetDirect(true))
		if err == nil {
			_ = dropClient.Database(name).Drop(dropCtx)
			_ = dropClient.Disconnect(dropCtx)
		}
		_ = db.Close(dropCtx)
	})

	return db
}

// ensureReplicaSet initiates a single-node replica set when the server has
// none. Transactions need one, and a developer running mongod by hand will not
// have configured it.
func ensureReplicaSet(t *testing.T, ctx context.Context, client *mongo.Client) {
	t.Helper()

	admin := client.Database("admin")
	var hello bson.M
	if err := admin.RunCommand(ctx, bson.D{{Key: "hello", Value: 1}}).Decode(&hello); err != nil {
		t.Fatalf("hello: %v", err)
	}
	if _, ok := hello["setName"]; ok {
		return
	}

	cmd := bson.D{{Key: "replSetInitiate", Value: bson.M{
		"_id":     "rs0",
		"members": bson.A{bson.M{"_id": 0, "host": "127.0.0.1:27018"}},
	}}}
	if err := admin.RunCommand(ctx, cmd).Err(); err != nil {
		// 23 is AlreadyInitialized: a concurrent test won the race, or the
		// developer set the replica set up by hand. Neither is a failure.
		var cmdErr mongo.CommandError
		if !errors.As(err, &cmdErr) || cmdErr.Code != 23 {
			t.Fatalf("replSetInitiate: %v", err)
		}
	}

	deadline := time.Now().Add(45 * time.Second)
	for time.Now().Before(deadline) {
		var status bson.M
		if err := admin.RunCommand(ctx, bson.D{{Key: "hello", Value: 1}}).Decode(&status); err == nil {
			if primary, _ := status["isWritablePrimary"].(bool); primary {
				return
			}
		}
		time.Sleep(500 * time.Millisecond)
	}
	t.Fatalf("replica set did not elect a primary within 45s")
}

func randomSuffix(t *testing.T) string {
	t.Helper()
	buf := make([]byte, 6)
	if _, err := rand.Read(buf); err != nil {
		t.Fatalf("random suffix: %v", err)
	}
	return fmt.Sprintf("%d_%s", time.Now().UnixNano(), hex.EncodeToString(buf))
}
