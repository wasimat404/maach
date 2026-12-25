package main

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/cors"
	"go.uber.org/zap"

	"maach/services/api/internal/addresses"
	"maach/services/api/internal/admin"
	"maach/services/api/internal/auth"
	"maach/services/api/internal/catalog"
	"maach/services/api/internal/inventory"
	"maach/services/api/internal/notifications"
	"maach/services/api/internal/orders"
	"maach/services/api/internal/platform/httpx"
	"maach/services/api/internal/push"
	"maach/services/api/internal/saved"
	"maach/services/api/internal/storefront"
	"maach/services/api/internal/vendors"
)

// routerDeps is everything the HTTP surface is assembled from.
type routerDeps struct {
	log       *zap.Logger
	readiness httpx.Readiness
	webOrigin string
	tokens    *auth.Tokens
	auth      *auth.Handler
	vendors   *vendors.Handler
	addresses *addresses.Handler
	inbox     *notifications.Handler
	saved     *saved.Handler
	// push is nil when Web Push is not set up; its routes are then absent.
	push *push.Handler
	// catalog serves the public catalogue from the browse pool; catalogAdmin
	// edits it through the main one.
	catalog      *catalog.Handler
	catalogAdmin *catalog.Handler
	storefront   *storefront.Handler
	inventory    *inventory.Handler
	orders       *orders.Handler
	admin        *admin.Handler
	// atOnce is how many requests are answered at a time before more are
	// turned away (httpx.Shed). Zero leaves it unlimited, which is how most
	// tests run.
	atOnce int
	// measure counts and times every request (metrics.Requests). Nil leaves
	// them uncounted, which is how most tests run.
	measure func(http.Handler) http.Handler
	// https is whether the API is reached over HTTPS, which is everywhere
	// but a developer's machine.
	https bool
	// The throttles cap how fast one client may call a group of endpoints.
	// A nil one leaves its group uncapped, which is how most tests run.
	throttles throttles
}

// throttles are the request-rate ceilings of the HTTP surface. Each is set
// far above what a person does: they exist for the script in a loop.
type throttles struct {
	// browse is per client address, over the public reading endpoints.
	browse func(http.Handler) http.Handler
	// signIn is per client address, over everything under /v1/auth. Codes
	// have limits of their own that do not fail open; this one keeps a flood
	// of refreshes or wrong guesses from reaching the database at all.
	signIn func(http.Handler) http.Handler
	// account is per signed-in user, over everything a session can call.
	account func(http.Handler) http.Handler
	// ordering is per signed-in user, over placing orders alone.
	ordering func(http.Handler) http.Handler
}

// requestDeadline is the longest any API request may take. The slowest thing
// a request does by design is file three photographs with a review, a few
// seconds; a database statement is given five. Past ten, whoever asked has
// stopped waiting.
const requestDeadline = 10 * time.Second

// capped adds a throttle to a router when there is one.
func capped(r chi.Router, throttle func(http.Handler) http.Handler) {
	if throttle != nil {
		r.Use(throttle)
	}
}

// newRouter assembles the HTTP surface: probes at the root, the API under /v1.
func newRouter(d routerDeps) http.Handler {
	r := chi.NewRouter()
	r.Use(httpx.RequestID)
	capped(r, d.measure)
	r.Use(httpx.AccessLog(d.log))
	r.Use(httpx.Recover(d.log))
	r.Use(httpx.SecureHeaders(d.https))
	r.Use(httpx.CleanQuery)

	r.NotFound(httpx.NotFound)
	r.MethodNotAllowed(httpx.MethodNotAllowed)

	r.Get("/healthz", httpx.Healthz)
	r.Get("/readyz", httpx.Readyz(d.log, d.readiness))

	r.Route("/v1", func(r chi.Router) {
		if d.atOnce > 0 {
			r.Use(httpx.Shed(d.atOnce))
		}
		r.Use(httpx.Deadline(requestDeadline))
		// Handoff section 8: CORS is locked to the one web origin. Credentials are
		// allowed because the refresh token travels in a cookie.
		r.Use(cors.Handler(cors.Options{
			AllowedOrigins:   []string{d.webOrigin},
			AllowedMethods:   []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions},
			AllowedHeaders:   []string{"Authorization", "Content-Type", "Idempotency-Key", "Last-Event-ID", httpx.RequestIDHeader},
			ExposedHeaders:   []string{httpx.RequestIDHeader, "Retry-After"},
			AllowCredentials: true,
			MaxAge:           600,
		}))
		r.Group(func(r chi.Router) {
			capped(r, d.throttles.signIn)
			r.Mount("/auth", d.auth.Routes())
		})

		// Browsing is public: customers look around signed out. Everything here
		// reads through the browse pool and says how long it may be cached.
		r.Group(func(r chi.Router) {
			capped(r, d.throttles.browse)
			r.Get("/fish", d.catalog.ListFish)
			r.Get("/cut-types", d.catalog.ListCutTypes)
			r.Get("/vendors", d.storefront.Nearby)
			r.Get("/vendors/{slug}", d.storefront.Shop)
			r.Get("/vendors/{slug}/reviews", d.storefront.Reviews)
			r.Get("/search", d.storefront.Search)
			if d.push != nil {
				r.Get("/push/key", d.push.Key)
			}
		})

		// What a signed-in person keeps for themselves, whatever their role.
		r.Route("/me", func(r chi.Router) {
			r.Use(auth.Authenticate(d.tokens))
			capped(r, d.throttles.account)
			r.Mount("/addresses", d.addresses.Routes())
			r.Mount("/notifications", d.inbox.Routes())
			r.Mount("/saved", d.saved.Routes())
			r.Route("/regular-orders", d.orders.RegularRoutes)
			if d.push != nil {
				r.Post("/push-subscriptions", d.push.Subscribe)
				r.Delete("/push-subscriptions", d.push.Unsubscribe)
			}
		})

		// Buying. Any signed-in account may: a store owner eats fish too.
		r.Group(func(r chi.Router) {
			r.Use(auth.Authenticate(d.tokens))
			capped(r, d.throttles.account)
			r.Post("/cart/price", d.orders.Price)
			r.Route("/orders", func(r chi.Router) { d.orders.CustomerRoutes(r, d.throttles.ordering) })
		})

		r.Route("/vendor", func(r chi.Router) {
			r.Use(auth.Authenticate(d.tokens), auth.RequireRole(auth.RoleVendor))
			capped(r, d.throttles.account)
			r.Post("/register", d.vendors.Register)
			// Everything below acts on the caller's own store and nothing else.
			r.Group(func(r chi.Router) {
				r.Use(d.vendors.RequireStore, d.storefront.ForgetOnChange)
				r.Get("/profile", d.vendors.Profile)
				r.Get("/documents", d.vendors.ListDocuments)
				r.Post("/documents/presign", d.vendors.PresignDocument)
				r.Post("/documents", d.vendors.AttachDocument)

				// Running a store, as opposed to registering one, needs approval.
				r.Group(func(r chi.Router) {
					r.Use(vendors.RequireApproved)
					r.Patch("/profile", d.vendors.UpdateProfile)
					r.Mount("/items", d.inventory.Routes())
					r.Route("/orders", d.orders.VendorRoutes)
					r.Get("/stats", d.orders.Stats)
				})
			})
		})

		r.Route("/admin", func(r chi.Router) {
			r.Use(auth.Authenticate(d.tokens), auth.RequireRole(auth.RoleAdmin))
			capped(r, d.throttles.account)
			r.Mount("/fish", d.catalogAdmin.AdminRoutes())
			r.Route("/orders", d.orders.AdminRoutes)
			r.Route("/reviews", d.orders.AdminReviewRoutes)
			r.Mount("/", d.admin.Routes())
		})
	})

	return r
}
