// Package auth implements phone OTP sign-in, access and refresh tokens, and the
// middleware that authenticates API requests.
package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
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
type OTPStore struct {
	rdb *goredis.Client
	key []byte
	ttl time.Duration
}

// NewOTPStore returns a store whose codes live for ttl.
func NewOTPStore(rdb *goredis.Client, hmacKey []byte, ttl time.Duration) *OTPStore {
	return &OTPStore{rdb: rdb, key: hmacKey, ttl: ttl}
}

func otpKey(phone string) string { return "otp:" + phone }

func (s *OTPStore) digest(phone, code string) string {
	mac := hmac.New(sha256.New, s.key)
	mac.Write([]byte(phone))
	mac.Write([]byte{0})
	mac.Write([]byte(code))
	return hex.EncodeToString(mac.Sum(nil))
}

// Issue generates a new code for phone, replacing any previous one, and returns
// it for delivery. The caller must not log it.
func (s *OTPStore) Issue(ctx context.Context, phone string) (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", fmt.Errorf("auth: generate otp: %w", err)
	}
	code := fmt.Sprintf("%0*d", OTPLength, n.Int64())

	key := otpKey(phone)
	pipe := s.rdb.TxPipeline()
	pipe.Del(ctx, key)
	pipe.HSet(ctx, key, "h", s.digest(phone, code), "a", 0)
	pipe.PExpire(ctx, key, s.ttl)
	if _, err := pipe.Exec(ctx); err != nil {
		return "", fmt.Errorf("auth: store otp: %w", err)
	}
	return code, nil
}

// Discard removes any pending code for phone, used when delivery fails.
func (s *OTPStore) Discard(ctx context.Context, phone string) error {
	if err := s.rdb.Del(ctx, otpKey(phone)).Err(); err != nil {
		return fmt.Errorf("auth: discard otp: %w", err)
	}
	return nil
}

// attemptScript atomically counts one verification attempt and returns the stored
// digest, so concurrent guesses cannot exceed the attempt budget.
// Result: {status, digest}; status 0 = no code, -1 = attempts exhausted, 1 = compare.
var attemptScript = goredis.NewScript(`
local digest = redis.call('HGET', KEYS[1], 'h')
if not digest then
  return {0, ''}
end
local attempts = redis.call('HINCRBY', KEYS[1], 'a', 1)
if attempts > tonumber(ARGV[1]) then
  redis.call('DEL', KEYS[1])
  return {-1, ''}
end
return {attempts, digest}
`)

// Verify checks code for phone. A correct code is consumed and cannot be reused.
// The third wrong guess burns the code.
func (s *OTPStore) Verify(ctx context.Context, phone, code string) error {
	key := otpKey(phone)
	res, err := attemptScript.Run(ctx, s.rdb, []string{key}, OTPMaxAttempts).Slice()
	if err != nil {
		return fmt.Errorf("auth: verify otp: %w", err)
	}
	if len(res) != 2 {
		return fmt.Errorf("auth: verify otp: unexpected script result")
	}
	attempts, _ := res[0].(int64)
	stored, _ := res[1].(string)
	switch {
	case attempts == 0:
		return ErrOTPInvalid
	case attempts < 0:
		return ErrOTPAttemptsExceeded
	}

	if subtle.ConstantTimeCompare([]byte(stored), []byte(s.digest(phone, code))) != 1 {
		if attempts >= OTPMaxAttempts {
			if err := s.rdb.Del(ctx, key).Err(); err != nil {
				return fmt.Errorf("auth: burn otp: %w", err)
			}
			return ErrOTPAttemptsExceeded
		}
		return ErrOTPInvalid
	}

	// Single use: only the caller that actually deletes the key may proceed.
	deleted, err := s.rdb.Del(ctx, key).Result()
	if err != nil {
		return fmt.Errorf("auth: consume otp: %w", err)
	}
	if deleted == 0 {
		return ErrOTPInvalid
	}
	return nil
}
