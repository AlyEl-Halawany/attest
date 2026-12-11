// Package token issues and verifies the HS256 access tokens the API accepts.
package token

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

// ErrInvalid is returned for any token that does not verify.
var ErrInvalid = errors.New("invalid token")

// Claims is what an access token carries.
type Claims struct {
	Subject   uuid.UUID `json:"sub"`
	IssuedAt  int64     `json:"iat"`
	ExpiresAt int64     `json:"exp"`
}

type header struct {
	Alg string `json:"alg"`
	Typ string `json:"typ"`
}

// Issuer signs and verifies tokens with one secret.
type Issuer struct {
	secret []byte
	ttl    time.Duration
	now    func() time.Time
}

// NewIssuer builds an issuer. The TTL is how long an access token lives.
func NewIssuer(secret []byte, ttl time.Duration, now func() time.Time) *Issuer {
	if now == nil {
		now = time.Now
	}
	return &Issuer{secret: secret, ttl: ttl, now: now}
}

// Issue signs a token for a user.
func (i *Issuer) Issue(userID uuid.UUID) (string, time.Time, error) {
	issuedAt := i.now().UTC()
	expiresAt := issuedAt.Add(i.ttl)
	claims := Claims{Subject: userID, IssuedAt: issuedAt.Unix(), ExpiresAt: expiresAt.Unix()}

	headerJSON, err := json.Marshal(header{Alg: "HS256", Typ: "JWT"})
	if err != nil {
		return "", time.Time{}, err
	}
	claimsJSON, err := json.Marshal(claims)
	if err != nil {
		return "", time.Time{}, err
	}
	signingInput := encode(headerJSON) + "." + encode(claimsJSON)

	mac := hmac.New(sha256.New, i.secret)
	mac.Write([]byte(signingInput))
	return signingInput + "." + encode(mac.Sum(nil)), expiresAt, nil
}

// Verify checks the signature, the algorithm and the expiry.
func (i *Issuer) Verify(raw string) (Claims, error) {
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return Claims{}, ErrInvalid
	}

	headerJSON, err := decode(parts[0])
	if err != nil {
		return Claims{}, ErrInvalid
	}
	var h header
	if err := json.Unmarshal(headerJSON, &h); err != nil || h.Alg != "HS256" {
		// Refusing any other algorithm is what stops the "alg": "none" trick.
		return Claims{}, ErrInvalid
	}

	mac := hmac.New(sha256.New, i.secret)
	mac.Write([]byte(parts[0] + "." + parts[1]))
	signature, err := decode(parts[2])
	if err != nil || !hmac.Equal(signature, mac.Sum(nil)) {
		return Claims{}, ErrInvalid
	}

	claimsJSON, err := decode(parts[1])
	if err != nil {
		return Claims{}, ErrInvalid
	}
	var claims Claims
	if err := json.Unmarshal(claimsJSON, &claims); err != nil {
		return Claims{}, ErrInvalid
	}
	if claims.Subject == uuid.Nil {
		return Claims{}, ErrInvalid
	}
	if i.now().UTC().Unix() >= claims.ExpiresAt {
		return Claims{}, fmt.Errorf("%w: expired", ErrInvalid)
	}
	return claims, nil
}

func encode(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func decode(s string) ([]byte, error) { return base64.RawURLEncoding.DecodeString(s) }
