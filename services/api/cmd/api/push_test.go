package main

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/jackc/pgx/v5/pgxpool"
	goredis "github.com/redis/go-redis/v9"
	"go.uber.org/zap"
	"golang.org/x/crypto/hkdf"

	"maach/services/api/internal/orders"
	"maach/services/api/internal/platform/dbtest"
	"maach/services/api/internal/push"
)

const pushSubject = "mailto:push@maach.test"

// pushRig is Web Push as a test sees it: this installation's keys, a stand-in
// for the browser makers' push services, and, once started, the queue and the
// worker that sends.
type pushRig struct {
	t       *testing.T
	pool    *pgxpool.Pool
	rdb     *goredis.Client
	log     *zap.Logger
	keys    push.Keys
	service *httptest.Server
	handler *push.Handler

	mu       sync.Mutex
	queue    *push.Queue
	browsers map[string]*browser // by endpoint path
}

func newPushRig(t *testing.T, pool *pgxpool.Pool, rdb *goredis.Client, log *zap.Logger) *pushRig {
	t.Helper()
	keys, err := push.NewKeys()
	if err != nil {
		t.Fatal(err)
	}
	p := &pushRig{t: t, pool: pool, rdb: rdb, log: log, keys: keys, browsers: map[string]*browser{}}
	p.service = httptest.NewTLSServer(http.HandlerFunc(p.receive))
	t.Cleanup(p.service.Close)
	// The stand-in is the one push service this installation knows.
	host := strings.TrimPrefix(p.service.URL, "https://")
	p.handler = push.NewHandler(push.NewSubscriptions(pool, keys, []string{host}), log)
	return p
}

// notified is what order steps call. Until the queue is started it does
// nothing, as on an installation without push.
func (p *pushRig) notified(ctx context.Context, ids []uuid.UUID) {
	p.mu.Lock()
	queue := p.queue
	p.mu.Unlock()
	if queue != nil {
		queue.Notified(ctx, ids)
	}
}

// queueUp makes order steps queue their notifications, in a queue of this
// test's own. Nothing is sent until work is called.
func (p *pushRig) queueUp() {
	p.t.Helper()
	name := "push-test-" + uuid.NewString()
	queue := push.NewQueue(p.rdb, name, p.log)
	p.mu.Lock()
	p.queue = queue
	p.mu.Unlock()
	p.t.Cleanup(func() {
		ctx := context.Background()
		if err := asynq.NewInspectorFromRedisClient(p.rdb).DeleteQueue(name, true); err != nil {
			p.t.Logf("could not remove the test's push queue: %v", err)
		}
		// Deleting a queue leaves its counters behind. Redis is shared by
		// every test run, so take those too.
		keys, err := p.rdb.Keys(ctx, "asynq:{"+name+"}:*").Result()
		if err == nil && len(keys) > 0 {
			err = p.rdb.Del(ctx, keys...).Err()
		}
		if err != nil {
			p.t.Logf("could not remove the test's push counters: %v", err)
		}
	})
}

// work starts a worker on the queue, impatient about polling and retrying.
func (p *pushRig) work() {
	p.t.Helper()
	p.mu.Lock()
	queue := p.queue
	p.mu.Unlock()
	worker := push.NewWorker(p.pool, p.rdb, push.WorkerOptions{
		Keys: p.keys, Subject: pushSubject, Queue: queue,
		HTTPClient: p.service.Client(), PollEvery: 20 * time.Millisecond,
		RetryAfter: func(int) time.Duration { return 50 * time.Millisecond },
	}, p.log)
	if err := worker.Start(); err != nil {
		p.t.Fatal(err)
	}
	p.t.Cleanup(worker.Shutdown)
}

func (p *pushRig) start() {
	p.t.Helper()
	p.queueUp()
	p.work()
}

// delivery is one request the stand-in push service received.
type delivery struct {
	header http.Header
	body   []byte
}

// hangUp, lined up as an answer, makes the push service drop the connection
// without answering.
const hangUp = -1

// receive is the stand-in push service. It answers 201, as real ones do,
// unless the browser's test has lined up something else.
func (p *pushRig) receive(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	p.mu.Lock()
	b := p.browsers[r.URL.Path]
	status := http.StatusCreated
	var hold chan struct{}
	if b != nil && len(b.answers) > 0 {
		status, b.answers = b.answers[0], b.answers[1:]
	}
	if b != nil {
		hold, b.hold = b.hold, nil
	}
	p.mu.Unlock()
	if b == nil {
		http.Error(w, "no such subscription", http.StatusNotFound)
		return
	}
	b.got <- delivery{header: r.Header.Clone(), body: body}
	if hold != nil {
		select {
		case <-hold:
		case <-time.After(10 * time.Second):
		}
	}
	if status == hangUp {
		if conn, _, err := w.(http.Hijacker).Hijack(); err == nil {
			_ = conn.Close()
		}
		return
	}
	w.WriteHeader(status)
}

// browser is a browser that has subscribed: the keys it made for itself and
// the endpoint its push service gave it.
type browser struct {
	rig      *pushRig
	key      *ecdh.PrivateKey
	auth     []byte
	endpoint string
	answers  []int
	// hold, if set, makes the push service wait for it to close before it
	// answers this browser's next message.
	hold chan struct{}
	got  chan delivery
}

func (p *pushRig) browser() *browser {
	p.t.Helper()
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		p.t.Fatal(err)
	}
	b := &browser{rig: p, key: key, auth: make([]byte, 16), got: make(chan delivery, 32)}
	if _, err := rand.Read(b.auth); err != nil {
		p.t.Fatal(err)
	}
	path := "/send/" + uuid.NewString()
	b.endpoint = p.service.URL + path
	p.mu.Lock()
	p.browsers[path] = b
	p.mu.Unlock()
	return b
}

// answering lines up the statuses the push service gives this browser's next
// messages, in order. After them it goes back to 201.
func (b *browser) answering(statuses ...int) *browser {
	b.rig.mu.Lock()
	b.answers = statuses
	b.rig.mu.Unlock()
	return b
}

// subscription is the body a browser's PushSubscription sends to the API.
func (b *browser) subscription() map[string]any {
	return map[string]any{
		"endpoint": b.endpoint,
		"keys": map[string]any{
			"p256dh": base64.RawURLEncoding.EncodeToString(b.key.PublicKey().Bytes()),
			"auth":   base64.RawURLEncoding.EncodeToString(b.auth),
		},
	}
}

// next waits for the browser's next message.
func (b *browser) next() delivery {
	b.rig.t.Helper()
	select {
	case d := <-b.got:
		return d
	case <-time.After(10 * time.Second):
		b.rig.t.Fatal("no push arrived")
		return delivery{}
	}
}

// quiet fails if a message arrives within d.
func (b *browser) quiet(d time.Duration) {
	b.rig.t.Helper()
	select {
	case got := <-b.got:
		b.rig.t.Fatalf("an unexpected push arrived: %s", b.read(got).Title)
	case <-time.After(d):
	}
}

func hkdfBytes(t *testing.T, secret, salt, info []byte, n int) []byte {
	t.Helper()
	out := make([]byte, n)
	if _, err := io.ReadFull(hkdf.New(sha256.New, secret, salt, info), out); err != nil {
		t.Fatal(err)
	}
	return out
}

// read decrypts a message the way a browser does (RFC 8291), with nothing
// borrowed from the code that encrypted it.
func (b *browser) read(d delivery) push.Message {
	t := b.rig.t
	t.Helper()
	if enc := d.header.Get("Content-Encoding"); enc != "aes128gcm" {
		t.Fatalf("Content-Encoding = %q, want aes128gcm", enc)
	}
	// RFC 8188 header: salt (16), record size (4), key id length (1), key id.
	// For Web Push the key id is the sender's one-time public key.
	if len(d.body) < 21 {
		t.Fatalf("a body of %d bytes is too short to be a message", len(d.body))
	}
	salt, idLen := d.body[:16], int(d.body[20])
	if len(d.body) < 21+idLen {
		t.Fatal("the message's key id runs past its end")
	}
	senderKey, sealed := d.body[21:21+idLen], d.body[21+idLen:]
	sender, err := ecdh.P256().NewPublicKey(senderKey)
	if err != nil {
		t.Fatalf("the sender's key: %v", err)
	}
	shared, err := b.key.ECDH(sender)
	if err != nil {
		t.Fatal(err)
	}
	info := append([]byte("WebPush: info\x00"), b.key.PublicKey().Bytes()...)
	info = append(info, senderKey...)
	ikm := hkdfBytes(t, shared, b.auth, info, 32)
	contentKey := hkdfBytes(t, ikm, salt, []byte("Content-Encoding: aes128gcm\x00"), 16)
	nonce := hkdfBytes(t, ikm, salt, []byte("Content-Encoding: nonce\x00"), 12)
	block, err := aes.NewCipher(contentKey)
	if err != nil {
		t.Fatal(err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := gcm.Open(nil, nonce, sealed, nil)
	if err != nil {
		t.Fatalf("the message does not decrypt with this browser's keys: %v", err)
	}
	// The text is followed by a delimiter, 2 in the last record, and zeros.
	plain = bytes.TrimRight(plain, "\x00")
	if len(plain) == 0 || plain[len(plain)-1] != 2 {
		t.Fatal("the message does not end in the last-record delimiter")
	}
	var m push.Message
	if err := json.Unmarshal(plain[:len(plain)-1], &m); err != nil {
		t.Fatalf("the message is not JSON: %v\n%s", err, plain)
	}
	return m
}

// signedByUs checks the VAPID header (RFC 8292): a token signed by this
// installation's key, addressed to the push service it was sent to.
func (p *pushRig) signedByUs(d delivery) {
	p.t.Helper()
	rest, ok := strings.CutPrefix(d.header.Get("Authorization"), "vapid t=")
	token, key, found := strings.Cut(rest, ", k=")
	if !ok || !found {
		p.t.Fatalf("Authorization = %q, want a vapid header", d.header.Get("Authorization"))
	}
	if key != p.keys.Public {
		p.t.Errorf("the header names key %s, not this installation's", key)
	}
	point, err := base64.RawURLEncoding.DecodeString(p.keys.Public)
	if err != nil || len(point) != 65 {
		p.t.Fatalf("public key: %v", err)
	}
	public := &ecdsa.PublicKey{Curve: elliptic.P256(), X: new(big.Int).SetBytes(point[1:33]), Y: new(big.Int).SetBytes(point[33:])}
	claims := jwt.MapClaims{}
	if _, err := jwt.ParseWithClaims(token, claims, func(*jwt.Token) (any, error) { return public, nil },
		jwt.WithValidMethods([]string{"ES256"}), jwt.WithAudience(p.service.URL), jwt.WithSubject(pushSubject),
		jwt.WithExpirationRequired()); err != nil {
		p.t.Fatalf("the VAPID token: %v", err)
	}
	// A push service refuses a token that is good for more than a day.
	if exp, _ := claims.GetExpirationTime(); exp.After(time.Now().Add(24 * time.Hour)) {
		p.t.Errorf("the token expires %v, more than a day away", exp)
	}
}

func (a *app) subscribe(token string, b *browser) result {
	a.t.Helper()
	return a.call(http.MethodPost, "/v1/me/push-subscriptions", token, b.subscription())
}

func (a *app) subscribed(token string, b *browser) *browser {
	a.t.Helper()
	if res := a.subscribe(token, b); res.status != http.StatusNoContent {
		a.t.Fatalf("subscribe: %d %s", res.status, res.raw)
	}
	return b
}

func (a *app) unsubscribe(token, endpoint string) result {
	a.t.Helper()
	return a.call(http.MethodDelete, "/v1/me/push-subscriptions?endpoint="+url.QueryEscape(endpoint), token, nil)
}

// subscriptionsOf counts the browsers the account with this phone is notified on.
func (a *app) subscriptionsOf(phone string) int {
	a.t.Helper()
	return a.count(`SELECT count(*) FROM push_subscriptions p JOIN users u ON u.id = p.user_id WHERE u.phone = $1`, phone)
}

func TestSubscribingABrowser(t *testing.T) {
	a := newApp(t)
	phone := dbtest.RandomPhone(t)
	me := a.signIn(phone, "customer")

	t.Run("anyone may ask for the key a browser subscribes with", func(t *testing.T) {
		res := a.call(http.MethodGet, "/v1/push/key", "", nil)
		var body push.KeyResponse
		res.into(t, &body)
		if res.status != http.StatusOK || body.PublicKey != a.push.keys.Public {
			t.Fatalf("key: %d %s", res.status, res.raw)
		}
		point, err := base64.RawURLEncoding.DecodeString(body.PublicKey)
		if err != nil {
			t.Fatalf("the key is not unpadded base64url: %v", err)
		}
		if _, err := ecdh.P256().NewPublicKey(point); err != nil {
			t.Errorf("the key is not a P-256 point: %v", err)
		}
		if cc := res.header.Get("Cache-Control"); !strings.Contains(cc, "max-age=") {
			t.Errorf("Cache-Control = %q, want the key cacheable", cc)
		}
	})

	laptop := a.push.browser()
	t.Run("a browser subscribes, and subscribing again changes nothing", func(t *testing.T) {
		for range 2 {
			res := a.callWith(http.MethodPost, "/v1/me/push-subscriptions", me, laptop.subscription(),
				map[string]string{"User-Agent": "  Mozilla/5.0 (X11; Linux) Firefox/133.0  "})
			if res.status != http.StatusNoContent || len(res.raw) != 0 {
				t.Fatalf("subscribe: %d %s", res.status, res.raw)
			}
		}
		if n := a.subscriptionsOf(phone); n != 1 {
			t.Fatalf("%d subscriptions after subscribing twice, want 1", n)
		}
		var p256dh, auth, agent string
		if err := a.pool.QueryRow(context.Background(),
			`SELECT p256dh, auth, user_agent FROM push_subscriptions WHERE endpoint = $1`, laptop.endpoint).Scan(&p256dh, &auth, &agent); err != nil {
			t.Fatal(err)
		}
		if p256dh != laptop.subscription()["keys"].(map[string]any)["p256dh"] || len(auth) != 22 || agent != "Mozilla/5.0 (X11; Linux) Firefox/133.0" {
			t.Errorf("stored %q %q %q", p256dh, auth, agent)
		}
	})

	t.Run("keys with base64 padding are taken and stored without it", func(t *testing.T) {
		b := a.push.browser()
		body := b.subscription()
		body["keys"] = map[string]any{
			"p256dh": base64.URLEncoding.EncodeToString(b.key.PublicKey().Bytes()),
			"auth":   base64.URLEncoding.EncodeToString(b.auth),
		}
		if res := a.call(http.MethodPost, "/v1/me/push-subscriptions", me, body); res.status != http.StatusNoContent {
			t.Fatalf("subscribe with padded keys: %d %s", res.status, res.raw)
		}
		if n := a.count(`SELECT count(*) FROM push_subscriptions WHERE endpoint = $1 AND p256dh !~ '=' AND auth !~ '='`, b.endpoint); n != 1 {
			t.Error("the keys were not stored unpadded")
		}
		if res := a.unsubscribe(me, b.endpoint); res.status != http.StatusNoContent {
			t.Fatalf("unsubscribe: %d", res.status)
		}
	})

	t.Run("a browser someone else signs in on becomes theirs", func(t *testing.T) {
		otherPhone := dbtest.RandomPhone(t)
		other := a.signIn(otherPhone, "customer")
		a.subscribed(other, laptop)
		if mine, theirs := a.subscriptionsOf(phone), a.subscriptionsOf(otherPhone); mine != 0 || theirs != 1 {
			t.Fatalf("after the other person subscribed the same browser: mine %d, theirs %d; want 0 and 1", mine, theirs)
		}

		// It is theirs now: the first person cannot remove it.
		if res := a.unsubscribe(me, laptop.endpoint); res.status != http.StatusNoContent {
			t.Fatalf("unsubscribing a browser that is not mine: %d, want 204 all the same", res.status)
		}
		if a.subscriptionsOf(otherPhone) != 1 {
			t.Fatal("one account removed another's subscription")
		}
		if res := a.unsubscribe(other, laptop.endpoint); res.status != http.StatusNoContent || a.subscriptionsOf(otherPhone) != 0 {
			t.Fatalf("unsubscribe: %d, %d left", res.status, a.subscriptionsOf(otherPhone))
		}
		// Gone already is still gone.
		if res := a.unsubscribe(other, laptop.endpoint); res.status != http.StatusNoContent {
			t.Errorf("unsubscribing twice: %d, want 204", res.status)
		}
	})

	t.Run("only the most recent ten browsers are kept", func(t *testing.T) {
		first := a.subscribed(me, a.push.browser())
		for range push.MaxSubscriptionsPerUser {
			a.subscribed(me, a.push.browser())
		}
		if n := a.subscriptionsOf(phone); n != push.MaxSubscriptionsPerUser {
			t.Errorf("%d subscriptions, want %d", n, push.MaxSubscriptionsPerUser)
		}
		if a.count(`SELECT count(*) FROM push_subscriptions WHERE endpoint = $1`, first.endpoint) != 0 {
			t.Error("the browser heard from longest ago was kept")
		}
	})
}

func TestSubscriptionsThatAreRefused(t *testing.T) {
	a := newApp(t)
	phone := dbtest.RandomPhone(t)
	me := a.signIn(phone, "customer")
	good := a.push.browser()
	serviceHost := strings.TrimPrefix(a.push.service.URL, "https://")

	if res := a.subscribe("", good); res.status != http.StatusUnauthorized {
		t.Errorf("without a token: %d, want 401", res.status)
	}
	if res := a.unsubscribe("", good.endpoint); res.status != http.StatusUnauthorized {
		t.Errorf("unsubscribing without a token: %d, want 401", res.status)
	}
	if res := a.call(http.MethodDelete, "/v1/me/push-subscriptions", me, nil); res.status != http.StatusUnprocessableEntity {
		t.Errorf("unsubscribing nothing in particular: %d, want 422", res.status)
	}

	// The endpoint is a URL the worker will post to. Only the push services.
	hostOnly, _, _ := strings.Cut(serviceHost, ":")
	for name, endpoint := range map[string]string{
		"somebody's own server":         "https://collector.example.com/send/abc",
		"the cloud metadata address":    "https://169.254.169.254/latest/meta-data/",
		"plain http":                    "http://" + serviceHost + "/send/abc",
		"the push service, wrong port":  "https://" + hostOnly + ":1/send/abc",
		"the push service as user info": "https://" + serviceHost + "@collector.example.com/send/abc",
		"a host that ends like ours":    "https://evil-" + serviceHost + "/send/abc",
		"not a URL":                     "send/abc",
	} {
		body := with(good.subscription(), map[string]any{"endpoint": endpoint})
		res := a.call(http.MethodPost, "/v1/me/push-subscriptions", me, body)
		if res.status != http.StatusUnprocessableEntity || res.errorBody(t).Code != "push_endpoint_not_allowed" {
			t.Errorf("%s: %d %s, want 422 push_endpoint_not_allowed", name, res.status, res.raw)
		}
	}

	offCurve := append([]byte{4}, bytes.Repeat([]byte{1}, 64)...)
	b64 := base64.RawURLEncoding.EncodeToString
	goodKey := b64(good.key.PublicKey().Bytes())
	for name, keys := range map[string]map[string]any{
		"a point that is not on the curve": {"p256dh": b64(offCurve), "auth": b64(good.auth)},
		"a compressed point":               {"p256dh": b64(compressed(good.key)), "auth": b64(good.auth)},
		"a short key":                      {"p256dh": goodKey[:40], "auth": b64(good.auth)},
		"a 15-byte secret":                 {"p256dh": goodKey, "auth": b64(good.auth[:15])},
		"a 17-byte secret":                 {"p256dh": goodKey, "auth": b64(append(good.auth, 0))},
		"keys that are not base64":         {"p256dh": "!!!", "auth": "???"},
	} {
		res := a.call(http.MethodPost, "/v1/me/push-subscriptions", me, with(good.subscription(), map[string]any{"keys": keys}))
		if res.status != http.StatusUnprocessableEntity || res.errorBody(t).Code != "push_keys_invalid" {
			t.Errorf("%s: %d %s, want 422 push_keys_invalid", name, res.status, res.raw)
		}
	}

	for name, body := range map[string]map[string]any{
		"no endpoint": {"keys": good.subscription()["keys"]},
		"no keys":     {"endpoint": good.endpoint},
		"an endpoint too long to be one": with(good.subscription(),
			map[string]any{"endpoint": a.push.service.URL + "/send/" + strings.Repeat("a", 2100)}),
	} {
		res := a.call(http.MethodPost, "/v1/me/push-subscriptions", me, body)
		if res.status != http.StatusUnprocessableEntity || res.errorBody(t).Code != "validation_failed" {
			t.Errorf("%s: %d %s, want 422 validation_failed", name, res.status, res.raw)
		}
	}
	if n := a.subscriptionsOf(phone); n != 0 {
		t.Errorf("%d subscriptions were kept from refused requests", n)
	}
}

// compressed returns a key's public point in the 33-byte form, which is a
// valid encoding of the point but not the one Web Push uses.
func compressed(key *ecdh.PrivateKey) []byte {
	point := key.PublicKey().Bytes() // 4, X (32 bytes), Y (32 bytes)
	return append([]byte{2 + point[64]&1}, point[1:33]...)
}

func TestWithoutKeysThereIsNoPush(t *testing.T) {
	a := newApp(t, func(d *routerDeps) { d.push = nil })
	me := a.customer()
	if res := a.call(http.MethodGet, "/v1/push/key", "", nil); res.status != http.StatusNotFound {
		t.Errorf("key: %d, want 404", res.status)
	}
	if res := a.subscribe(me, a.push.browser()); res.status != http.StatusNotFound && res.status != http.StatusMethodNotAllowed {
		t.Errorf("subscribe: %d, want no such route", res.status)
	}
}

func TestOrderStepsReachTheOtherSidesBrowsers(t *testing.T) {
	m := newMarket(t)
	a := m.a
	a.push.start()
	stall := a.subscribed(m.vendor, a.push.browser())
	phone := a.subscribed(m.customer, a.push.browser())
	tablet := a.subscribed(m.customer, a.push.browser())

	o := m.placed()

	got := stall.next()
	msg := stall.read(got)
	var data struct {
		Audience string    `json:"audience"`
		OrderID  uuid.UUID `json:"order_id"`
		Status   string    `json:"status"`
	}
	if err := json.Unmarshal(msg.Data, &data); err != nil {
		t.Fatal(err)
	}
	if msg.Kind != orders.NoticePlaced || msg.Title != "New order "+o.Number || msg.Body == "" ||
		data.Audience != orders.AudienceStore || data.OrderID != o.ID || data.Status != "placed" {
		t.Errorf("the store's browser was told %+v %+v", msg, data)
	}
	// What was pushed is what is in the inbox.
	inbox := a.notices(m.vendor, "")
	if len(inbox.Items) != 1 || inbox.Items[0].ID != msg.ID || !inbox.Items[0].CreatedAt.Equal(msg.CreatedAt) {
		t.Errorf("pushed %s, inbox has %v", msg.ID, titles(inbox))
	}

	a.push.signedByUs(got)
	if ttl, err := strconv.Atoi(got.header.Get("TTL")); err != nil || ttl < 3500 || ttl > 3600 {
		t.Errorf("TTL = %q, want what is left of an hour", got.header.Get("TTL"))
	}
	if u := got.header.Get("Urgency"); u != "high" {
		t.Errorf("Urgency = %q, want high", u)
	}

	// The customer placed it; their browsers hear nothing of it.
	phone.quiet(300 * time.Millisecond)
	tablet.quiet(0)

	if _, res := m.act(o, "vendor", "accept"); res.status != http.StatusOK {
		t.Fatalf("accept: %d", res.status)
	}
	for name, b := range map[string]*browser{"phone": phone, "tablet": tablet} {
		if msg := b.read(b.next()); msg.Kind != orders.NoticeAccepted || msg.Title != "Order accepted" {
			t.Errorf("the customer's %s was told %+v", name, msg)
		}
	}
	stall.quiet(300 * time.Millisecond)

	t.Run("a browser that was switched off hears no more", func(t *testing.T) {
		if res := a.unsubscribe(m.customer, tablet.endpoint); res.status != http.StatusNoContent {
			t.Fatalf("unsubscribe: %d", res.status)
		}
		if _, res := m.act(o, "vendor", "preparing"); res.status != http.StatusOK {
			t.Fatalf("preparing: %d", res.status)
		}
		if msg := phone.read(phone.next()); msg.Kind != orders.NoticePreparing {
			t.Errorf("the phone was told %+v", msg)
		}
		tablet.quiet(300 * time.Millisecond)
	})
}

func TestBrowsersThatAreGoneAreForgotten(t *testing.T) {
	for _, status := range []int{http.StatusGone, http.StatusNotFound} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			m := newMarket(t)
			a := m.a
			a.push.start()
			gone := a.subscribed(m.vendor, a.push.browser()).answering(status)
			here := a.subscribed(m.vendor, a.push.browser())

			first := m.placed()
			gone.next()
			if msg := here.read(here.next()); msg.Title != "New order "+first.Number {
				t.Errorf("the browser that is still there was told %+v", msg)
			}
			// The answer is acted on after the request; wait for it to show.
			deadline := time.Now().Add(5 * time.Second)
			for a.count(`SELECT count(*) FROM push_subscriptions WHERE endpoint = $1`, gone.endpoint) != 0 {
				if time.Now().After(deadline) {
					t.Fatalf("the subscription the push service answered %d for was kept", status)
				}
				time.Sleep(20 * time.Millisecond)
			}

			second := m.placed()
			if msg := here.read(here.next()); msg.Title != "New order "+second.Number {
				t.Errorf("second order: %+v", msg)
			}
			gone.quiet(300 * time.Millisecond)
		})
	}
}

func TestAPushServiceInTrouble(t *testing.T) {
	t.Run("busy or down, it is tried again until it takes the message", func(t *testing.T) {
		m := newMarket(t)
		a := m.a
		a.push.start()
		slow := a.subscribed(m.vendor, a.push.browser()).answering(http.StatusServiceUnavailable, http.StatusTooManyRequests, hangUp)
		fine := a.subscribed(m.vendor, a.push.browser())
		o := m.placed()

		var last push.Message
		for range 4 {
			last = slow.read(slow.next())
		}
		if last.Title != "New order "+o.Number {
			t.Errorf("fourth attempt carried %+v", last)
		}
		slow.quiet(400 * time.Millisecond)
		// The other browser's message was not sent again with each retry.
		fine.next()
		fine.quiet(0)
		if n := a.count(`SELECT count(*) FROM push_subscriptions WHERE endpoint = $1`, slow.endpoint); n != 1 {
			t.Error("a subscription was dropped because its push service was busy")
		}
		if failures := a.logs.FilterMessage("push job failed").Len(); failures != 3 {
			t.Errorf("%d failed attempts were logged, want 3", failures)
		}
		a.noEndpointInLogs()
	})

	t.Run("a message it says is wrong is not sent again, and the browser is kept", func(t *testing.T) {
		m := newMarket(t)
		a := m.a
		a.push.start()
		b := a.subscribed(m.vendor, a.push.browser()).answering(http.StatusBadRequest, http.StatusForbidden)
		m.placed()
		b.next()
		b.quiet(400 * time.Millisecond)
		if n := a.count(`SELECT count(*) FROM push_subscriptions WHERE endpoint = $1`, b.endpoint); n != 1 {
			t.Error("the subscription was dropped over a refused message")
		}
		a.noEndpointInLogs()
	})
}

// noEndpointInLogs fails if anything logged carries a push endpoint. An
// endpoint is a secret between a browser and us.
func (a *app) noEndpointInLogs() {
	a.t.Helper()
	for _, entry := range a.logs.All() {
		line := entry.Message
		for _, f := range entry.Context {
			line += " " + f.String
			if err, ok := f.Interface.(error); ok {
				line += " " + err.Error()
			}
		}
		if strings.Contains(line, "/send/") {
			a.t.Errorf("a log line carries a push endpoint: %s", line)
		}
	}
}

func TestABrowserThatChangesHandsMidDelivery(t *testing.T) {
	m := newMarket(t)
	a := m.a
	a.push.start()

	// The store's owner is notified on a shared browser. The push service is
	// slow with the first message and then says to try again.
	shared := a.push.browser().answering(http.StatusServiceUnavailable)
	release := make(chan struct{})
	shared.hold = release
	a.subscribed(m.vendor, shared)
	m.placed()
	shared.next()

	// While that message waits to be retried, a customer signs in on the
	// same browser. The retry must not show them the store's news.
	a.subscribed(m.customer, shared)
	close(release)
	shared.quiet(500 * time.Millisecond)
}

func TestOldNoticesAreNotPushed(t *testing.T) {
	m := newMarket(t)
	a := m.a
	a.push.queueUp()
	stall := a.subscribed(m.vendor, a.push.browser())

	// Two orders are queued while no worker runs. One of them waits past the
	// hour a notice is worth pushing for.
	stale := m.placed()
	fresh := m.placed()
	if _, err := a.pool.Exec(context.Background(),
		`UPDATE notifications SET created_at = now() - interval '61 minutes' WHERE data ->> 'order_id' = $1`, stale.ID.String()); err != nil {
		t.Fatal(err)
	}
	a.push.work()

	if msg := stall.read(stall.next()); msg.Title != "New order "+fresh.Number {
		t.Errorf("pushed %q, want only the fresh order's notice", msg.Title)
	}
	stall.quiet(400 * time.Millisecond)

	t.Run("a notice part of the way through its hour is held that much less", func(t *testing.T) {
		a.push.mu.Lock()
		a.push.queue = nil // hold the next order's notice back
		a.push.mu.Unlock()
		o := m.placed()
		var id uuid.UUID
		if err := a.pool.QueryRow(context.Background(),
			`UPDATE notifications SET created_at = now() - interval '40 minutes' WHERE data ->> 'order_id' = $1 RETURNING id`,
			o.ID.String()).Scan(&id); err != nil {
			t.Fatal(err)
		}
		a.push.queueUp()
		a.push.work()
		a.push.notified(context.Background(), []uuid.UUID{id})
		got := stall.next()
		if ttl, err := strconv.Atoi(got.header.Get("TTL")); err != nil || ttl < 1100 || ttl > 1200 {
			t.Errorf("TTL = %q, want the twenty minutes that are left", got.header.Get("TTL"))
		}
	})
}
