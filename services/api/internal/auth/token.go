package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// Token lifetimes from handoff section 6.
const (
	AccessTTL  = 15 * time.Minute
	RefreshTTL = 30 * 24 * time.Hour

	issuer = "maach"
)

// ErrInvalidAccessToken covers every reason an access token is rejected.
var ErrInvalidAccessToken = errors.New("auth: invalid access token")

// DeriveKey returns a purpose-specific key from the master AUTH_SECRET, so the
// JWT signing key and the OTP HMAC key are never the same bytes.
func DeriveKey(secret, purpose string) []byte {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("maach/" + purpose + "/v1"))
	return mac.Sum(nil)
}

// Principal is the authenticated caller, taken from a verified access token.
type Principal struct {
	UserID    uuid.UUID
	Role      string
	SessionID uuid.UUID
}

type accessClaims struct {
	Role      string `json:"role"`
	SessionID string `json:"sid"`
	jwt.RegisteredClaims
}

// Tokens issues and verifies HS256 access tokens.
type Tokens struct {
	key []byte
	ttl time.Duration
}

// NewTokens returns an issuer whose access tokens live for ttl.
func NewTokens(signingKey []byte, ttl time.Duration) *Tokens {
	return &Tokens{key: signingKey, ttl: ttl}
}

// IssueAccess signs an access token for the given user and session.
func (t *Tokens) IssueAccess(userID uuid.UUID, role string, sessionID uuid.UUID) (token string, expiresIn time.Duration, err error) {
	now := time.Now()
	claims := accessClaims{
		Role:      role,
		SessionID: sessionID.String(),
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    issuer,
			Subject:   userID.String(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(t.ttl)),
		},
	}
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(t.key)
	if err != nil {
		return "", 0, fmt.Errorf("auth: sign access token: %w", err)
	}
	return signed, t.ttl, nil
}

// ParseAccess verifies the signature, algorithm, issuer and expiry of a token.
func (t *Tokens) ParseAccess(token string) (Principal, error) {
	var claims accessClaims
	_, err := jwt.ParseWithClaims(token, &claims,
		func(*jwt.Token) (any, error) { return t.key, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(issuer),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		return Principal{}, ErrInvalidAccessToken
	}
	userID, err := uuid.Parse(claims.Subject)
	if err != nil {
		return Principal{}, ErrInvalidAccessToken
	}
	sessionID, err := uuid.Parse(claims.SessionID)
	if err != nil {
		return Principal{}, ErrInvalidAccessToken
	}
	if !validRole(claims.Role) {
		return Principal{}, ErrInvalidAccessToken
	}
	return Principal{UserID: userID, Role: claims.Role, SessionID: sessionID}, nil
}

// Roles a user can hold (users.role).
const (
	RoleCustomer = "customer"
	RoleVendor   = "vendor"
	RoleAdmin    = "admin"
	RoleDelivery = "delivery"
)

func validRole(role string) bool {
	switch role {
	case RoleCustomer, RoleVendor, RoleAdmin, RoleDelivery:
		return true
	}
	return false
}

// newRefreshToken returns an opaque 256-bit token for the cookie and the hash
// that is stored in sessions.refresh_token_hash.
func newRefreshToken() (token, hash string, err error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", "", fmt.Errorf("auth: generate refresh token: %w", err)
	}
	token = base64.RawURLEncoding.EncodeToString(b[:])
	return token, hashRefreshToken(token), nil
}

// wellFormedRefreshToken reports whether token could be one of ours: 32 bytes
// in unpadded URL-safe base64.
func wellFormedRefreshToken(token string) bool {
	if len(token) != base64.RawURLEncoding.EncodedLen(32) {
		return false
	}
	_, err := base64.RawURLEncoding.DecodeString(token)
	return err == nil
}

// hashRefreshToken is plain SHA-256: the token is 256 random bits, so there is
// nothing for a slow hash or a pepper to protect.
func hashRefreshToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
