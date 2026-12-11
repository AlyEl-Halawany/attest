package mongo

import (
	"context"
	"fmt"

	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/AlyEl-Halawany/attest/backend/internal/app"
)

// InTx runs fn inside one MongoDB transaction and returns its error unchanged.
//
// Transactions need a replica set, including in development: the local server
// runs as a single-node replica set for exactly this reason. Without them the
// revision guard in SaveInspection would still be atomic on its own, but the
// inspection write and its operation-log rows would not commit together, and a
// crash between them would leave a device unable to clear its outbox.
func (db *DB) InTx(ctx context.Context, fn func(ctx context.Context, s app.Store) error) error {
	session, err := db.client.StartSession()
	if err != nil {
		return fmt.Errorf("start session: %w", err)
	}
	defer session.EndSession(context.WithoutCancel(ctx))

	_, err = session.WithTransaction(ctx, func(txCtx context.Context) (any, error) {
		return nil, fn(txCtx, db.Store())
	})
	if err != nil {
		return err
	}
	return nil
}

var _ app.Transactor = (*DB)(nil)

// duplicateKey reports whether err is a unique-index violation, which for the
// operation log means "this operation was already recorded".
func duplicateKey(err error) bool {
	return mongo.IsDuplicateKeyError(err)
}
