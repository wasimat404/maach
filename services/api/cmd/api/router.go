package main

import (
	"net/http"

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
	"maach/services/api/internal/storefront"
	"maach/services/api/internal/vendors"
)

// routerDeps is everything the HTTP surface is assembled from.
type routerDeps struct {
	log       *zap.Logger
	readiness map[string]httpx.Check
	webOrigin string
	tokens    *auth.Tokens
	auth      *auth.Handler
	vendors   *vendors.Handler
	addresses *addresses.Handler
	inbox     *notifications.Handler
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
	// browseThrottle caps how fast one client address may read the public
	// endpoints. Nil leaves them uncapped.
	browseThrottle func(http.Handler) http.Handler
}

// newRouter assembles the HTTP surface: probes at the root, the API under /v1.
func newRouter(d routerDeps) http.Handler {
	r := chi.NewRouter()
	r.Use(httpx.RequestID)
	r.Use(httpx.AccessLog(d.log))
	r.Use(httpx.Recover(d.log))

	r.NotFound(httpx.NotFound)
	r.MethodNotAllowed(httpx.MethodNotAllowed)

	r.Get("/healthz", httpx.Healthz)
	r.Get("/readyz", httpx.Readyz(d.log, d.readiness))

	r.Route("/v1", func(r chi.Router) {
		// Handoff section 8: CORS is locked to the one web origin. Credentials are
		// allowed because the refresh token travels in a cookie.
		r.Use(cors.Handler(cors.Options{
			AllowedOrigins:   []string{d.webOrigin},
			AllowedMethods:   []string{http.MethodGet, http.MethodPost, http.MethodPatch, http.MethodDelete, http.MethodOptions},
			AllowedHeaders:   []string{"Authorization", "Content-Type", "Idempotency-Key", "Last-Event-ID", httpx.RequestIDHeader},
			ExposedHeaders:   []string{httpx.RequestIDHeader, "Retry-After"},
			AllowCredentials: true,
			MaxAge:           600,
		}))
		r.Mount("/auth", d.auth.Routes())

		// Browsing is public: customers look around signed out. Everything here
		// reads through the browse pool and says how long it may be cached.
		r.Group(func(r chi.Router) {
			if d.browseThrottle != nil {
				r.Use(d.browseThrottle)
			}
			r.Get("/fish", d.catalog.ListFish)
			r.Get("/cut-types", d.catalog.ListCutTypes)
			r.Get("/vendors", d.storefront.Nearby)
			r.Get("/vendors/{slug}", d.storefront.Shop)
			r.Get("/search", d.storefront.Search)
			if d.push != nil {
				r.Get("/push/key", d.push.Key)
			}
		})

		// What a signed-in person keeps for themselves, whatever their role.
		r.Route("/me", func(r chi.Router) {
			r.Use(auth.Authenticate(d.tokens))
			r.Mount("/addresses", d.addresses.Routes())
			r.Mount("/notifications", d.inbox.Routes())
			if d.push != nil {
				r.Post("/push-subscriptions", d.push.Subscribe)
				r.Delete("/push-subscriptions", d.push.Unsubscribe)
			}
		})

		// Buying. Any signed-in account may: a store owner eats fish too.
		r.Group(func(r chi.Router) {
			r.Use(auth.Authenticate(d.tokens))
			r.Post("/cart/price", d.orders.Price)
			r.Route("/orders", d.orders.CustomerRoutes)
		})

		r.Route("/vendor", func(r chi.Router) {
			r.Use(auth.Authenticate(d.tokens), auth.RequireRole(auth.RoleVendor))
			r.Post("/register", d.vendors.Register)
			// Everything below acts on the caller's own store and nothing else.
			r.Group(func(r chi.Router) {
				r.Use(d.vendors.RequireStore, d.storefront.ForgetOnChange)
				r.Get("/profile", d.vendors.Profile)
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
			r.Mount("/fish", d.catalogAdmin.AdminRoutes())
			r.Route("/orders", d.orders.AdminRoutes)
			r.Mount("/", d.admin.Routes())
		})
	})

	return r
}
