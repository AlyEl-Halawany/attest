package mongo

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/AlyEl-Halawany/attest/backend/internal/domain"
)

// CreateUser inserts a user. The unique email index turns a duplicate
// registration into a validation error rather than a second account.
func (s *Store) CreateUser(ctx context.Context, u *domain.User) error {
	if _, err := s.col(CollUsers).InsertOne(ctx, u); err != nil {
		if duplicateKey(err) {
			return domain.Invalid("email", "an account with this email already exists")
		}
		return fmt.Errorf("insert user: %w", err)
	}
	return nil
}

// CountUsers reports how many accounts exist, which decides whether the next
// registration bootstraps the first supervisor.
func (s *Store) CountUsers(ctx context.Context) (int64, error) {
	return s.col(CollUsers).CountDocuments(ctx, bson.M{})
}

// GetUser returns one user by id.
func (s *Store) GetUser(ctx context.Context, id uuid.UUID) (*domain.User, error) {
	var u domain.User
	if err := s.col(CollUsers).FindOne(ctx, bson.M{"_id": id}).Decode(&u); err != nil {
		return nil, notFound(err)
	}
	return &u, nil
}

// UserByEmail returns one user by normalised email.
func (s *Store) UserByEmail(ctx context.Context, email string) (*domain.User, error) {
	var u domain.User
	if err := s.col(CollUsers).FindOne(ctx, bson.M{"email": domain.NormaliseEmail(email)}).Decode(&u); err != nil {
		return nil, notFound(err)
	}
	return &u, nil
}

// CreateSession stores a refresh token hash.
func (s *Store) CreateSession(ctx context.Context, session *domain.Session) error {
	if _, err := s.col(CollSessions).InsertOne(ctx, session); err != nil {
		return fmt.Errorf("insert session: %w", err)
	}
	return nil
}

// SessionByHash looks a refresh token up by its hash.
func (s *Store) SessionByHash(ctx context.Context, hash string) (*domain.Session, error) {
	var session domain.Session
	if err := s.col(CollSessions).FindOne(ctx, bson.M{"token_hash": hash}).Decode(&session); err != nil {
		return nil, notFound(err)
	}
	return &session, nil
}

// RevokeSession marks a session unusable. Revoking twice is a no-op.
func (s *Store) RevokeSession(ctx context.Context, id uuid.UUID, at time.Time) error {
	_, err := s.col(CollSessions).UpdateOne(ctx,
		bson.M{"_id": id, "revoked_at": bson.M{"$exists": false}},
		bson.M{"$set": bson.M{"revoked_at": at.UTC()}})
	if err != nil {
		return fmt.Errorf("revoke session: %w", err)
	}
	return nil
}
