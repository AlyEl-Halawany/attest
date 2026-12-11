package domain

import (
	"strings"
	"time"

	"github.com/google/uuid"
)

// Role decides what a person may do. Technicians capture inspections;
// supervisors review them and read the reports.
type Role string

const (
	RoleTechnician Role = "technician"
	RoleSupervisor Role = "supervisor"
)

func (r Role) Valid() bool { return r == RoleTechnician || r == RoleSupervisor }

// User is a person with access to the system.
type User struct {
	ID           uuid.UUID `bson:"_id" json:"id"`
	Email        string    `bson:"email" json:"email"`
	DisplayName  string    `bson:"display_name" json:"display_name"`
	PasswordHash string    `bson:"password_hash" json:"-"`
	Role         Role      `bson:"role" json:"role"`
	Active       bool      `bson:"active" json:"active"`
	CreatedAt    time.Time `bson:"created_at" json:"created_at"`
}

// NormaliseEmail lowercases and trims an address so one person cannot register
// twice with different capitalisation.
func NormaliseEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// Validate checks the parts of a user the API accepts.
func (u User) Validate() error {
	if !strings.Contains(u.Email, "@") || len(u.Email) < 5 {
		return Invalid("email", "a valid email address is required")
	}
	if u.Email != NormaliseEmail(u.Email) {
		return Invalid("email", "email must be lower case")
	}
	if strings.TrimSpace(u.DisplayName) == "" {
		return Invalid("display_name", "display_name is required")
	}
	if !u.Role.Valid() {
		return Invalid("role", "unknown role "+string(u.Role))
	}
	return nil
}

// Session is one refresh token, stored hashed. The plaintext token only ever
// exists in the response that issued it.
type Session struct {
	ID        uuid.UUID  `bson:"_id" json:"id"`
	UserID    uuid.UUID  `bson:"user_id" json:"user_id"`
	TokenHash string     `bson:"token_hash" json:"-"`
	ExpiresAt time.Time  `bson:"expires_at" json:"expires_at"`
	CreatedAt time.Time  `bson:"created_at" json:"created_at"`
	RevokedAt *time.Time `bson:"revoked_at,omitempty" json:"revoked_at,omitempty"`
}

// Active reports whether the session can still be exchanged for a token.
func (s Session) Active(now time.Time) bool {
	return s.RevokedAt == nil && now.Before(s.ExpiresAt)
}
