package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/AlyEl-Halawany/attest/backend/internal/domain"
	"github.com/AlyEl-Halawany/attest/backend/internal/token"
	"github.com/google/uuid"
	"golang.org/x/crypto/argon2"
)

// AuthStore is the part of the store authentication needs.
type AuthStore interface {
	CreateUser(ctx context.Context, u *domain.User) error
	CountUsers(ctx context.Context) (int64, error)
	GetUser(ctx context.Context, id uuid.UUID) (*domain.User, error)
	UserByEmail(ctx context.Context, email string) (*domain.User, error)
	CreateSession(ctx context.Context, s *domain.Session) error
	SessionByHash(ctx context.Context, hash string) (*domain.Session, error)
	RevokeSession(ctx context.Context, id uuid.UUID, at time.Time) error
}

// AuthService issues sessions and tokens.
type AuthService struct {
	store      AuthStore
	tokens     *token.Issuer
	clock      Clock
	accessTTL  time.Duration
	refreshTTL time.Duration
}

// NewAuthService wires the service.
func NewAuthService(store AuthStore, tokens *token.Issuer, clock Clock, accessTTL, refreshTTL time.Duration) *AuthService {
	return &AuthService{store: store, tokens: tokens, clock: clock, accessTTL: accessTTL, refreshTTL: refreshTTL}
}

// Session is what a successful sign-in or refresh returns.
type Session struct {
	User             domain.User
	AccessToken      string
	AccessExpiresAt  time.Time
	RefreshToken     string
	RefreshExpiresAt time.Time
}

// Register creates a user and signs them in.
func (s *AuthService) Register(ctx context.Context, email, displayName, password string, role domain.Role) (*Session, error) {
	email = domain.NormaliseEmail(email)
	if err := checkPassword(password); err != nil {
		return nil, err
	}
	// The first account has to be able to do something, so it is a
	// supervisor. Everyone after that starts as a technician and is promoted
	// by a supervisor.
	if role == "" {
		role = domain.RoleTechnician
		count, err := s.store.CountUsers(ctx)
		if err != nil {
			return nil, err
		}
		if count == 0 {
			role = domain.RoleSupervisor
		}
	}

	user := &domain.User{
		ID:          uuid.New(),
		Email:       email,
		DisplayName: strings.TrimSpace(displayName),
		Role:        role,
		Active:      true,
		CreatedAt:   s.clock.Now().UTC(),
	}
	if err := user.Validate(); err != nil {
		return nil, err
	}

	hash, err := HashPassword(password)
	if err != nil {
		return nil, err
	}
	user.PasswordHash = hash

	if err := s.store.CreateUser(ctx, user); err != nil {
		return nil, err
	}
	return s.issue(ctx, user)
}

// Login checks the password and issues a session.
func (s *AuthService) Login(ctx context.Context, email, password string) (*Session, error) {
	user, err := s.store.UserByEmail(ctx, domain.NormaliseEmail(email))
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			// The same answer for an unknown address and a wrong password, so
			// the endpoint cannot be used to discover who has an account.
			return nil, domain.ErrForbidden
		}
		return nil, err
	}
	if !user.Active || !VerifyPassword(user.PasswordHash, password) {
		return nil, domain.ErrForbidden
	}
	return s.issue(ctx, user)
}

// Refresh exchanges a refresh token for a new session, revoking the old one so
// a stolen token cannot be replayed alongside the real one.
func (s *AuthService) Refresh(ctx context.Context, refreshToken string) (*Session, error) {
	hash := HashRefreshToken(refreshToken)
	session, err := s.store.SessionByHash(ctx, hash)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrForbidden
		}
		return nil, err
	}
	now := s.clock.Now().UTC()
	if !session.Active(now) {
		return nil, domain.ErrForbidden
	}
	user, err := s.store.GetUser(ctx, session.UserID)
	if err != nil {
		return nil, err
	}
	if !user.Active {
		return nil, domain.ErrForbidden
	}
	if err := s.store.RevokeSession(ctx, session.ID, now); err != nil {
		return nil, err
	}
	return s.issue(ctx, user)
}

// Logout revokes a refresh token.
func (s *AuthService) Logout(ctx context.Context, refreshToken string) error {
	session, err := s.store.SessionByHash(ctx, HashRefreshToken(refreshToken))
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil
		}
		return err
	}
	return s.store.RevokeSession(ctx, session.ID, s.clock.Now().UTC())
}

// VerifyAccessToken returns the user id behind an access token.
func (s *AuthService) VerifyAccessToken(raw string) (uuid.UUID, error) {
	claims, err := s.tokens.Verify(raw)
	if err != nil {
		return uuid.Nil, err
	}
	return claims.Subject, nil
}

// User returns one user.
func (s *AuthService) User(ctx context.Context, id uuid.UUID) (*domain.User, error) {
	return s.store.GetUser(ctx, id)
}

func (s *AuthService) issue(ctx context.Context, user *domain.User) (*Session, error) {
	access, accessExpiry, err := s.tokens.Issue(user.ID)
	if err != nil {
		return nil, err
	}

	refresh, err := newRefreshToken()
	if err != nil {
		return nil, err
	}
	now := s.clock.Now().UTC()
	session := &domain.Session{
		ID:        uuid.New(),
		UserID:    user.ID,
		TokenHash: HashRefreshToken(refresh),
		ExpiresAt: now.Add(s.refreshTTL),
		CreatedAt: now,
	}
	if err := s.store.CreateSession(ctx, session); err != nil {
		return nil, err
	}

	return &Session{
		User:             *user,
		AccessToken:      access,
		AccessExpiresAt:  accessExpiry,
		RefreshToken:     refresh,
		RefreshExpiresAt: session.ExpiresAt,
	}, nil
}

func newRefreshToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("refresh token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// HashRefreshToken is how refresh tokens are stored: a database leak must not
// hand out sessions.
func HashRefreshToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// Password hashing parameters. argon2id with 64 MiB is the OWASP baseline.
const (
	argonMemoryKiB  = 64 * 1024
	argonIterations = 3
	argonThreads    = 2
	argonKeyLength  = 32
	argonSaltLength = 16
)

// HashPassword returns an encoded argon2id hash.
func HashPassword(password string) (string, error) {
	if err := checkPassword(password); err != nil {
		return "", err
	}
	salt := make([]byte, argonSaltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("salt: %w", err)
	}
	key := argon2.IDKey([]byte(password), salt, argonIterations, argonMemoryKiB, argonThreads, argonKeyLength)
	return fmt.Sprintf("argon2id$%d$%d$%d$%s$%s",
		argonMemoryKiB, argonIterations, argonThreads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key)), nil
}

// VerifyPassword compares a password with a stored hash in constant time.
func VerifyPassword(encoded, password string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "argon2id" {
		return false
	}
	var memory, iterations uint32
	var threads uint8
	if _, err := fmt.Sscanf(parts[1], "%d", &memory); err != nil {
		return false
	}
	if _, err := fmt.Sscanf(parts[2], "%d", &iterations); err != nil {
		return false
	}
	if _, err := fmt.Sscanf(parts[3], "%d", &threads); err != nil {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false
	}
	got := argon2.IDKey([]byte(password), salt, iterations, memory, threads, uint32(len(want)))
	return subtleConstantTimeEqual(got, want)
}

func subtleConstantTimeEqual(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	var diff byte
	for i := range a {
		diff |= a[i] ^ b[i]
	}
	return diff == 0
}

func checkPassword(password string) error {
	if len(password) < 12 {
		return domain.Invalid("password", "password must be at least 12 characters")
	}
	if len(password) > 256 {
		return domain.Invalid("password", "password must be 256 characters or fewer")
	}
	return nil
}
