package auth_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	goredis "github.com/redis/go-redis/v9"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	"maach/services/api/internal/auth"
	"maach/services/api/internal/platform/dbtest"
	"maach/services/api/internal/platform/httpx"
	"maach/services/api/internal/platform/redis"
)

// recordingSender stands in for the SMS provider: it is the one boundary these
// tests do not cross. Postgres and Redis are real.
type recordingSender struct {
	mu    sync.Mutex
	codes map[string]string
	fail  bool
}

func (s *recordingSender) SendOTP(_ context.Context, phone, code string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fail {
		return errors.New("provider unavailable")
	}
	if s.codes == nil {
		s.codes = map[string]string{}
	}
	s.codes[phone] = code
	return nil
}

func (s *recordingSender) code(t *testing.T, phone string) string {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	code, ok := s.codes[phone]
	if !ok {
		t.Fatalf("no code was sent to %s", phone)
	}
	return code
}

type env struct {
	t      *testing.T
	pool   *pgxpool.Pool
	rdb    *goredis.Client
	sender *recordingSender
	tokens *auth.Tokens
	logs   *observer.ObservedLogs
	h      http.Handler
	ip     string
}

const testSecret = "test-secret-test-secret-test-secret-0123"

func newEnv(t *testing.T) *env {
	t.Helper()
	pool := dbtest.NewMigratedPool(t)
	rdb := dbtest.NewRedis(t)
	core, logs := observer.New(zapcore.DebugLevel)
	log := zap.New(core)

	sender := &recordingSender{}
	tokens := auth.NewTokens(auth.DeriveKey(testSecret, "access-token"), auth.AccessTTL)
	svc := auth.NewService(pool,
		auth.NewOTPStore(rdb, auth.DeriveKey(testSecret, "otp"), auth.OTPTTL),
		redis.NewLimiter(rdb), sender, tokens, log)

	return &env{
		t: t, pool: pool, rdb: rdb, sender: sender, tokens: tokens, logs: logs,
		h:  auth.NewHandler(svc, log, true, 0).Routes(),
		ip: dbtest.RandomIP(t).String(),
	}
}

type response struct {
	*httptest.ResponseRecorder
}

func (r response) json(t *testing.T, dst any) {
	t.Helper()
	if err := json.Unmarshal(r.Body.Bytes(), dst); err != nil {
		t.Fatalf("response is not JSON: %v\n%s", err, r.Body.String())
	}
}

func (r response) errorCode(t *testing.T) string {
	t.Helper()
	var body httpx.ErrorBody
	r.json(t, &body)
	return body.Error.Code
}

func (r response) refreshCookie(t *testing.T) *http.Cookie {
	t.Helper()
	for _, c := range r.Result().Cookies() {
		if c.Name == auth.RefreshCookieName {
			return c
		}
	}
	t.Fatalf("no %s cookie in response", auth.RefreshCookieName)
	return nil
}

func (e *env) post(path string, body any, cookies ...*http.Cookie) response {
	e.t.Helper()
	var buf bytes.Buffer
	if s, ok := body.(string); ok {
		buf.WriteString(s)
	} else if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			e.t.Fatal(err)
		}
	}
	req := httptest.NewRequest(http.MethodPost, path, &buf)
	req.RemoteAddr = e.ip + ":40000"
	req.Header.Set("User-Agent", "maach-test/1.0")
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return response{rec}
}

func (e *env) requestOTP(phone string) response {
	return e.post("/otp/request", map[string]string{"phone": phone})
}

// signIn runs request + verify and returns the login body and refresh cookie.
func (e *env) signIn(phone, role string) (auth.LoginResponse, *http.Cookie) {
	e.t.Helper()
	if res := e.requestOTP(phone); res.Code != http.StatusOK {
		e.t.Fatalf("otp request: %d %s", res.Code, res.Body)
	}
	body := map[string]string{"phone": phone, "code": e.sender.code(e.t, phone)}
	if role != "" {
		body["role"] = role
	}
	res := e.post("/otp/verify", body)
	if res.Code != http.StatusOK {
		e.t.Fatalf("otp verify: %d %s", res.Code, res.Body)
	}
	var login auth.LoginResponse
	res.json(e.t, &login)
	return login, res.refreshCookie(e.t)
}

func wrongCode(code string) string {
	if code == "000000" {
		return "000001"
	}
	return "000000"
}

func ctx(t *testing.T) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	return c
}

func TestOTPSignInCreatesUserAndSession(t *testing.T) {
	e := newEnv(t)
	phone := dbtest.RandomPhone(t)

	res := e.requestOTP(phone)
	if res.Code != http.StatusOK {
		t.Fatalf("request: %d %s", res.Code, res.Body)
	}
	var requested struct {
		ExpiresIn int `json:"expires_in"`
	}
	res.json(t, &requested)
	if requested.ExpiresIn != 300 {
		t.Errorf("expires_in = %d, want 300", requested.ExpiresIn)
	}
	if cc := res.Header().Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", cc)
	}

	code := e.sender.code(t, phone)
	if len(code) != 6 || strings.Trim(code, "0123456789") != "" {
		t.Fatalf("code %q is not 6 digits", code)
	}

	t.Run("the code is hashed at rest with a 5 minute TTL", func(t *testing.T) {
		stored, err := e.rdb.HGetAll(ctx(t), "otp:"+phone).Result()
		if err != nil || len(stored) == 0 {
			t.Fatalf("otp key missing: %v %v", stored, err)
		}
		for field, value := range stored {
			if strings.Contains(value, code) {
				t.Errorf("redis field %s contains the plaintext code", field)
			}
		}
		ttl, err := e.rdb.TTL(ctx(t), "otp:"+phone).Result()
		if err != nil || ttl <= 4*time.Minute || ttl > 5*time.Minute {
			t.Errorf("ttl = %v (%v), want just under 5m", ttl, err)
		}
	})

	res = e.post("/otp/verify", map[string]string{"phone": phone, "code": code})
	if res.Code != http.StatusOK {
		t.Fatalf("verify: %d %s", res.Code, res.Body)
	}
	var login auth.LoginResponse
	res.json(t, &login)

	if login.TokenType != "Bearer" || login.ExpiresIn != 900 {
		t.Errorf("token_type/expires_in = %s/%d, want Bearer/900", login.TokenType, login.ExpiresIn)
	}
	if login.User.Phone == nil || *login.User.Phone != phone || login.User.Role != "customer" || login.User.Locale != "en" {
		t.Errorf("user = %+v", login.User)
	}

	principal, err := e.tokens.ParseAccess(login.Access)
	if err != nil {
		t.Fatalf("access token does not verify: %v", err)
	}
	if principal.UserID != login.User.ID || principal.Role != "customer" {
		t.Errorf("principal = %+v", principal)
	}

	t.Run("refresh cookie attributes", func(t *testing.T) {
		c := res.refreshCookie(t)
		if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode || c.Path != "/v1/auth" {
			t.Errorf("cookie = %+v", c)
		}
		if until := time.Until(c.Expires); until < 29*24*time.Hour || until > 30*24*time.Hour+time.Minute {
			t.Errorf("cookie expires in %v, want about 30 days", until)
		}
	})

	t.Run("database state", func(t *testing.T) {
		var verified bool
		if err := e.pool.QueryRow(ctx(t),
			`SELECT phone_verified_at IS NOT NULL AND last_login_at IS NOT NULL FROM users WHERE id = $1`,
			login.User.ID).Scan(&verified); err != nil || !verified {
			t.Fatalf("user row not marked verified: %v %v", verified, err)
		}

		token := res.refreshCookie(t).Value
		sum := sha256.Sum256([]byte(token))
		var (
			sessionID uuid.UUID
			userAgent string
			ip        string
		)
		if err := e.pool.QueryRow(ctx(t),
			`SELECT id, user_agent, host(ip) FROM sessions WHERE user_id = $1 AND refresh_token_hash = $2`,
			login.User.ID, hex.EncodeToString(sum[:])).Scan(&sessionID, &userAgent, &ip); err != nil {
			t.Fatalf("session is not stored under the token's SHA-256: %v", err)
		}
		if sessionID != principal.SessionID || userAgent != "maach-test/1.0" || ip != e.ip {
			t.Errorf("session = (%s, %s, %s)", sessionID, userAgent, ip)
		}
		var raw int
		if err := e.pool.QueryRow(ctx(t),
			`SELECT count(*) FROM sessions WHERE refresh_token_hash = $1`, token).Scan(&raw); err != nil || raw != 0 {
			t.Errorf("the raw refresh token is stored in the database")
		}
	})

	t.Run("the code cannot be used twice", func(t *testing.T) {
		again := e.post("/otp/verify", map[string]string{"phone": phone, "code": code})
		if again.Code != http.StatusUnauthorized || again.errorCode(t) != "invalid_otp" {
			t.Fatalf("second verify: %d %s", again.Code, again.Body)
		}
	})

	t.Run("signing in again reuses the user", func(t *testing.T) {
		second, _ := e.signIn(phone, "")
		if second.User.ID != login.User.ID {
			t.Fatalf("second sign-in created a new user")
		}
	})

	t.Run("nothing sensitive is logged", func(t *testing.T) {
		for _, entry := range e.logs.All() {
			line := entry.Message
			for _, f := range entry.Context {
				line += " " + f.String
			}
			if strings.Contains(line, code) || strings.Contains(line, phone) || strings.Contains(line, login.Access) {
				t.Errorf("log entry leaks a code, phone or token: %s", line)
			}
		}
	})
}

func TestOTPVerifyRejectsWrongCodes(t *testing.T) {
	e := newEnv(t)

	t.Run("no code was requested", func(t *testing.T) {
		res := e.post("/otp/verify", map[string]string{"phone": dbtest.RandomPhone(t), "code": "123456"})
		if res.Code != http.StatusUnauthorized || res.errorCode(t) != "invalid_otp" {
			t.Fatalf("got %d %s", res.Code, res.Body)
		}
	})

	t.Run("the third wrong guess burns the code", func(t *testing.T) {
		phone := dbtest.RandomPhone(t)
		e.requestOTP(phone)
		code := e.sender.code(t, phone)

		for i, want := range []string{"invalid_otp", "invalid_otp", "otp_attempts_exceeded"} {
			res := e.post("/otp/verify", map[string]string{"phone": phone, "code": wrongCode(code)})
			if res.Code != http.StatusUnauthorized || res.errorCode(t) != want {
				t.Fatalf("attempt %d: got %d %s, want %s", i+1, res.Code, res.Body, want)
			}
		}
		res := e.post("/otp/verify", map[string]string{"phone": phone, "code": code})
		if res.Code != http.StatusUnauthorized {
			t.Fatalf("the correct code still worked after 3 wrong attempts: %d", res.Code)
		}
		var users int
		if err := e.pool.QueryRow(ctx(t), `SELECT count(*) FROM users WHERE phone = $1`, phone).Scan(&users); err != nil || users != 0 {
			t.Fatalf("a user was created without a valid code")
		}
	})

	t.Run("two wrong guesses then the right one succeeds", func(t *testing.T) {
		phone := dbtest.RandomPhone(t)
		e.requestOTP(phone)
		code := e.sender.code(t, phone)
		for range 2 {
			e.post("/otp/verify", map[string]string{"phone": phone, "code": wrongCode(code)})
		}
		if res := e.post("/otp/verify", map[string]string{"phone": phone, "code": code}); res.Code != http.StatusOK {
			t.Fatalf("got %d %s", res.Code, res.Body)
		}
	})

	t.Run("a new request replaces the old code", func(t *testing.T) {
		phone := dbtest.RandomPhone(t)
		e.requestOTP(phone)
		first := e.sender.code(t, phone)
		e.requestOTP(phone)
		second := e.sender.code(t, phone)
		if first != second {
			if res := e.post("/otp/verify", map[string]string{"phone": phone, "code": first}); res.Code != http.StatusUnauthorized {
				t.Fatalf("the replaced code still worked: %d", res.Code)
			}
		}
		if res := e.post("/otp/verify", map[string]string{"phone": phone, "code": second}); res.Code != http.StatusOK {
			t.Fatalf("the latest code was rejected: %d %s", res.Code, res.Body)
		}
	})

	t.Run("a code for one phone does not work for another", func(t *testing.T) {
		a, b := dbtest.RandomPhone(t), dbtest.RandomPhone(t)
		e.requestOTP(a)
		e.requestOTP(b)
		if e.sender.code(t, a) == e.sender.code(t, b) {
			t.Skip("both phones drew the same code")
		}
		if res := e.post("/otp/verify", map[string]string{"phone": b, "code": e.sender.code(t, a)}); res.Code != http.StatusUnauthorized {
			t.Fatalf("got %d", res.Code)
		}
	})
}

func TestOTPStoreExpiry(t *testing.T) {
	rdb := dbtest.NewRedis(t)
	store := auth.NewOTPStore(rdb, auth.DeriveKey(testSecret, "otp"), 150*time.Millisecond)
	phone := dbtest.RandomPhone(t)

	code, err := store.Issue(ctx(t), phone)
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	time.Sleep(300 * time.Millisecond)
	if err := store.Verify(ctx(t), phone, code); !errors.Is(err, auth.ErrOTPInvalid) {
		t.Fatalf("Verify after expiry = %v, want ErrOTPInvalid", err)
	}
}

func TestOTPRequestRateLimits(t *testing.T) {
	t.Run("5 per phone per hour", func(t *testing.T) {
		e := newEnv(t)
		phone := dbtest.RandomPhone(t)
		for i := 1; i <= 5; i++ {
			if res := e.requestOTP(phone); res.Code != http.StatusOK {
				t.Fatalf("request %d: %d %s", i, res.Code, res.Body)
			}
		}
		res := e.requestOTP(phone)
		if res.Code != http.StatusTooManyRequests || res.errorCode(t) != "rate_limited" {
			t.Fatalf("6th request: %d %s", res.Code, res.Body)
		}
		retry, err := strconv.Atoi(res.Header().Get("Retry-After"))
		if err != nil || retry < 1 || retry > 3600 {
			t.Fatalf("Retry-After = %q, want 1..3600 seconds", res.Header().Get("Retry-After"))
		}
		// The limit is per phone: another number from the same address still works.
		if res := e.requestOTP(dbtest.RandomPhone(t)); res.Code != http.StatusOK {
			t.Fatalf("other phone: %d %s", res.Code, res.Body)
		}
	})

	t.Run("20 per address per hour", func(t *testing.T) {
		e := newEnv(t)
		for i := 1; i <= 20; i++ {
			if res := e.requestOTP(dbtest.RandomPhone(t)); res.Code != http.StatusOK {
				t.Fatalf("request %d: %d %s", i, res.Code, res.Body)
			}
		}
		blocked := dbtest.RandomPhone(t)
		if res := e.requestOTP(blocked); res.Code != http.StatusTooManyRequests {
			t.Fatalf("21st request: %d %s", res.Code, res.Body)
		}
		// A blocked request sends nothing and stores nothing.
		e.sender.mu.Lock()
		_, sent := e.sender.codes[blocked]
		e.sender.mu.Unlock()
		if sent {
			t.Fatal("a rate-limited request still sent a code")
		}
		// Another address is unaffected.
		e.ip = dbtest.RandomIP(t).String()
		if res := e.requestOTP(dbtest.RandomPhone(t)); res.Code != http.StatusOK {
			t.Fatalf("other address: %d %s", res.Code, res.Body)
		}
	})
}

func TestOTPDeliveryFailure(t *testing.T) {
	e := newEnv(t)
	phone := dbtest.RandomPhone(t)
	e.sender.fail = true

	res := e.requestOTP(phone)
	if res.Code != http.StatusServiceUnavailable || res.errorCode(t) != "otp_delivery_failed" {
		t.Fatalf("got %d %s", res.Code, res.Body)
	}
	if n, err := e.rdb.Exists(ctx(t), "otp:"+phone).Result(); err != nil || n != 0 {
		t.Fatalf("an undelivered code was left in redis")
	}
}

func TestAuthValidation(t *testing.T) {
	e := newEnv(t)
	phone := dbtest.RandomPhone(t)

	tests := []struct {
		name, path string
		body       any
		status     int
		field      string
	}{
		{"request: local format phone", "/otp/request", map[string]string{"phone": "9830012345"}, 422, "phone"},
		{"request: missing phone", "/otp/request", map[string]string{}, 422, "phone"},
		{"request: malformed json", "/otp/request", `{"phone":`, 400, ""},
		{"request: unknown field", "/otp/request", map[string]string{"phone": phone, "channel": "voice"}, 400, ""},
		{"verify: short code", "/otp/verify", map[string]string{"phone": phone, "code": "12345"}, 422, "code"},
		{"verify: non-numeric code", "/otp/verify", map[string]string{"phone": phone, "code": "12345a"}, 422, "code"},
		{"verify: admin cannot be self-assigned", "/otp/verify", map[string]string{"phone": phone, "code": "123456", "role": "admin"}, 422, "role"},
		{"verify: delivery cannot be self-assigned", "/otp/verify", map[string]string{"phone": phone, "code": "123456", "role": "delivery"}, 422, "role"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := e.post(tt.path, tt.body)
			if res.Code != tt.status {
				t.Fatalf("got %d %s, want %d", res.Code, res.Body, tt.status)
			}
			if tt.field != "" {
				var body httpx.ErrorBody
				res.json(t, &body)
				if body.Error.Fields[tt.field] == "" {
					t.Fatalf("no message for field %s: %v", tt.field, body.Error.Fields)
				}
			}
		})
	}
}

func TestRoleAssignmentAtSignIn(t *testing.T) {
	e := newEnv(t)

	t.Run("a new user signing in through the vendor app is a vendor", func(t *testing.T) {
		login, _ := e.signIn(dbtest.RandomPhone(t), "vendor")
		if login.User.Role != "vendor" {
			t.Fatalf("role = %s", login.User.Role)
		}
	})

	t.Run("a customer who signs in through the vendor app becomes a vendor", func(t *testing.T) {
		phone := dbtest.RandomPhone(t)
		if login, _ := e.signIn(phone, "customer"); login.User.Role != "customer" {
			t.Fatalf("role = %s", login.User.Role)
		}
		login, _ := e.signIn(phone, "vendor")
		if login.User.Role != "vendor" {
			t.Fatalf("role = %s, want vendor", login.User.Role)
		}
		if p, err := e.tokens.ParseAccess(login.Access); err != nil || p.Role != "vendor" {
			t.Fatalf("access token role = %+v (%v)", p, err)
		}
	})

	t.Run("a vendor who signs in through the customer app stays a vendor", func(t *testing.T) {
		phone := dbtest.RandomPhone(t)
		e.signIn(phone, "vendor")
		if login, _ := e.signIn(phone, "customer"); login.User.Role != "vendor" {
			t.Fatalf("role = %s, want vendor", login.User.Role)
		}
	})

	t.Run("an admin is never changed by the role parameter", func(t *testing.T) {
		phone := dbtest.RandomPhone(t)
		if _, err := e.pool.Exec(ctx(t), `INSERT INTO users (phone, role) VALUES ($1, 'admin')`, phone); err != nil {
			t.Fatal(err)
		}
		if login, _ := e.signIn(phone, "vendor"); login.User.Role != "admin" {
			t.Fatalf("role = %s, want admin", login.User.Role)
		}
	})
}

func TestSuspendedUserCannotSignIn(t *testing.T) {
	e := newEnv(t)
	phone := dbtest.RandomPhone(t)
	login, cookie := e.signIn(phone, "")
	if _, err := e.pool.Exec(ctx(t), `UPDATE users SET status = 'suspended' WHERE id = $1`, login.User.ID); err != nil {
		t.Fatal(err)
	}

	t.Run("otp verify", func(t *testing.T) {
		e.requestOTP(phone)
		res := e.post("/otp/verify", map[string]string{"phone": phone, "code": e.sender.code(t, phone)})
		if res.Code != http.StatusForbidden || res.errorCode(t) != "account_suspended" {
			t.Fatalf("got %d %s", res.Code, res.Body)
		}
		var sessions int
		if err := e.pool.QueryRow(ctx(t), `SELECT count(*) FROM sessions WHERE user_id = $1`, login.User.ID).Scan(&sessions); err != nil || sessions != 1 {
			t.Fatalf("sessions = %d, want only the one from before the suspension", sessions)
		}
	})

	t.Run("refresh", func(t *testing.T) {
		res := e.post("/refresh", nil, cookie)
		if res.Code != http.StatusForbidden || res.errorCode(t) != "account_suspended" {
			t.Fatalf("got %d %s", res.Code, res.Body)
		}
		var live int
		if err := e.pool.QueryRow(ctx(t),
			`SELECT count(*) FROM sessions WHERE user_id = $1 AND revoked_at IS NULL`, login.User.ID).Scan(&live); err != nil || live != 0 {
			t.Fatalf("live sessions = %d, want 0", live)
		}
	})
}

func TestRefreshRotation(t *testing.T) {
	e := newEnv(t)
	login, first := e.signIn(dbtest.RandomPhone(t), "")

	res := e.post("/refresh", nil, first)
	if res.Code != http.StatusOK {
		t.Fatalf("refresh: %d %s", res.Code, res.Body)
	}
	var refreshed auth.LoginResponse
	res.json(t, &refreshed)
	second := res.refreshCookie(t)

	if second.Value == first.Value {
		t.Fatal("refresh token was not rotated")
	}
	if refreshed.User.ID != login.User.ID {
		t.Fatal("refresh returned a different user")
	}
	before, _ := e.tokens.ParseAccess(login.Access)
	after, err := e.tokens.ParseAccess(refreshed.Access)
	if err != nil || after.SessionID == before.SessionID {
		t.Fatalf("new access token should belong to a new session: %+v (%v)", after, err)
	}

	t.Run("the old token is rejected but an immediate replay does not kill the session", func(t *testing.T) {
		replay := e.post("/refresh", nil, first)
		if replay.Code != http.StatusUnauthorized || replay.errorCode(t) != "invalid_refresh_token" {
			t.Fatalf("replay: %d %s", replay.Code, replay.Body)
		}
		if c := replay.refreshCookie(t); c.MaxAge >= 0 || c.Value != "" {
			t.Errorf("rejected refresh should clear the cookie, got %+v", c)
		}
		// Two tabs racing: the winner's token must keep working.
		if ok := e.post("/refresh", nil, second); ok.Code != http.StatusOK {
			t.Fatalf("current token stopped working after a benign replay: %d %s", ok.Code, ok.Body)
		}
	})
}

func TestRefreshReuseRevokesEverySession(t *testing.T) {
	e := newEnv(t)
	phone := dbtest.RandomPhone(t)
	login, stolen := e.signIn(phone, "")
	_, otherDevice := e.signIn(phone, "")

	res := e.post("/refresh", nil, stolen)
	if res.Code != http.StatusOK {
		t.Fatalf("refresh: %d %s", res.Code, res.Body)
	}
	current := res.refreshCookie(t)

	// Age the rotation past the grace period, as if the copy were replayed later.
	if _, err := e.pool.Exec(ctx(t),
		`UPDATE sessions SET revoked_at = now() - interval '1 minute' WHERE user_id = $1 AND revoked_at IS NOT NULL`,
		login.User.ID); err != nil {
		t.Fatal(err)
	}

	if replay := e.post("/refresh", nil, stolen); replay.Code != http.StatusUnauthorized {
		t.Fatalf("replay: %d %s", replay.Code, replay.Body)
	}
	for name, cookie := range map[string]*http.Cookie{"rotated token": current, "other device": otherDevice} {
		if res := e.post("/refresh", nil, cookie); res.Code != http.StatusUnauthorized {
			t.Errorf("%s still works after reuse was detected: %d", name, res.Code)
		}
	}
	warned := e.logs.FilterMessage("refresh token reuse detected; all sessions revoked").All()
	if len(warned) != 1 || warned[0].ContextMap()["user_id"] != login.User.ID.String() {
		t.Errorf("want one reuse warning with the user id, got %v", warned)
	}
}

func TestRefreshRejections(t *testing.T) {
	e := newEnv(t)

	t.Run("no cookie", func(t *testing.T) {
		res := e.post("/refresh", nil)
		if res.Code != http.StatusUnauthorized || res.errorCode(t) != "invalid_refresh_token" {
			t.Fatalf("got %d %s", res.Code, res.Body)
		}
	})

	t.Run("unknown token", func(t *testing.T) {
		res := e.post("/refresh", nil, &http.Cookie{Name: auth.RefreshCookieName, Value: "not-a-real-token"})
		if res.Code != http.StatusUnauthorized {
			t.Fatalf("got %d", res.Code)
		}
	})

	t.Run("expired session", func(t *testing.T) {
		login, cookie := e.signIn(dbtest.RandomPhone(t), "")
		if _, err := e.pool.Exec(ctx(t),
			`UPDATE sessions SET expires_at = now() - interval '1 second' WHERE user_id = $1`, login.User.ID); err != nil {
			t.Fatal(err)
		}
		if res := e.post("/refresh", nil, cookie); res.Code != http.StatusUnauthorized {
			t.Fatalf("got %d", res.Code)
		}
	})
}

func TestConcurrentRefreshHasOneWinner(t *testing.T) {
	e := newEnv(t)
	_, cookie := e.signIn(dbtest.RandomPhone(t), "")

	const callers = 8
	codes := make(chan int, callers)
	var wg sync.WaitGroup
	for range callers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes <- e.post("/refresh", nil, cookie).Code
		}()
	}
	wg.Wait()
	close(codes)

	wins := 0
	for code := range codes {
		switch code {
		case http.StatusOK:
			wins++
		case http.StatusUnauthorized:
		default:
			t.Errorf("unexpected status %d", code)
		}
	}
	if wins != 1 {
		t.Fatalf("%d callers rotated the same refresh token, want exactly 1", wins)
	}
}

func TestLogout(t *testing.T) {
	e := newEnv(t)
	login, cookie := e.signIn(dbtest.RandomPhone(t), "")

	res := e.post("/logout", nil, cookie)
	if res.Code != http.StatusNoContent {
		t.Fatalf("logout: %d %s", res.Code, res.Body)
	}
	if c := res.refreshCookie(t); c.MaxAge >= 0 || c.Value != "" {
		t.Errorf("logout should clear the cookie, got %+v", c)
	}
	if again := e.post("/refresh", nil, cookie); again.Code != http.StatusUnauthorized {
		t.Fatalf("refresh after logout: %d", again.Code)
	}
	var sessions int
	if err := e.pool.QueryRow(ctx(t), `SELECT count(*) FROM sessions WHERE user_id = $1`, login.User.ID).Scan(&sessions); err != nil || sessions != 0 {
		t.Fatalf("sessions after logout = %d", sessions)
	}

	t.Run("without a cookie it is still a 204", func(t *testing.T) {
		if res := e.post("/logout", nil); res.Code != http.StatusNoContent {
			t.Fatalf("got %d", res.Code)
		}
	})
}

func TestAuthenticateAndRequireRole(t *testing.T) {
	key := auth.DeriveKey(testSecret, "access-token")
	tokens := auth.NewTokens(key, auth.AccessTTL)
	userID, sessionID := uuid.New(), uuid.New()

	valid, _, err := tokens.IssueAccess(userID, auth.RoleVendor, sessionID)
	if err != nil {
		t.Fatal(err)
	}
	expired, _, _ := auth.NewTokens(key, -time.Minute).IssueAccess(userID, auth.RoleVendor, sessionID)
	otherKey, _, _ := auth.NewTokens(auth.DeriveKey("another-secret-another-secret-another", "access-token"), auth.AccessTTL).
		IssueAccess(userID, auth.RoleVendor, sessionID)
	otpKey, _, _ := auth.NewTokens(auth.DeriveKey(testSecret, "otp"), auth.AccessTTL).IssueAccess(userID, auth.RoleVendor, sessionID)

	claims := jwt.MapClaims{"iss": "maach", "sub": userID.String(), "sid": sessionID.String(), "role": "admin", "exp": time.Now().Add(time.Hour).Unix()}
	unsigned, _ := jwt.NewWithClaims(jwt.SigningMethodNone, claims).SignedString(jwt.UnsafeAllowNoneSignatureType)
	hs512, _ := jwt.NewWithClaims(jwt.SigningMethodHS512, claims).SignedString(key)
	wrongIssuer, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"iss": "someone-else", "sub": userID.String(), "sid": sessionID.String(), "role": "vendor", "exp": time.Now().Add(time.Hour).Unix()}).SignedString(key)
	noExpiry, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"iss": "maach", "sub": userID.String(), "sid": sessionID.String(), "role": "vendor"}).SignedString(key)
	badRole, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"iss": "maach", "sub": userID.String(), "sid": sessionID.String(), "role": "root", "exp": time.Now().Add(time.Hour).Unix()}).SignedString(key)

	var seen auth.Principal
	protected := auth.Authenticate(tokens)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen, _ = auth.PrincipalFrom(r.Context())
		w.WriteHeader(http.StatusNoContent)
	}))
	call := func(h http.Handler, header string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		if header != "" {
			req.Header.Set("Authorization", header)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	t.Run("a valid token reaches the handler with its principal", func(t *testing.T) {
		rec := call(protected, "Bearer "+valid)
		if rec.Code != http.StatusNoContent {
			t.Fatalf("got %d %s", rec.Code, rec.Body)
		}
		if seen.UserID != userID || seen.Role != auth.RoleVendor || seen.SessionID != sessionID {
			t.Fatalf("principal = %+v", seen)
		}
		if rec := call(protected, "bearer "+valid); rec.Code != http.StatusNoContent {
			t.Fatalf("scheme should be case-insensitive, got %d", rec.Code)
		}
	})

	rejected := map[string]string{
		"no header":                    "",
		"wrong scheme":                 "Basic " + valid,
		"empty token":                  "Bearer ",
		"garbage":                      "Bearer not.a.jwt",
		"expired":                      "Bearer " + expired,
		"signed with another secret":   "Bearer " + otherKey,
		"signed with the otp key":      "Bearer " + otpKey,
		"alg none":                     "Bearer " + unsigned,
		"unexpected algorithm (HS512)": "Bearer " + hs512,
		"wrong issuer":                 "Bearer " + wrongIssuer,
		"no expiry":                    "Bearer " + noExpiry,
		"unknown role":                 "Bearer " + badRole,
		"tampered payload":             "Bearer " + tamper(valid),
	}
	for name, header := range rejected {
		t.Run("rejects "+name, func(t *testing.T) {
			rec := call(protected, header)
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("got %d, want 401", rec.Code)
			}
			if rec.Header().Get("WWW-Authenticate") == "" {
				t.Error("401 without a WWW-Authenticate header")
			}
			var body httpx.ErrorBody
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Error.Code != "unauthorized" {
				t.Fatalf("body = %s", rec.Body)
			}
		})
	}

	t.Run("RequireRole", func(t *testing.T) {
		ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
		vendorOnly := auth.Authenticate(tokens)(auth.RequireRole(auth.RoleVendor, auth.RoleAdmin)(ok))
		adminOnly := auth.Authenticate(tokens)(auth.RequireRole(auth.RoleAdmin)(ok))

		if rec := call(vendorOnly, "Bearer "+valid); rec.Code != http.StatusNoContent {
			t.Fatalf("vendor on a vendor route: %d", rec.Code)
		}
		rec := call(adminOnly, "Bearer "+valid)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("vendor on an admin route: %d, want 403", rec.Code)
		}
		if rec := call(auth.RequireRole(auth.RoleAdmin)(ok), ""); rec.Code != http.StatusUnauthorized {
			t.Fatalf("RequireRole without Authenticate: %d, want 401", rec.Code)
		}
	})

	t.Run("the user id is attached to the access log", func(t *testing.T) {
		core, logs := observer.New(zapcore.DebugLevel)
		h := httpx.AccessLog(zap.New(core))(protected)
		call(h, "Bearer "+valid)
		entries := logs.FilterMessage("http request").All()
		if len(entries) != 1 || entries[0].ContextMap()["user_id"] != userID.String() {
			t.Fatalf("access log = %v", entries)
		}
	})
}

// tamper flips the role inside a signed token without re-signing it.
func tamper(token string) string {
	parts := strings.Split(token, ".")
	parts[1] = strings.Replace(parts[1], parts[1][:4], "AAAA", 1)
	return strings.Join(parts, ".")
}

func TestDeriveKeyIsPurposeSpecific(t *testing.T) {
	a, b := auth.DeriveKey(testSecret, "access-token"), auth.DeriveKey(testSecret, "otp")
	if bytes.Equal(a, b) {
		t.Fatal("different purposes produced the same key")
	}
	if !bytes.Equal(a, auth.DeriveKey(testSecret, "access-token")) {
		t.Fatal("derivation is not deterministic")
	}
	if len(a) != sha256.Size {
		t.Fatalf("key length = %d", len(a))
	}
}
