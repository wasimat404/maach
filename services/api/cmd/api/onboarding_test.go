package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	goredis "github.com/redis/go-redis/v9"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"maach/services/api/internal/addresses"
	"maach/services/api/internal/admin"
	"maach/services/api/internal/auth"
	"maach/services/api/internal/catalog"
	"maach/services/api/internal/inventory"
	"maach/services/api/internal/notifications"
	"maach/services/api/internal/orders"
	"maach/services/api/internal/platform/config"
	"maach/services/api/internal/platform/dbtest"
	"maach/services/api/internal/platform/httpx"
	"maach/services/api/internal/platform/redis"
	"maach/services/api/internal/platform/storage"
	"maach/services/api/internal/saved"
	"maach/services/api/internal/storefront"
	"maach/services/api/internal/vendors"
)

// smsInbox stands in for the SMS provider; everything else in these tests is
// the real router, Postgres and Redis.
type smsInbox struct {
	mu    sync.Mutex
	codes map[string]string
}

func (s *smsInbox) SendOTP(_ context.Context, phone, code string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.codes == nil {
		s.codes = map[string]string{}
	}
	s.codes[phone] = code
	return nil
}

type app struct {
	t    *testing.T
	pool *pgxpool.Pool
	rdb  *goredis.Client
	// cacheNamespace prefixes this test's storefront cache entries.
	cacheNamespace string
	inbox          *smsInbox
	logs           *observer.ObservedLogs
	h              http.Handler
	// now is the clock stores open and close by. Tests move it.
	now    time.Time
	hub    *orders.Hub
	orders *orders.Service
	// storefront is held so that a test can make it forget what it has read.
	storefront *storefront.Service
	push       *pushRig
	// media is the bucket review photographs are kept in.
	media *storage.Bucket
}

// newApp builds the API as the server does, against this test's own database.
// change, if given, alters what the router is built from.
func newApp(t *testing.T, change ...func(*routerDeps)) *app {
	t.Helper()
	pool := dbtest.NewMigratedPool(t)
	rdb := dbtest.NewRedis(t)
	core, logs := observer.New(zap.InfoLevel)
	log := zap.New(core)
	// A 500 tells the test nothing; the cause is in the server's error log.
	t.Cleanup(func() {
		if !t.Failed() {
			return
		}
		for _, entry := range logs.FilterLevelExact(zap.ErrorLevel).All() {
			t.Logf("server error log: %s %v", entry.Message, entry.ContextMap())
		}
	})
	inbox := &smsInbox{}
	tokens := auth.NewTokens(auth.DeriveKey(testSecret, "access-token"), auth.AccessTTL)
	// Tests share one Redis while each has its own database, so each gets its
	// own corner of it for what it caches and what it counts.
	cacheNamespace := "test-" + uuid.NewString() + ":"
	limiter := redis.NewLimiter(rdb, cacheNamespace)
	authSvc := auth.NewService(pool,
		auth.NewOTPStore(rdb, auth.DeriveKey(testSecret, "otp"), auth.OTPTTL),
		limiter, inbox, tokens, auth.NewDevices(auth.DeriveKey(testSecret, "device")), 1_000_000, log)
	documents := vendors.NewDocuments(pool, dbtest.NewBucket(t), limiter, log)
	catalogSvc := catalog.NewService(pool)
	// Tests have one database, so browsing reads from the same pool.
	// A bucket of its own for review photographs, as in production.
	media := dbtest.NewBucket(t)
	photos := orders.NewPhotos(media, limiter, log)
	storefrontSvc := storefront.NewService(pool, catalogSvc, redis.NewCache(rdb, cacheNamespace, log), photos, log)

	a := &app{t: t, pool: pool, rdb: rdb, cacheNamespace: cacheNamespace, inbox: inbox, logs: logs, now: time.Now(), media: media}
	clock := func() time.Time { return a.now }

	// The order hub runs for the life of the test, as it does for the life of
	// the server, and is subscribed before any test code can place an order.
	hubCtx, stopHub := context.WithCancel(context.Background())
	a.hub = orders.NewHub(rdb, cacheNamespace, log)
	hubDone := make(chan struct{})
	go func() { defer close(hubDone); a.hub.Run(hubCtx) }()
	t.Cleanup(func() { stopHub(); <-hubDone })
	select {
	case <-a.hub.Ready():
	case <-time.After(10 * time.Second):
		t.Fatal("the order hub did not subscribe")
	}
	a.push = newPushRig(t, pool, rdb, log)
	a.storefront = storefrontSvc
	a.orders = newOrders(pool, a.hub, storefrontSvc, a.push.notified, photos, log, clock)
	deps := routerDeps{
		log:          log,
		webOrigin:    testOrigin,
		tokens:       tokens,
		auth:         auth.NewHandler(authSvc, log, true, 0),
		vendors:      vendors.NewHandler(vendors.NewService(pool), documents, log),
		addresses:    addresses.NewHandler(addresses.NewService(pool), log),
		inbox:        notifications.NewHandler(notifications.NewService(pool, clock), log),
		saved:        saved.NewHandler(saved.NewService(pool), log),
		push:         a.push.handler,
		catalog:      catalog.NewHandler(catalogSvc, log),
		catalogAdmin: catalog.NewHandler(catalogSvc, log),
		storefront:   storefront.NewHandler(storefrontSvc, log, clock),
		inventory:    inventory.NewHandler(inventory.NewService(pool, catalogSvc, clock), log),
		orders:       orders.NewHandler(a.orders, a.hub, log),
		admin:        admin.NewHandler(pool, documents, storefrontSvc.Forget, log),
	}
	for _, alter := range change {
		alter(&deps)
	}
	a.h = newRouter(deps)
	return a
}

type result struct {
	status int
	header http.Header
	raw    []byte
}

func (r result) into(t *testing.T, dst any) {
	t.Helper()
	if err := json.Unmarshal(r.raw, dst); err != nil {
		t.Fatalf("response is not JSON: %v\n%s", err, r.raw)
	}
}

func (r result) errorBody(t *testing.T) httpx.ErrorDetail {
	t.Helper()
	var body httpx.ErrorBody
	r.into(t, &body)
	return body.Error
}

// call sends a JSON request through the full router. token may be empty.
func (a *app) call(method, path, token string, body any) result {
	a.t.Helper()
	return a.callWith(method, path, token, body, nil)
}

// callWith is call with extra request headers.
func (a *app) callWith(method, path, token string, body any, headers map[string]string) result {
	a.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			a.t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.RemoteAddr = dbtest.RandomIP(a.t).String() + ":40000"
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	rec := httptest.NewRecorder()
	a.h.ServeHTTP(rec, req)
	return result{status: rec.Code, header: rec.Header(), raw: rec.Body.Bytes()}
}

// signIn performs the real OTP flow and returns an access token.
func (a *app) signIn(phone, role string) string {
	a.t.Helper()
	res := a.call(http.MethodPost, "/v1/auth/otp/request", "", map[string]string{"phone": phone})
	if res.status != http.StatusOK {
		a.t.Fatalf("otp request: %d %s", res.status, res.raw)
	}
	var requested struct {
		Challenge string `json:"challenge"`
	}
	res.into(a.t, &requested)
	a.inbox.mu.Lock()
	code := a.inbox.codes[phone]
	a.inbox.mu.Unlock()
	res = a.call(http.MethodPost, "/v1/auth/otp/verify", "", map[string]string{
		"phone": phone, "challenge": requested.Challenge, "code": code, "role": role,
	})
	if res.status != http.StatusOK {
		a.t.Fatalf("otp verify: %d %s", res.status, res.raw)
	}
	var login auth.LoginResponse
	res.into(a.t, &login)
	return login.Access
}

func (a *app) adminToken() string {
	a.t.Helper()
	phone := dbtest.RandomPhone(a.t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if _, err := a.pool.Exec(ctx, `INSERT INTO users (phone, role) VALUES ($1, 'admin')`, phone); err != nil {
		a.t.Fatal(err)
	}
	return a.signIn(phone, "customer")
}

func storeDetails(name string) map[string]any {
	return map[string]any{
		"name":    name,
		"phone":   "+919830055555",
		"email":   "Owner@Example.com",
		"line1":   "Stall 14, Gariahat Market",
		"city":    "Kolkata",
		"pincode": "700019",
		"lat":     22.5177,
		"lng":     88.3653,
	}
}

func (a *app) registerStore(token, name string) vendors.Response {
	a.t.Helper()
	res := a.call(http.MethodPost, "/v1/vendor/register", token, storeDetails(name))
	if res.status != http.StatusCreated {
		a.t.Fatalf("register %q: %d %s", name, res.status, res.raw)
	}
	var store vendors.Response
	res.into(a.t, &store)
	return store
}

// M1 "done when": a new vendor registers, an admin approves, the vendor sees an
// approved store.
func TestVendorOnboardingFlow(t *testing.T) {
	a := newApp(t)
	vendorToken := a.signIn(dbtest.RandomPhone(t), "vendor")
	adminToken := a.adminToken()

	if res := a.call(http.MethodGet, "/v1/vendor/profile", vendorToken, nil); res.status != http.StatusNotFound || res.errorBody(t).Code != "vendor_not_registered" {
		t.Fatalf("profile before registering: %d %s", res.status, res.raw)
	}

	store := a.registerStore(vendorToken, "Gariahat Fish Stall")
	if store.Status != "pending_review" || store.Slug != "gariahat-fish-stall" {
		t.Fatalf("registered store = status %q slug %q", store.Status, store.Slug)
	}
	if store.Location.Lat != 22.5177 || store.Location.Lng != 88.3653 || store.DeliveryRadiusM != 5000 {
		t.Errorf("location/radius = %+v / %d", store.Location, store.DeliveryRadiusM)
	}
	if store.Email == nil || *store.Email != "owner@example.com" {
		t.Errorf("email = %v, want it lowercased", store.Email)
	}
	if store.AcceptingOrders || store.CommissionBps != 1000 {
		t.Errorf("a new store must not accept orders and has the default commission: %+v", store)
	}

	if res := a.call(http.MethodPost, "/v1/vendor/register", vendorToken, storeDetails("Second Attempt")); res.status != http.StatusConflict || res.errorBody(t).Code != "already_registered" {
		t.Fatalf("registering twice: %d %s", res.status, res.raw)
	}

	var pending httpx.Page[vendors.Response]
	res := a.call(http.MethodGet, "/v1/admin/vendors?status=pending_review", adminToken, nil)
	if res.status != http.StatusOK {
		t.Fatalf("admin list: %d %s", res.status, res.raw)
	}
	res.into(t, &pending)
	if len(pending.Items) != 1 || pending.Items[0].ID != store.ID || pending.NextCursor != nil {
		t.Fatalf("pending list = %+v", pending)
	}

	var approved vendors.Response
	res = a.call(http.MethodPost, fmt.Sprintf("/v1/admin/vendors/%s/approve", store.ID), adminToken, nil)
	if res.status != http.StatusOK {
		t.Fatalf("approve: %d %s", res.status, res.raw)
	}
	res.into(t, &approved)
	if approved.Status != "approved" || approved.ApprovedAt == nil {
		t.Fatalf("approved store = %+v", approved)
	}

	var mine vendors.Response
	res = a.call(http.MethodGet, "/v1/vendor/profile", vendorToken, nil)
	res.into(t, &mine)
	if res.status != http.StatusOK || mine.ID != store.ID || mine.Status != "approved" {
		t.Fatalf("vendor's view after approval: %d %+v", res.status, mine)
	}

	t.Run("suspending stops the store taking orders, approving reinstates it", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if _, err := a.pool.Exec(ctx, `UPDATE vendors SET accepting_orders = true WHERE id = $1`, store.ID); err != nil {
			t.Fatal(err)
		}
		var suspended vendors.Response
		res := a.call(http.MethodPost, fmt.Sprintf("/v1/admin/vendors/%s/suspend", store.ID), adminToken, nil)
		res.into(t, &suspended)
		if res.status != http.StatusOK || suspended.Status != "suspended" || suspended.AcceptingOrders {
			t.Fatalf("suspend: %d %+v", res.status, suspended)
		}
		res = a.call(http.MethodPost, fmt.Sprintf("/v1/admin/vendors/%s/approve", store.ID), adminToken, nil)
		res.into(t, &suspended)
		if res.status != http.StatusOK || suspended.Status != "approved" {
			t.Fatalf("reinstate: %d %+v", res.status, suspended)
		}
	})
}

func TestVendorRejectionAndResubmission(t *testing.T) {
	a := newApp(t)
	vendorToken := a.signIn(dbtest.RandomPhone(t), "vendor")
	adminToken := a.adminToken()
	store := a.registerStore(vendorToken, "Lake Market Fish")
	rejectPath := fmt.Sprintf("/v1/admin/vendors/%s/reject", store.ID)

	t.Run("a reason is required", func(t *testing.T) {
		for _, body := range []any{map[string]string{}, map[string]string{"reason": "no"}} {
			res := a.call(http.MethodPost, rejectPath, adminToken, body)
			if res.status != http.StatusUnprocessableEntity || res.errorBody(t).Fields["reason"] == "" {
				t.Fatalf("reject with %v: %d %s", body, res.status, res.raw)
			}
		}
	})

	var rejected vendors.Response
	res := a.call(http.MethodPost, rejectPath, adminToken, map[string]string{"reason": "The trade licence photo is unreadable."})
	res.into(t, &rejected)
	if res.status != http.StatusOK || rejected.Status != "rejected" || rejected.RejectedReason == nil {
		t.Fatalf("reject: %d %+v", res.status, rejected)
	}

	var mine vendors.Response
	a.call(http.MethodGet, "/v1/vendor/profile", vendorToken, nil).into(t, &mine)
	if mine.RejectedReason == nil || *mine.RejectedReason != "The trade licence photo is unreadable." {
		t.Fatalf("the vendor cannot see why they were rejected: %+v", mine)
	}

	t.Run("the vendor can correct and resubmit", func(t *testing.T) {
		details := storeDetails("Lake Market Fish Centre")
		details["line1"] = "Shop 3, Lake Market"
		res := a.call(http.MethodPost, "/v1/vendor/register", vendorToken, details)
		var resubmitted vendors.Response
		res.into(t, &resubmitted)
		if res.status != http.StatusCreated {
			t.Fatalf("resubmit: %d %s", res.status, res.raw)
		}
		if resubmitted.ID != store.ID || resubmitted.Status != "pending_review" || resubmitted.RejectedReason != nil {
			t.Fatalf("resubmitted store = %+v", resubmitted)
		}
		if resubmitted.Name != "Lake Market Fish Centre" || resubmitted.Line1 != "Shop 3, Lake Market" {
			t.Errorf("corrections were not saved: %+v", resubmitted)
		}
		if resubmitted.Slug != store.Slug {
			t.Errorf("slug changed on resubmission: %q -> %q", store.Slug, resubmitted.Slug)
		}
	})
}

func TestVendorStatusTransitionsAreGuarded(t *testing.T) {
	a := newApp(t)
	adminToken := a.adminToken()
	store := a.registerStore(a.signIn(dbtest.RandomPhone(t), "vendor"), "Maniktala Fish")
	action := func(verb string, body any) result {
		return a.call(http.MethodPost, fmt.Sprintf("/v1/admin/vendors/%s/%s", store.ID, verb), adminToken, body)
	}
	reason := map[string]string{"reason": "Documents do not match the store name."}

	if res := action("suspend", nil); res.status != http.StatusConflict || res.errorBody(t).Code != "invalid_transition" {
		t.Fatalf("suspend a pending store: %d %s", res.status, res.raw)
	}
	if res := action("approve", nil); res.status != http.StatusOK {
		t.Fatalf("approve: %d %s", res.status, res.raw)
	}
	if res := action("approve", nil); res.status != http.StatusConflict {
		t.Fatalf("approve twice: %d %s", res.status, res.raw)
	}
	if res := action("reject", reason); res.status != http.StatusConflict {
		t.Fatalf("reject an approved store: %d %s", res.status, res.raw)
	}

	t.Run("unknown and malformed ids are 404", func(t *testing.T) {
		for _, id := range []string{"7f3a9c2e-4b1d-4e8a-9c2e-4b1d4e8a9c2e", "not-a-uuid"} {
			res := a.call(http.MethodPost, "/v1/admin/vendors/"+id+"/approve", adminToken, nil)
			if res.status != http.StatusNotFound {
				t.Errorf("approve %s: %d, want 404", id, res.status)
			}
		}
	})

	t.Run("two admins approving at once: one wins", func(t *testing.T) {
		second := a.registerStore(a.signIn(dbtest.RandomPhone(t), "vendor"), "Sealdah Fish")
		statuses := make(chan int, 6)
		var wg sync.WaitGroup
		for range 6 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				statuses <- a.call(http.MethodPost, fmt.Sprintf("/v1/admin/vendors/%s/approve", second.ID), adminToken, nil).status
			}()
		}
		wg.Wait()
		close(statuses)
		wins := 0
		for s := range statuses {
			if s == http.StatusOK {
				wins++
			} else if s != http.StatusConflict {
				t.Errorf("unexpected status %d", s)
			}
		}
		if wins != 1 {
			t.Fatalf("%d approvals succeeded, want 1", wins)
		}
	})
}

func TestRoleGuards(t *testing.T) {
	a := newApp(t)
	customer := a.signIn(dbtest.RandomPhone(t), "customer")
	vendor := a.signIn(dbtest.RandomPhone(t), "vendor")
	adminTok := a.adminToken()

	tests := []struct {
		name, method, path, token string
		want                      int
	}{
		{"no token on a vendor route", http.MethodGet, "/v1/vendor/profile", "", http.StatusUnauthorized},
		{"no token on an admin route", http.MethodGet, "/v1/admin/vendors", "", http.StatusUnauthorized},
		{"customer cannot register a store", http.MethodPost, "/v1/vendor/register", customer, http.StatusForbidden},
		{"customer cannot read a vendor profile", http.MethodGet, "/v1/vendor/profile", customer, http.StatusForbidden},
		{"customer cannot list vendors as admin", http.MethodGet, "/v1/admin/vendors", customer, http.StatusForbidden},
		{"vendor cannot list vendors as admin", http.MethodGet, "/v1/admin/vendors", vendor, http.StatusForbidden},
		{"vendor cannot approve", http.MethodPost, "/v1/admin/vendors/7f3a9c2e-4b1d-4e8a-9c2e-4b1d4e8a9c2e/approve", vendor, http.StatusForbidden},
		{"admin is not a vendor", http.MethodGet, "/v1/vendor/profile", adminTok, http.StatusForbidden},
		{"admin can list vendors", http.MethodGet, "/v1/admin/vendors", adminTok, http.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if res := a.call(tt.method, tt.path, tt.token, nil); res.status != tt.want {
				t.Fatalf("got %d %s, want %d", res.status, res.raw, tt.want)
			}
		})
	}
}

// Handoff section 8: a vendor can only ever act on their own store.
func TestVendorsOnlySeeTheirOwnStore(t *testing.T) {
	a := newApp(t)
	tokenA, tokenB := a.signIn(dbtest.RandomPhone(t), "vendor"), a.signIn(dbtest.RandomPhone(t), "vendor")
	storeA := a.registerStore(tokenA, "Store Alpha")
	storeB := a.registerStore(tokenB, "Store Beta")

	var seenA, seenB vendors.Response
	a.call(http.MethodGet, "/v1/vendor/profile", tokenA, nil).into(t, &seenA)
	a.call(http.MethodGet, "/v1/vendor/profile", tokenB, nil).into(t, &seenB)
	if seenA.ID != storeA.ID || seenB.ID != storeB.ID || seenA.ID == seenB.ID {
		t.Fatalf("profiles are crossed: A sees %s, B sees %s", seenA.ID, seenB.ID)
	}
}

func TestRegisterValidation(t *testing.T) {
	a := newApp(t)
	token := a.signIn(dbtest.RandomPhone(t), "vendor")

	tests := []struct {
		name   string
		mutate func(map[string]any)
		field  string
	}{
		{"name too short", func(d map[string]any) { d["name"] = "ab" }, "name"},
		{"missing address", func(d map[string]any) { delete(d, "line1") }, "line1"},
		{"bad pincode", func(d map[string]any) { d["pincode"] = "70001" }, "pincode"},
		{"bad phone", func(d map[string]any) { d["phone"] = "033-2461-0000" }, "phone"},
		{"bad email", func(d map[string]any) { d["email"] = "not-an-email" }, "email"},
		{"missing coordinates", func(d map[string]any) { delete(d, "lat") }, "lat"},
		{"radius too small", func(d map[string]any) { d["delivery_radius_m"] = 100 }, "delivery_radius_m"},
		{"radius too large", func(d map[string]any) { d["delivery_radius_m"] = 20000 }, "delivery_radius_m"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			details := storeDetails("Valid Name")
			tt.mutate(details)
			res := a.call(http.MethodPost, "/v1/vendor/register", token, details)
			if res.status != http.StatusUnprocessableEntity || res.errorBody(t).Fields[tt.field] == "" {
				t.Fatalf("got %d %s, want 422 with a message for %s", res.status, res.raw, tt.field)
			}
		})
	}

	// A well-formed location that we do not serve is its own error, not a
	// validation failure.
	elsewhere := map[string][2]float64{
		"store in Delhi":      {28.6139, 77.2090},
		"lat and lng swapped": {88.3653, 22.5177},
	}
	for name, at := range elsewhere {
		t.Run(name, func(t *testing.T) {
			details := storeDetails("Valid Name")
			details["lat"], details["lng"] = at[0], at[1]
			res := a.call(http.MethodPost, "/v1/vendor/register", token, details)
			if res.status != http.StatusUnprocessableEntity || res.errorBody(t).Code != "outside_service_area" {
				t.Fatalf("got %d %s, want 422 outside_service_area", res.status, res.raw)
			}
		})
	}

	// Nothing above may have created a store.
	if res := a.call(http.MethodGet, "/v1/vendor/profile", token, nil); res.status != http.StatusNotFound {
		t.Fatalf("an invalid registration created a store: %d", res.status)
	}

	t.Run("a custom radius within limits is kept", func(t *testing.T) {
		details := storeDetails("Custom Radius")
		details["delivery_radius_m"] = 8000
		res := a.call(http.MethodPost, "/v1/vendor/register", token, details)
		var store vendors.Response
		res.into(t, &store)
		if res.status != http.StatusCreated || store.DeliveryRadiusM != 8000 {
			t.Fatalf("got %d radius %d", res.status, store.DeliveryRadiusM)
		}
	})
}

func TestStoreSlugs(t *testing.T) {
	a := newApp(t)
	first := a.registerStore(a.signIn(dbtest.RandomPhone(t), "vendor"), "Ma Tara Fish Centre")
	second := a.registerStore(a.signIn(dbtest.RandomPhone(t), "vendor"), "Ma Tara Fish Centre")
	bengali := a.registerStore(a.signIn(dbtest.RandomPhone(t), "vendor"), "মা তারা মাছ")
	punctuated := a.registerStore(a.signIn(dbtest.RandomPhone(t), "vendor"), "  Bose & Sons — Fish (Est. 1962)  ")

	if first.Slug != "ma-tara-fish-centre" {
		t.Errorf("first slug = %q", first.Slug)
	}
	if !strings.HasPrefix(second.Slug, "ma-tara-fish-centre-") || second.Slug == first.Slug {
		t.Errorf("second store with the same name got slug %q", second.Slug)
	}
	if bengali.Slug != "store" && !strings.HasPrefix(bengali.Slug, "store-") {
		t.Errorf("slug for a Bengali name = %q", bengali.Slug)
	}
	if bengali.Name != "মা তারা মাছ" {
		t.Errorf("Bengali name was not stored intact: %q", bengali.Name)
	}
	if punctuated.Slug != "bose-sons-fish-est-1962" || punctuated.Name != "Bose & Sons — Fish (Est. 1962)" {
		t.Errorf("punctuated store = slug %q name %q", punctuated.Slug, punctuated.Name)
	}
}

func TestAdminVendorListPagination(t *testing.T) {
	a := newApp(t)
	adminTok := a.adminToken()
	want := map[string]bool{}
	for i := range 5 {
		store := a.registerStore(a.signIn(dbtest.RandomPhone(t), "vendor"), fmt.Sprintf("Paged Store %d", i))
		want[store.ID.String()] = true
	}

	seen := map[string]bool{}
	path := "/v1/admin/vendors?limit=2"
	var previous *time.Time
	for pageNo := 1; ; pageNo++ {
		var page httpx.Page[vendors.Response]
		res := a.call(http.MethodGet, path, adminTok, nil)
		if res.status != http.StatusOK {
			t.Fatalf("page %d: %d %s", pageNo, res.status, res.raw)
		}
		res.into(t, &page)
		for _, item := range page.Items {
			if seen[item.ID.String()] {
				t.Fatalf("vendor %s appeared on two pages", item.ID)
			}
			seen[item.ID.String()] = true
			if previous != nil && item.CreatedAt.After(*previous) {
				t.Fatalf("items are not newest first")
			}
			created := item.CreatedAt
			previous = &created
		}
		if page.NextCursor == nil {
			if pageNo != 3 {
				t.Fatalf("5 items at 2 per page should take 3 pages, took %d", pageNo)
			}
			break
		}
		if len(page.Items) != 2 {
			t.Fatalf("page %d has %d items, want 2", pageNo, len(page.Items))
		}
		path = "/v1/admin/vendors?limit=2&cursor=" + *page.NextCursor
	}
	if len(seen) != len(want) {
		t.Fatalf("paged through %d vendors, want %d", len(seen), len(want))
	}

	t.Run("status filter", func(t *testing.T) {
		var page httpx.Page[vendors.Response]
		a.call(http.MethodGet, "/v1/admin/vendors?status=approved", adminTok, nil).into(t, &page)
		if len(page.Items) != 0 || page.Items == nil {
			t.Fatalf("approved filter = %+v, want an empty (non-null) list", page.Items)
		}
	})

	for _, bad := range []string{"limit=0", "limit=101", "limit=abc", "cursor=!!!", "cursor=bm90LWpzb24", "cursor=e30", "status=live"} {
		t.Run("rejects "+bad, func(t *testing.T) {
			if res := a.call(http.MethodGet, "/v1/admin/vendors?"+bad, adminTok, nil); res.status != http.StatusBadRequest {
				t.Fatalf("got %d, want 400", res.status)
			}
		})
	}
}

func TestGrantAdminCommand(t *testing.T) {
	a := newApp(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cfg := config.Config{DatabaseURL: a.pool.Config().ConnString(), DatabasePooling: dbtest.Pooling()}

	for _, args := range [][]string{nil, {"9830012345"}, {"+14155550100"}, {"+919830012345", "extra"}} {
		if err := grantAdmin(ctx, cfg, zap.NewNop(), args); err == nil {
			t.Errorf("grant-admin %v: expected a usage error", args)
		}
	}

	t.Run("creates a new admin who can then sign in", func(t *testing.T) {
		phone := dbtest.RandomPhone(t)
		if err := grantAdmin(ctx, cfg, zap.NewNop(), []string{phone}); err != nil {
			t.Fatalf("grant-admin: %v", err)
		}
		token := a.signIn(phone, "customer")
		if res := a.call(http.MethodGet, "/v1/admin/vendors", token, nil); res.status != http.StatusOK {
			t.Fatalf("new admin cannot use the admin API: %d", res.status)
		}
	})

	t.Run("promotes an existing user", func(t *testing.T) {
		phone := dbtest.RandomPhone(t)
		before := a.signIn(phone, "customer")
		if res := a.call(http.MethodGet, "/v1/admin/vendors", before, nil); res.status != http.StatusForbidden {
			t.Fatalf("customer could use the admin API: %d", res.status)
		}
		if err := grantAdmin(ctx, cfg, zap.NewNop(), []string{phone}); err != nil {
			t.Fatalf("grant-admin: %v", err)
		}
		if res := a.call(http.MethodGet, "/v1/admin/vendors", a.signIn(phone, "customer"), nil); res.status != http.StatusOK {
			t.Fatalf("promoted user cannot use the admin API: %d", res.status)
		}
	})
}
