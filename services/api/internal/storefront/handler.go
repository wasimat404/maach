package storefront

import (
	"context"
	"errors"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
	"go.uber.org/zap"

	"maach/services/api/internal/catalog"
	"maach/services/api/internal/geo"
	"maach/services/api/internal/platform/httpx"
	"maach/services/api/internal/vendors"
)

// cacheControl lets a browser reuse an answer for as long as we would have
// served the same one from Redis anyway. Responses carry nothing personal.
const cacheControl = "public, max-age=30"

// Handler serves the storefront. Its routes need no sign-in.
type Handler struct {
	svc *Service
	log *zap.Logger
	// now is the clock "open now" is judged by; time.Now outside tests.
	now func() time.Time
}

// NewHandler returns the storefront HTTP handler.
func NewHandler(svc *Service, log *zap.Logger, now func() time.Time) *Handler {
	return &Handler{svc: svc, log: log, now: now}
}

// ShopResponse is a store as shown in the nearby list and in search results.
type ShopResponse struct {
	ID                     uuid.UUID `json:"id"`
	Slug                   string    `json:"slug"`
	Name                   string    `json:"name"`
	Description            *string   `json:"description"`
	City                   string    `json:"city"`
	CodEnabled             bool      `json:"cod_enabled"`
	MinOrderPaise          int32     `json:"min_order_paise"`
	DeliveryFeePaise       int32     `json:"delivery_fee_paise"`
	FreeDeliveryAbovePaise *int32    `json:"free_delivery_above_paise"`
	RatingAvg              *float64  `json:"rating_avg"`
	RatingCount            int32     `json:"rating_count"`
	// UsualDeliveryMinutes is how long the store usually takes from an order
	// being placed to its arriving, measured from its recent deliveries. Null
	// when there are too few to say.
	UsualDeliveryMinutes *int16 `json:"usual_delivery_minutes"`
	OpenNow              bool   `json:"open_now"`
	// NextOpenAt is when a closed store opens again. It is null for an open
	// store, and for a closed one that has not said when it will be back.
	NextOpenAt *time.Time `json:"next_open_at"`
	// DistanceM is metres from the point in the request to the store, as the
	// crow flies. It is null only on a store's page asked for without a point.
	DistanceM *int `json:"distance_m"`
}

func newShopResponse(s Shop, now time.Time, distanceM *float64) ShopResponse {
	res := ShopResponse{
		ID: s.ID, Slug: s.Slug, Name: s.Name, Description: s.Description, City: s.City,
		CodEnabled: s.CodEnabled, MinOrderPaise: s.MinOrderPaise, DeliveryFeePaise: s.DeliveryFeePaise,
		FreeDeliveryAbovePaise: s.FreeDeliveryAbovePaise, RatingAvg: s.RatingAvg, RatingCount: s.RatingCount,
		UsualDeliveryMinutes: vendors.UsualDeliveryMinutes(s.TypicalDeliveryMinutes, s.TypicalDeliveryAsOf, now),
		OpenNow:              s.OpenAt(now),
	}
	if !res.OpenNow {
		res.NextOpenAt = s.NextOpening(now)
	}
	if distanceM != nil {
		metres := int(math.Round(*distanceM))
		res.DistanceM = &metres
	}
	return res
}

// ShopDetailResponse is a store on its own page: the summary, plus where it
// is and when it opens.
type ShopDetailResponse struct {
	ShopResponse
	Line1           string                  `json:"line1"`
	Line2           *string                 `json:"line2"`
	Pincode         string                  `json:"pincode"`
	Location        geo.Point               `json:"location"`
	DeliveryRadiusM int32                   `json:"delivery_radius_m"`
	Hours           []vendors.HoursResponse `json:"hours"`
	// Delivers says whether the store delivers to the point in the request;
	// null when the request named no point.
	Delivers *bool `json:"delivers"`
}

// ShopPageResponse is GET /v1/vendors/{slug}: the store and a page of its items.
type ShopPageResponse struct {
	Shop       ShopDetailResponse `json:"shop"`
	Items      []Item             `json:"items"`
	NextCursor *string            `json:"next_cursor"`
}

// OfferResponse is one search result.
type OfferResponse struct {
	Item Item         `json:"item"`
	Shop ShopResponse `json:"shop"`
}

// Nearby handles GET /v1/vendors?lat=&lng=: the stores that deliver to a point.
func (h *Handler) Nearby(w http.ResponseWriter, r *http.Request) {
	at, ok := requiredPoint(w, r)
	if !ok {
		return
	}
	now := h.now()
	shops, err := h.svc.Nearby(r.Context(), at, now)
	if err != nil {
		httpx.WriteInternal(w, r, h.log, "list nearby stores", err)
		return
	}
	shops, next, ok := pageOf(w, r, shops, NearbyShop.key)
	if !ok {
		return
	}
	items := make([]ShopResponse, len(shops))
	for i, shop := range shops {
		items[i] = newShopResponse(shop.Shop, now, &shop.DistanceM)
	}
	w.Header().Set("Cache-Control", cacheControl)
	httpx.WriteJSON(w, http.StatusOK, httpx.Page[ShopResponse]{Items: items, NextCursor: next})
}

// Shop handles GET /v1/vendors/{slug}. With ?lat=&lng= it also says how far
// the store is and whether it delivers there.
func (h *Handler) Shop(w http.ResponseWriter, r *http.Request) {
	at, havePoint, ok := optionalPoint(w, r)
	if !ok {
		return
	}
	now := h.now()
	shop, items, err := h.svc.Shop(r.Context(), chi.URLParam(r, "slug"), now)
	if errors.Is(err, ErrShopNotFound) {
		httpx.WriteError(w, r, http.StatusNotFound, "not_found", "no such store")
		return
	}
	if err != nil {
		httpx.WriteInternal(w, r, h.log, "get store", err)
		return
	}
	items, next, ok := pageOf(w, r, items, Item.key)
	if !ok {
		return
	}

	detail := ShopDetailResponse{
		Line1: shop.Line1, Line2: shop.Line2, Pincode: shop.Pincode, Location: shop.Location,
		DeliveryRadiusM: shop.DeliveryRadiusM, Hours: shop.Hours.Response(),
	}
	var distance *float64
	if havePoint {
		d, delivers := shop.DistanceTo(at), shop.Covers(at)
		distance, detail.Delivers = &d, &delivers
	}
	detail.ShopResponse = newShopResponse(shop, now, distance)

	w.Header().Set("Cache-Control", cacheControl)
	httpx.WriteJSON(w, http.StatusOK, ShopPageResponse{Shop: detail, Items: items, NextCursor: next})
}

// Reviews handles GET /v1/vendors/{slug}/reviews: what customers have said of
// a store, newest first, ten at a time.
func (h *Handler) Reviews(w http.ResponseWriter, r *http.Request) {
	_, after, err := httpx.PageParams(r)
	if err != nil {
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid_page", "cursor must come from next_cursor")
		return
	}
	reviews, next, err := h.svc.Reviews(r.Context(), chi.URLParam(r, "slug"), after, h.now())
	if errors.Is(err, ErrShopNotFound) {
		httpx.WriteError(w, r, http.StatusNotFound, "not_found", "no such store")
		return
	}
	if err != nil {
		httpx.WriteInternal(w, r, h.log, "list reviews", err)
		return
	}
	// A link to a photograph works for far longer than this.
	w.Header().Set("Cache-Control", cacheControl)
	httpx.WriteJSON(w, http.StatusOK, httpx.Page[Review]{Items: reviews, NextCursor: next})
}

// Search handles GET /v1/search?lat=&lng=[&q=][&category=]: what is on sale
// at stores that deliver to the point. With q it is a search for a fish;
// without, it is everything, for browsing. Either can be kept to one category.
func (h *Handler) Search(w http.ResponseWriter, r *http.Request) {
	at, ok := requiredPoint(w, r)
	if !ok {
		return
	}
	query := r.URL.Query()
	category := query.Get("category")
	if category != "" && !catalog.ValidCategory(category) {
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid_category", "category must be one of freshwater, sea, prawn, crab, dried")
		return
	}

	narrowing, order, code, message := arrangementFrom(query)
	if code != "" {
		httpx.WriteError(w, r, http.StatusBadRequest, code, message)
		return
	}
	// A cursor points into one arrangement. Used with another it would land
	// somewhere arbitrary, so it is refused.
	if raw := query.Get("cursor"); raw != "" {
		var after offerPosition
		if err := httpx.DecodeCursor(raw, &after); err != nil || after.Order != order {
			httpx.WriteError(w, r, http.StatusBadRequest, "invalid_page", "limit must be 1 to 100 and cursor must come from next_cursor")
			return
		}
	}

	now := h.now()
	var offers []Offer
	var err error
	// A q that is sent but empty is a search for nothing, and is refused as
	// too short; only leaving q out asks for everything.
	if query.Has("q") {
		offers, err = h.svc.Search(r.Context(), query.Get("q"), category, at, now)
	} else {
		offers, err = h.svc.Browse(r.Context(), category, at, now)
	}
	if errors.Is(err, catalog.ErrQueryTooShort) {
		httpx.WriteError(w, r, http.StatusBadRequest, "query_too_short",
			"q must be at least "+strconv.Itoa(catalog.MinQueryLength)+" characters")
		return
	}
	if err != nil {
		httpx.WriteInternal(w, r, h.log, "search", err)
		return
	}
	offers = Arrange(offers, narrowing, order)
	offers, next, ok := pageOf(w, r, offers, Offer.key)
	if !ok {
		return
	}
	items := make([]OfferResponse, len(offers))
	for i, o := range offers {
		items[i] = OfferResponse{Item: o.Item, Shop: newShopResponse(o.Shop.Shop, now, &o.Shop.DistanceM)}
	}
	w.Header().Set("Cache-Control", cacheControl)
	httpx.WriteJSON(w, http.StatusOK, httpx.Page[OfferResponse]{Items: items, NextCursor: next})
}

// maxPricePaise is far above any fish: a bound on what is accepted, so that
// the arithmetic stays in range.
const maxPricePaise = 10_000_000

// arrangementFrom reads how the customer wants offers narrowed and ordered:
//
//   - habitat: pond, river, estuary or sea.
//   - cut: a cut the store must offer the fish in.
//   - min_price_paise, max_price_paise: what a kilogram costs today, both
//     included.
//   - min_rating: the least a store's rating may be, from 1 to 5.
//   - on_deal, fresh_today, new: true to keep only what is on a deal now, what
//     its store stocked today, or what was listed in the last week.
//   - sort: relevance (the default), price_asc, price_desc, rating, distance,
//     discount or newest.
//
// There is no "in stock only": what a store has run out of is not listed here
// in the first place.
//
// It returns the code and message of the 400 to answer with when one of them
// is not what it should be.
func arrangementFrom(query url.Values) (n Narrowing, order Order, code, message string) {
	if n.Habitat = query.Get("habitat"); n.Habitat != "" && !catalog.ValidHabitat(n.Habitat) {
		return n, order, "invalid_habitat", "habitat must be one of pond, river, estuary, sea"
	}
	if n.Cut = query.Get("cut"); n.Cut != "" && !catalog.ValidCut(n.Cut) {
		return n, order, "invalid_cut", "cut must be the code of a cut, such as whole or curry_cut"
	}

	price := func(name string) (int32, bool) {
		raw := query.Get(name)
		if raw == "" {
			return 0, true
		}
		paise, err := strconv.ParseInt(raw, 10, 32)
		return int32(paise), err == nil && paise >= 0 && paise <= maxPricePaise //nolint:gosec // ParseInt was told 32 bits
	}
	var okMin, okMax bool
	n.MinPricePaise, okMin = price("min_price_paise")
	n.MaxPricePaise, okMax = price("max_price_paise")
	if !okMin || !okMax || (n.MaxPricePaise > 0 && n.MaxPricePaise < n.MinPricePaise) {
		return n, order, "invalid_price", "min_price_paise and max_price_paise must be whole numbers of paise, the maximum not below the minimum"
	}

	if raw := query.Get("min_rating"); raw != "" {
		rating, err := strconv.ParseFloat(raw, 64)
		// The comparison is written so that NaN, which ParseFloat accepts, fails it.
		if err != nil || !(rating >= 1 && rating <= 5) {
			return n, order, "invalid_rating", "min_rating must be a number from 1 to 5"
		}
		n.MinRating = rating
	}

	for name, keep := range map[string]*bool{"on_deal": &n.OnDeal, "fresh_today": &n.FreshToday, "new": &n.New} {
		switch query.Get(name) {
		case "true":
			*keep = true
		case "", "false":
		default:
			return n, order, "invalid_filter", "on_deal, fresh_today and new must each be true or false"
		}
	}

	order, ok := ParseOrder(query.Get("sort"))
	if !ok {
		return n, order, "invalid_sort", "sort must be one of relevance, price_asc, price_desc, rating, distance, discount, newest"
	}
	return n, order, "", ""
}

// requiredPoint reads ?lat and ?lng for the endpoints that are about a place.
// The point must be somewhere MAACH delivers: outside that there is nothing to
// list, and saying so plainly is more use to the client than an empty page.
func requiredPoint(w http.ResponseWriter, r *http.Request) (geo.Point, bool) {
	at, present, ok := optionalPoint(w, r)
	if !ok {
		return geo.Point{}, false
	}
	if !present {
		writeBadLocation(w, r)
		return geo.Point{}, false
	}
	if !geo.LaunchArea.Contains(at) {
		httpx.WriteOutsideServiceArea(w, r, geo.LaunchAreaName)
		return geo.Point{}, false
	}
	return at, true
}

// optionalPoint reads ?lat and ?lng where they may be left out, as a pair.
func optionalPoint(w http.ResponseWriter, r *http.Request) (at geo.Point, present, ok bool) {
	q := r.URL.Query()
	lat, lng := q.Get("lat"), q.Get("lng")
	if lat == "" && lng == "" {
		return geo.Point{}, false, true
	}
	var errLat, errLng error
	at.Lat, errLat = strconv.ParseFloat(lat, 64)
	at.Lng, errLng = strconv.ParseFloat(lng, 64)
	// ParseFloat accepts "NaN" and "Inf"; Valid does not.
	if errLat != nil || errLng != nil || !at.Valid() {
		writeBadLocation(w, r)
		return geo.Point{}, false, false
	}
	return at, true, true
}

func writeBadLocation(w http.ResponseWriter, r *http.Request) {
	httpx.WriteError(w, r, http.StatusBadRequest, "invalid_location", "lat and lng must both be given, in decimal degrees")
}

// position is a sort key that can be compared with another of its kind.
type position[K any] interface {
	compare(K) int
}

// pageOf cuts the requested page out of a list that is already sorted by key.
// ?cursor, when present, is the key of the last row of the previous page, and
// the page starts at the first row that sorts after it.
//
// Resuming by key rather than by row number means a store that opens, closes
// or appears between two requests shifts nothing: the next page still starts
// after the last row the client saw.
//
// On a bad ?limit or ?cursor it writes the response and returns ok == false.
func pageOf[T any, K position[K]](w http.ResponseWriter, r *http.Request, sorted []T, key func(T) K) (page []T, next *string, ok bool) {
	limit, err := httpx.PageLimit(r)
	start := 0
	if raw := r.URL.Query().Get("cursor"); err == nil && raw != "" {
		var after K
		if err = httpx.DecodeCursor(raw, &after); err == nil {
			start, _ = slices.BinarySearchFunc(sorted, after, func(row T, after K) int {
				if key(row).compare(after) > 0 {
					return 1
				}
				return -1
			})
		}
	}
	if err != nil {
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid_page", "limit must be 1 to 100 and cursor must come from next_cursor")
		return nil, nil, false
	}

	end := min(start+limit, len(sorted))
	page = sorted[start:end]
	if end < len(sorted) {
		cursor := httpx.EncodeCursor(key(sorted[end-1]))
		next = &cursor
	}
	return page, next, true
}

// forgetTimeout bounds the cache delete that follows a vendor's change.
const forgetTimeout = 2 * time.Second

// ForgetOnChange drops a store's cached page whenever its owner changes
// something, so the owner sees the change on their public page straight away.
// It goes behind vendors.RequireStore and covers every route there, including
// ones added later: a new way to edit a store cannot forget to do this.
//
// The page is dropped after the handler has answered, and only if it answered
// with success. A reader who loaded the page in the instant before the change
// committed can still put the old version back; it then lives out its 30
// seconds like any other entry.
func (h *Handler) ForgetOnChange(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			next.ServeHTTP(w, r)
			return
		}
		recorder := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		next.ServeHTTP(recorder, r)

		store, ok := vendors.StoreFrom(r.Context())
		if !ok || recorder.Status() < 200 || recorder.Status() > 299 {
			return
		}
		// The client may already have hung up; the page still has to go.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), forgetTimeout)
		defer cancel()
		h.svc.Forget(ctx, store.Slug)
	})
}
