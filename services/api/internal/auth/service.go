package auth

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"

	"maach/services/api/internal/dbgen"
	"maach/services/api/internal/notify"
	"maach/services/api/internal/platform/httpx"
	"maach/services/api/internal/platform/redis"
)

// OTP request limits. Five an hour to a number is from handoff section 6.
const (
	otpRequestsPerPhone = 5
	otpRequestWindow    = time.Hour

	// otpOpenPerIP is how many codes one client address may have asked for
	// and not used. The handoff's limit was twenty requests an hour per
	// address, used or not, and Indian mobile carriers put hundreds of
	// phones behind one address: twenty people signing in from one carrier's
	// address in an hour locked out everyone else on it.
	//
	// What tells a crowd of real people from one machine working through a
	// list of numbers is what happens to the codes. People enter theirs; a
	// machine sending messages to numbers it does not hold cannot. So a code
	// that is used gives its place back, and an address is stopped only by
	// codes nobody redeemed: still twenty an hour of those, which is all the
	// old limit ever allowed an abuser.
	otpOpenPerIP = 20
	// otpOpenRetry is the longest a client refused for want of a place is
	// told to wait. A place comes free the moment somebody on the address
	// enters their code, usually within the minute.
	otpOpenRetry = time.Minute
	// otpRequestsPerIPHard bounds an address whatever it redeems: numbers
	// someone does hold can be redeemed all day.
	otpRequestsPerIPHard = 300

	// otpRequestsPerPhonePerDay stops the hourly allowance from simply being
	// used again every hour: each code is three guesses at a six-digit number,
	// and a text message the number's owner did not ask for.
	otpRequestsPerPhonePerDay = 10

	// refreshReuseGrace separates two tabs refreshing at the same moment (benign)
	// from a stolen token being replayed later (revoke everything).
	refreshReuseGrace = 10 * time.Second

	// MaxSessionAge is how long a sign-in can be kept alive by refreshing.
	// Every refresh issues a token good for RefreshTTL, so without this a
	// session in use, or a copied one, would never end.
	MaxSessionAge = 90 * 24 * time.Hour
)

var (
	// ErrDeliveryFailed means the SMS provider did not accept the message.
	ErrDeliveryFailed = errors.New("auth: could not deliver the code")
	// ErrAccountSuspended means the user exists but may not sign in.
	ErrAccountSuspended = errors.New("auth: account suspended")
	// ErrInvalidRefreshToken covers unknown, expired, rotated and revoked tokens.
	ErrInvalidRefreshToken = errors.New("auth: invalid refresh token")
)

// RateLimitedError reports that an OTP request exceeded a limit.
type RateLimitedError struct {
	RetryAfter time.Duration
}

func (e *RateLimitedError) Error() string {
	return fmt.Sprintf("auth: rate limited, retry after %s", e.RetryAfter.Round(time.Second))
}

// SessionMeta is recorded on each session for the user's device list and audits.
type SessionMeta struct {
	UserAgent string
	IP        netip.Addr
}

// Login is the result of a successful sign-in or refresh.
type Login struct {
	User             dbgen.User
	AccessToken      string
	AccessExpiresIn  time.Duration
	RefreshToken     string
	RefreshExpiresAt time.Time
	// DeviceToken marks the browser as one the number has signed in on
	// (Devices). Set by a sign-in with a code, empty after a refresh.
	DeviceToken     string
	DeviceExpiresAt time.Time
}

// Service implements the sign-in flows.
type Service struct {
	pool    *pgxpool.Pool
	queries *dbgen.Queries
	otp     *OTPStore
	limiter *redis.Limiter
	sms     notify.OTPSender
	tokens  *Tokens
	devices *Devices
	log     *zap.Logger
	// sendsPerMinute caps the codes sent to all numbers together.
	sendsPerMinute int
}

// NewService wires the sign-in flows to their dependencies. sendsPerMinute is
// the most codes the installation sends in a minute, to everyone together.
func NewService(
	pool *pgxpool.Pool, otp *OTPStore, limiter *redis.Limiter, sms notify.OTPSender,
	tokens *Tokens, devices *Devices, sendsPerMinute int, log *zap.Logger,
) *Service {
	return &Service{
		pool:           pool,
		queries:        dbgen.New(pool),
		otp:            otp,
		limiter:        limiter,
		sms:            sms,
		tokens:         tokens,
		devices:        devices,
		log:            log,
		sendsPerMinute: sendsPerMinute,
	}
}

// RequestOTP sends a sign-in code to phone and returns the challenge that must
// come back with the code. It behaves identically whether or not the number
// already has an account. device is the token of the browser asking, if it
// has one (Devices).
//
// Five limits apply:
//
//   - per client address, in all: a ceiling no address passes, whatever
//     becomes of its codes;
//   - per client address, unused codes: the limit that stops one machine
//     working through a list of numbers, without stopping a carrier's worth
//     of people who each enter the code they asked for (otpOpenPerIP);
//   - per number and hour, and per number and day, which bound both the guesses
//     anyone gets at a number's codes and the messages its owner is sent.
//     Requests from a browser already known for the number are counted apart
//     from everyone else's, so a stranger cannot use up the owner's;
//   - for the whole installation per minute. Addresses are cheap to come by,
//     and every message costs money, so the others can be spread thin
//     across many addresses and many numbers. The ceiling is what keeps such a
//     run from becoming an unbounded SMS bill, at the price of sign-in being
//     refused for everyone while it is being hit; it is logged loudly for
//     that reason.
//
// A request that a later limit refuses, or whose message cannot be sent,
// gives back the place it took among its address's unused codes.
func (s *Service) RequestOTP(ctx context.Context, phone string, ip netip.Addr, device string) (challenge string, err error) {
	origin := ""
	if ip.IsValid() {
		address := httpx.RateKey(ip)
		if err := s.allow(ctx, "otp:ip:"+address, otpRequestsPerIPHard, otpRequestWindow); err != nil {
			return "", err
		}
		origin = "otp:ip-open:" + address
		place, err := s.limiter.Take(ctx, origin, otpOpenPerIP, otpRequestWindow)
		if err != nil {
			return "", err
		}
		if !place.Allowed {
			return "", &RateLimitedError{RetryAfter: min(place.RetryAfter, otpOpenRetry)}
		}
	}
	// From here on, anything that stops the code being sent frees the place.
	defer func() {
		if err != nil && origin != "" {
			s.giveBack(ctx, origin)
		}
	}()

	// One allowance for browsers the number has signed in on, one for the rest.
	asked := "otp:phone:"
	if s.devices.Knows(device, phone) {
		asked = "otp:phone-known:"
	}
	if err := s.allow(ctx, asked+phone, otpRequestsPerPhone, otpRequestWindow); err != nil {
		return "", err
	}
	if err := s.allow(ctx, asked+"day:"+phone, otpRequestsPerPhonePerDay, 24*time.Hour); err != nil {
		return "", err
	}
	if err := s.allow(ctx, "otp:all", s.sendsPerMinute, time.Minute); err != nil {
		var limited *RateLimitedError
		if errors.As(err, &limited) {
			s.log.Error("sign-in codes are being requested faster than OTP_MAX_SENDS_PER_MINUTE allows; refusing until the minute ends",
				zap.Int("limit", s.sendsPerMinute))
		}
		return "", err
	}

	code, challenge, err := s.otp.Issue(ctx, phone, origin)
	if err != nil {
		return "", err
	}
	if err := s.sms.SendOTP(ctx, phone, code); err != nil {
		// Neither the phone number nor the code goes to the log.
		s.log.Error("otp delivery failed", zap.Error(err))
		if discardErr := s.otp.Discard(ctx, phone, challenge); discardErr != nil {
			s.log.Error("otp discard failed", zap.Error(discardErr))
		}
		return "", ErrDeliveryFailed
	}
	return challenge, nil
}

// giveBack frees a place among an address's unused codes. Failing to is not
// worth failing a sign-in over: the place comes free by itself within the hour.
func (s *Service) giveBack(ctx context.Context, origin string) {
	if err := s.limiter.GiveBack(context.WithoutCancel(ctx), origin); err != nil {
		s.log.Warn("could not give back a sign-in code's place; it frees itself within the hour", zap.Error(err))
	}
}

func (s *Service) allow(ctx context.Context, key string, limit int, window time.Duration) error {
	decision, err := s.limiter.Allow(ctx, key, limit, window)
	if err != nil {
		return err
	}
	if !decision.Allowed {
		return &RateLimitedError{RetryAfter: decision.RetryAfter}
	}
	return nil
}

// VerifyOTP completes a phone sign-in, creating the user on first login.
// challenge is what RequestOTP returned for this code. role is RoleCustomer or
// RoleVendor; it sets the role of a new user and upgrades an existing customer
// who signs in through the vendor app.
func (s *Service) VerifyOTP(ctx context.Context, phone, challenge, code, role string, meta SessionMeta) (Login, error) {
	if role != RoleCustomer && role != RoleVendor {
		return Login{}, fmt.Errorf("auth: role %q cannot be self-assigned", role)
	}
	origin, err := s.otp.Verify(ctx, phone, challenge, code)
	if err != nil {
		return Login{}, err
	}
	// The code was asked for and used: whoever asked was a person with the
	// phone in their hand, and their address has its place back.
	if origin != "" {
		s.giveBack(ctx, origin)
	}

	var login Login
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		user, err := q.UpsertUserByPhone(ctx, dbgen.UpsertUserByPhoneParams{Phone: &phone, Role: role})
		if err != nil {
			return fmt.Errorf("auth: upsert user: %w", err)
		}
		if user.Status != "active" {
			return ErrAccountSuspended
		}
		login, err = s.startSession(ctx, q, user, meta, nil)
		return err
	})
	if err != nil {
		return Login{}, err
	}
	// This browser is now known for the number.
	login.DeviceToken, login.DeviceExpiresAt = s.devices.Token(phone)
	return login, nil
}

// Refresh exchanges a refresh token for a new access token and a new refresh
// token. The old token stops working immediately.
func (s *Service) Refresh(ctx context.Context, refreshToken string, meta SessionMeta) (Login, error) {
	// Anything that is not shaped like one of our tokens is turned away before
	// it costs a transaction: this endpoint can be called by anyone.
	if !wellFormedRefreshToken(refreshToken) {
		return Login{}, ErrInvalidRefreshToken
	}
	hash := hashRefreshToken(refreshToken)

	var (
		login     Login
		suspended bool
	)
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		old, err := q.RotateSession(ctx, dbgen.RotateSessionParams{
			RefreshTokenHash: hash,
			MaxAgeSeconds:    MaxSessionAge.Seconds(),
		})
		if err != nil {
			return err
		}
		user, err := q.GetUserByID(ctx, old.UserID)
		if err != nil {
			return fmt.Errorf("auth: load user: %w", err)
		}
		if user.Status != "active" {
			// Commit the revocation, issue nothing.
			suspended = true
			return nil
		}
		login, err = s.startSession(ctx, q, user, meta, &old.SignedInAt)
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return Login{}, s.rejectRefresh(ctx, hash)
	case err != nil:
		return Login{}, fmt.Errorf("auth: refresh: %w", err)
	case suspended:
		return Login{}, ErrAccountSuspended
	}
	return login, nil
}

// rejectRefresh decides why a token could not be rotated. A token that was
// rotated a while ago and shows up again has been copied: every session of that
// user is revoked so the thief's descendant tokens die too.
func (s *Service) rejectRefresh(ctx context.Context, hash string) error {
	session, err := s.queries.GetSessionByTokenHash(ctx, dbgen.GetSessionByTokenHashParams{
		RefreshTokenHash: hash,
		GraceSeconds:     refreshReuseGrace.Seconds(),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrInvalidRefreshToken
	}
	if err != nil {
		return fmt.Errorf("auth: load session: %w", err)
	}
	if session.ReuseDetected {
		revoked, err := s.queries.RevokeUserSessions(ctx, session.UserID)
		if err != nil {
			return fmt.Errorf("auth: revoke sessions: %w", err)
		}
		s.log.Warn("refresh token reuse detected; all sessions revoked",
			zap.String("user_id", session.UserID.String()),
			zap.Int64("sessions_revoked", revoked),
		)
	}
	return ErrInvalidRefreshToken
}

// Logout ends the session that owns refreshToken. Unknown tokens are ignored,
// and so are ones already rotated: see DeleteLiveSessionByTokenHash.
// Access tokens already issued for the session stay valid until they expire
// (at most AccessTTL); that is the cost of not hitting the database per request.
func (s *Service) Logout(ctx context.Context, refreshToken string) error {
	if !wellFormedRefreshToken(refreshToken) {
		return nil
	}
	if _, err := s.queries.DeleteLiveSessionByTokenHash(ctx, hashRefreshToken(refreshToken)); err != nil {
		return fmt.Errorf("auth: logout: %w", err)
	}
	return nil
}

// startSession opens a session for user. signedInAt is nil when the person has
// just entered a code, and the time they last did when a refresh continues
// their sign-in.
func (s *Service) startSession(
	ctx context.Context, q *dbgen.Queries, user dbgen.User, meta SessionMeta, signedInAt *time.Time,
) (Login, error) {
	refreshToken, hash, err := newRefreshToken()
	if err != nil {
		return Login{}, err
	}
	expiresAt := time.Now().Add(RefreshTTL)

	params := dbgen.CreateSessionParams{
		UserID:           user.ID,
		RefreshTokenHash: hash,
		ExpiresAt:        expiresAt,
		SignedInAt:       signedInAt,
	}
	if ua := clip(meta.UserAgent, 255); ua != "" {
		params.UserAgent = &ua
	}
	if meta.IP.IsValid() {
		params.Ip = &meta.IP
	}
	sessionID, err := q.CreateSession(ctx, params)
	if err != nil {
		return Login{}, fmt.Errorf("auth: create session: %w", err)
	}

	access, expiresIn, err := s.tokens.IssueAccess(user.ID, user.Role, sessionID)
	if err != nil {
		return Login{}, err
	}
	return Login{
		User:             user,
		AccessToken:      access,
		AccessExpiresIn:  expiresIn,
		RefreshToken:     refreshToken,
		RefreshExpiresAt: expiresAt,
	}, nil
}

// clip makes a header value safe to store: valid UTF-8, since Go accepts
// header bytes that Postgres would refuse as text, and at most limit characters.
func clip(s string, limit int) string {
	s = strings.ToValidUTF8(strings.TrimSpace(s), "")
	if r := []rune(s); len(r) > limit {
		return string(r[:limit])
	}
	return s
}
