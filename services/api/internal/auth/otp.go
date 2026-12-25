// Package auth implements phone OTP sign-in, access and refresh tokens, and the
// middleware that authenticates API requests.
package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

// OTP policy from handoff section 6.
const (
	OTPLength      = 6
	OTPTTL         = 5 * time.Minute
	OTPMaxAttempts = 3
)

var (
	// ErrOTPInvalid means the code is wrong, expired, already used or was never issued.
	ErrOTPInvalid = errors.New("auth: invalid or expired code")
	// ErrOTPAttemptsExceeded means the code was burned by too many wrong guesses.
	ErrOTPAttemptsExceeded = errors.New("auth: too many incorrect attempts")
)

// OTPStore issues and verifies one-time codes. Only an HMAC of each code is kept
// in Redis, keyed by a server-side secret, so a Redis dump does not reveal codes
// and cannot be brute-forced offline without that secret.
//
// A code is filed under the phone number and a challenge: a random value handed
// to whoever asked for the code, and needed again to verify it. Without it,
// anyone who knows a phone number could spend the three guesses on that
// number's pending code and so keep its owner from ever signing in. With it,
// a stranger can only guess at codes they asked for themselves.
type OTPStore struct {
	rdb *goredis.Client
	key []byte
	ttl time.Duration
}

// NewOTPStore returns a store whose codes live for ttl.
func NewOTPStore(rdb *goredis.Client, hmacKey []byte, ttl time.Duration) *OTPStore {
	return &OTPStore{rdb: rdb, key: hmacKey, ttl: ttl}
}

// ChallengeLength is the length of a challenge: 16 random bytes in unpadded
// URL-safe base64.
const ChallengeLength = 22

func newChallenge() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("auth: generate challenge: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b[:]), nil
}

// wellFormedChallenge keeps anything but our own challenges out of a Redis key.
func wellFormedChallenge(challenge string) bool {
	if len(challenge) != ChallengeLength {
		return false
	}
	_, err := base64.RawURLEncoding.DecodeString(challenge)
	return err == nil
}

func otpKey(phone, challenge string) string { return "otp:" + phone + ":" + challenge }

func (s *OTPStore) digest(phone, challenge, code string) string {
	mac := hmac.New(sha256.New, s.key)
	for _, part := range []string{phone, challenge, code} {
		mac.Write([]byte(part))
		mac.Write([]byte{0})
	}
	return hex.EncodeToString(mac.Sum(nil))
}

// Issue generates a new code for phone and returns it for delivery, with the
// challenge the requester must present alongside it. The caller must not log
// the code.
//
// origin is kept with the code and handed back by Verify when the code is
// used: it names the place the requester was given among those its address
// may hold, so that the place can be given back. Empty if there is none.
//
// An earlier code for the same number stays valid until it expires. How many
// can be pending at once is bounded by how many may be requested.
func (s *OTPStore) Issue(ctx context.Context, phone, origin string) (code, challenge string, err error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", "", fmt.Errorf("auth: generate otp: %w", err)
	}
	code = fmt.Sprintf("%0*d", OTPLength, n.Int64())
	if challenge, err = newChallenge(); err != nil {
		return "", "", err
	}

	key := otpKey(phone, challenge)
	pipe := s.rdb.TxPipeline()
	pipe.HSet(ctx, key, "h", s.digest(phone, challenge, code), "a", 0, "o", origin)
	pipe.PExpire(ctx, key, s.ttl)
	if _, err := pipe.Exec(ctx); err != nil {
		return "", "", fmt.Errorf("auth: store otp: %w", err)
	}
	return code, challenge, nil
}

// Discard removes a pending code, used when its delivery fails.
func (s *OTPStore) Discard(ctx context.Context, phone, challenge string) error {
	if err := s.rdb.Del(ctx, otpKey(phone, challenge)).Err(); err != nil {
		return fmt.Errorf("auth: discard otp: %w", err)
	}
	return nil
}

// attemptScript atomically counts one verification attempt and returns the stored
// digest, so concurrent guesses cannot exceed the attempt budget.
// Result: {status, digest, origin}; status 0 = no code, -1 = attempts
// exhausted, otherwise the number of this attempt, to compare.
var attemptScript = goredis.NewScript(`
local digest = redis.call('HGET', KEYS[1], 'h')
if not digest then
  return {0, '', ''}
end
local attempts = redis.call('HINCRBY', KEYS[1], 'a', 1)
if attempts > tonumber(ARGV[1]) then
  redis.call('DEL', KEYS[1])
  return {-1, '', ''}
end
return {attempts, digest, redis.call('HGET', KEYS[1], 'o') or ''}
`)

// Verify checks code against the one issued for phone under challenge, and
// returns the origin the code was issued with. A correct code is consumed and
// cannot be reused. The third wrong guess burns the code. An unknown challenge
// is indistinguishable from a wrong code.
func (s *OTPStore) Verify(ctx context.Context, phone, challenge, code string) (origin string, err error) {
	if !wellFormedChallenge(challenge) {
		return "", ErrOTPInvalid
	}
	key := otpKey(phone, challenge)
	res, err := attemptScript.Run(ctx, s.rdb, []string{key}, OTPMaxAttempts).Slice()
	if err != nil {
		return "", fmt.Errorf("auth: verify otp: %w", err)
	}
	if len(res) != 3 {
		return "", fmt.Errorf("auth: verify otp: unexpected script result")
	}
	attempts, _ := res[0].(int64)
	stored, _ := res[1].(string)
	origin, _ = res[2].(string)
	switch {
	case attempts == 0:
		return "", ErrOTPInvalid
	case attempts < 0:
		return "", ErrOTPAttemptsExceeded
	}

	if subtle.ConstantTimeCompare([]byte(stored), []byte(s.digest(phone, challenge, code))) != 1 {
		if attempts >= OTPMaxAttempts {
			if err := s.rdb.Del(ctx, key).Err(); err != nil {
				return "", fmt.Errorf("auth: burn otp: %w", err)
			}
			return "", ErrOTPAttemptsExceeded
		}
		return "", ErrOTPInvalid
	}

	// Single use: only the caller that actually deletes the key may proceed.
	deleted, err := s.rdb.Del(ctx, key).Result()
	if err != nil {
		return "", fmt.Errorf("auth: consume otp: %w", err)
	}
	if deleted == 0 {
		return "", ErrOTPInvalid
	}
	return origin, nil
}
