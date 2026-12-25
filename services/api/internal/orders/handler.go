package orders

import (
	"errors"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"go.uber.org/zap"

	"maach/services/api/internal/auth"
	"maach/services/api/internal/platform/httpx"
	"maach/services/api/internal/vendors"
)

// Handler serves the order endpoints for all three audiences. Each set of
// routes is mounted behind the middleware that establishes who is calling:
// any signed-in account for a customer's own orders, RequireStore for a
// store's, the admin role for the platform's.
type Handler struct {
	svc *Service
	hub *Hub
	log *zap.Logger
}

// NewHandler returns a Handler. hub is what the live order stream listens to.
func NewHandler(svc *Service, hub *Hub, log *zap.Logger) *Handler {
	return &Handler{svc: svc, hub: hub, log: log}
}

// CustomerRoutes mounts a customer's orders. The caller is authenticated.
// placing, when not nil, is a ceiling on how fast one account may place
// orders, on top of whatever covers the routes as a whole.
func (h *Handler) CustomerRoutes(r chi.Router, placing func(http.Handler) http.Handler) {
	r.Get("/", h.listMine)
	r.Get("/bought-before", h.boughtBefore)
	if placing != nil {
		r.With(placing).Post("/", h.place)
	} else {
		r.Post("/", h.place)
	}
	r.Get("/{id}", h.get(customer))
	r.Get("/{id}/events", h.stream)
	r.Post("/{id}/cancel", h.move(customer, StatusCancelled, false))
	r.Post("/{id}/review", h.review)
	r.Post("/{id}/review/photos", h.presignReviewPhoto)
	r.Post("/{id}/issue", h.reportIssue)
	r.Post("/{id}/issue/photos", h.presignIssuePhoto)
}

// VendorRoutes mounts a store's orders. The caller is behind RequireStore.
func (h *Handler) VendorRoutes(r chi.Router) {
	r.Get("/", h.listForStore)
	r.Get("/{id}", h.get(storeOwner))
	r.Post("/{id}/accept", h.move(storeOwner, StatusAccepted, false))
	// A store has to say why it is turning an order down; the customer is told.
	r.Post("/{id}/decline", h.move(storeOwner, StatusDeclined, true))
	r.Post("/{id}/preparing", h.move(storeOwner, StatusPreparing, false))
	r.Post("/{id}/ready", h.move(storeOwner, StatusReadyForPickup, false))
	r.Post("/{id}/out-for-delivery", h.move(storeOwner, StatusOutForDelivery, false))
	r.Post("/{id}/delivered", h.move(storeOwner, StatusDelivered, false))
	r.Post("/{id}/cash", h.recordCash(storeOwner))
}

// AdminRoutes mounts the platform's view of orders. The caller is an admin.
func (h *Handler) AdminRoutes(r chi.Router) {
	r.Get("/", h.listAll)
	r.Get("/{id}", h.get(admin))
	r.Post("/{id}/cancel", h.move(admin, StatusCancelled, true))
	// For a shop that cannot record its own: support writes down what the
	// shop tells it.
	r.Post("/{id}/cash", h.recordCash(admin))
	r.Post("/{id}/issue/resolve", h.resolveIssue)
}

// AdminReviewRoutes mounts what an admin can do to a review. The caller is an admin.
func (h *Handler) AdminReviewRoutes(r chi.Router) {
	r.Post("/{id}/hide", h.hideReview(true))
	r.Post("/{id}/unhide", h.hideReview(false))
}

// An actorFunc says in what capacity the caller of a route acts. It is false
// only if the route was mounted without its middleware.
type actorFunc func(r *http.Request) (Actor, bool)

func customer(r *http.Request) (Actor, bool) {
	p, ok := auth.PrincipalFrom(r.Context())
	return AsCustomer(p.UserID), ok
}

func storeOwner(r *http.Request) (Actor, bool) {
	store, ok := vendors.StoreFrom(r.Context())
	return AsVendor(store.OwnerUserID, store.ID), ok
}

func admin(r *http.Request) (Actor, bool) {
	p, ok := auth.PrincipalFrom(r.Context())
	return AsAdmin(p.UserID), ok && p.Role == auth.RoleAdmin
}

type lineBody struct {
	VendorItemID  uuid.UUID `json:"vendor_item_id" validate:"required"`
	CutCode       string    `json:"cut_code" validate:"required,max=20"`
	QuantityGrams int32     `json:"quantity_grams" validate:"required,min=1,max=1000000"`
}

// cartBody is a cart as the client sends it. There is nowhere in it to put a
// price: the server works every amount out from the store's listings.
type cartBody struct {
	VendorID  uuid.UUID  `json:"vendor_id" validate:"required"`
	AddressID uuid.UUID  `json:"address_id" validate:"required"`
	Items     []lineBody `json:"items" validate:"required,min=1,max=30,dive"`
}

func (b cartBody) cart() Cart {
	c := Cart{VendorID: b.VendorID, AddressID: b.AddressID, Lines: make([]CartLine, len(b.Items))}
	for i, it := range b.Items {
		c.Lines[i] = CartLine(it)
	}
	return c
}

// QuoteResponse is a priced cart.
type QuoteResponse struct {
	Store            StoreResponse  `json:"store"`
	Items            []ItemResponse `json:"items"`
	SubtotalPaise    int64          `json:"subtotal_paise"`
	CuttingPaise     int64          `json:"cutting_paise"`
	DeliveryFeePaise int64          `json:"delivery_fee_paise"`
	TotalPaise       int64          `json:"total_paise"`
	// MinOrderPaise is the store's minimum for fish and cutting together.
	MinOrderPaise int32 `json:"min_order_paise"`
	MeetsMinimum  bool  `json:"meets_minimum"`
	// FreeDeliveryAbovePaise is the value of fish and cutting at which the
	// store delivers free; null if it never does, or always does. With the
	// totals above it says how much more would save the fee.
	FreeDeliveryAbovePaise *int32 `json:"free_delivery_above_paise"`
	// StoreOpen is whether the store would take the order now; NextOpenAt is
	// when it next will, if that can be said.
	StoreOpen  bool       `json:"store_open"`
	NextOpenAt *time.Time `json:"next_open_at"`
	// PaymentMethods are the ways this order could be paid for today.
	PaymentMethods []string `json:"payment_methods"`
}

// Price answers POST /v1/cart/price: what a cart would cost if ordered now.
func (h *Handler) Price(w http.ResponseWriter, r *http.Request) {
	who, ok := customer(r)
	if !ok {
		httpx.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "missing bearer token")
		return
	}
	var body cartBody
	if !httpx.Bind(w, r, &body) {
		return
	}
	q, err := h.svc.Quote(r.Context(), who.UserID, body.cart())
	if err != nil {
		h.fail(w, r, "price cart", err)
		return
	}

	res := QuoteResponse{
		Store: StoreResponse{
			ID: q.Store.ID, Name: q.Store.Name, Slug: q.Store.Slug, Phone: q.Store.Phone,
			UsualDeliveryMinutes: q.UsualDeliveryMinutes,
		},
		Items:         make([]ItemResponse, len(q.Lines)),
		SubtotalPaise: q.Totals.SubtotalPaise, CuttingPaise: q.Totals.CuttingPaise,
		DeliveryFeePaise: q.Totals.DeliveryFeePaise, TotalPaise: q.Totals.TotalPaise,
		MinOrderPaise: q.Store.MinOrderPaise, MeetsMinimum: q.MeetsMinimum,
		StoreOpen: q.StoreOpen, NextOpenAt: q.NextOpenAt,
		PaymentMethods: []string{},
	}
	// A threshold is only worth stating where there is a fee to be saved.
	if q.Store.DeliveryFeePaise > 0 {
		res.FreeDeliveryAbovePaise = q.Store.FreeDeliveryAbovePaise
	}
	if q.Store.CodEnabled {
		res.PaymentMethods = append(res.PaymentMethods, PaymentCOD)
	}
	for i, l := range q.Lines {
		res.Items[i] = ItemResponse{
			VendorItemID: l.VendorItemID, Fish: l.Fish, Names: l.Names, CutCode: l.CutCode, CutNames: l.CutNames,
			QuantityGrams: l.QuantityGrams, PricePerKgPaise: l.PricePerKgPaise,
			CutSurchargePerKgPaise: l.CutSurchargePerKgPaise,
			LineTotalPaise:         l.LineTotalPaise,
			AfterCutPercent:        l.AfterCutPercent, PiecesPerKg: l.PiecesPerKg,
		}
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

// orderBody is a cart plus how to pay for it. The cart's fields are written
// out again rather than embedded so that a validation error names "items[0]"
// and not a Go type.
type orderBody struct {
	VendorID      uuid.UUID  `json:"vendor_id" validate:"required"`
	AddressID     uuid.UUID  `json:"address_id" validate:"required"`
	Items         []lineBody `json:"items" validate:"required,min=1,max=30,dive"`
	PaymentMethod string     `json:"payment_method" validate:"required,oneof=cod razorpay"`
	CustomerNote  *string    `json:"customer_note" validate:"omitempty,max=500"`
	// ExpectedTotalPaise is the total the customer saw; see NewOrder.
	ExpectedTotalPaise *int64 `json:"expected_total_paise" validate:"omitempty,min=1"`
}

func (b orderBody) cart() Cart {
	return cartBody{VendorID: b.VendorID, AddressID: b.AddressID, Items: b.Items}.cart()
}

// idempotencyKey is what a client may send as Idempotency-Key: a UUID fits,
// and so does anything else of a sensible length without odd characters.
var idempotencyKey = regexp.MustCompile(`^[A-Za-z0-9_-]{8,64}$`)

// place answers POST /v1/orders. 201 for a new order; 200 when the key names
// an order this request already created, so a client that lost the first
// response can simply send the request again.
func (h *Handler) place(w http.ResponseWriter, r *http.Request) {
	who, ok := customer(r)
	if !ok {
		httpx.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "missing bearer token")
		return
	}
	key := r.Header.Get("Idempotency-Key")
	if !idempotencyKey.MatchString(key) {
		httpx.WriteError(w, r, http.StatusBadRequest, "idempotency_key_required",
			"send an Idempotency-Key header: 8 to 64 letters, digits, hyphens or underscores, new for each order")
		return
	}
	var body orderBody
	if !httpx.Bind(w, r, &body) {
		return
	}

	order, created, err := h.svc.Place(r.Context(), who.UserID, NewOrder{
		Cart: body.cart(), PaymentMethod: body.PaymentMethod, Note: body.CustomerNote, IdempotencyKey: key,
		ExpectedTotalPaise: body.ExpectedTotalPaise,
	})
	if err != nil {
		h.fail(w, r, "place order", err)
		return
	}
	httpx.AddLogField(r.Context(), "order_id", order.ID.String())
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	httpx.WriteJSON(w, status, NewDetailResponse(order))
}

func (h *Handler) get(as actorFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		who, id, ok := h.actorAndOrder(w, r, as)
		if !ok {
			return
		}
		order, err := h.svc.GetFor(r.Context(), id, who)
		if err != nil {
			h.fail(w, r, "get order", err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, NewDetailResponse(order))
	}
}

type reasonBody struct {
	Reason string `json:"reason" validate:"required,notblank,max=200"`
}

// move returns the handler for one arrow of the machine. Whether the caller
// may follow it, from wherever the order now is, is decided by Transition.
func (h *Handler) move(as actorFunc, to string, needsReason bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		who, id, ok := h.actorAndOrder(w, r, as)
		if !ok {
			return
		}
		var note *string
		if needsReason {
			var body reasonBody
			if !httpx.Bind(w, r, &body) {
				return
			}
			note = &body.Reason
		}
		order, err := h.svc.Transition(r.Context(), id, to, who, note)
		if err != nil {
			h.fail(w, r, "move order to "+to, err)
			return
		}
		httpx.AddLogField(r.Context(), "order_id", id.String())
		httpx.WriteJSON(w, http.StatusOK, NewDetailResponse(order))
	}
}

func (h *Handler) actorAndOrder(w http.ResponseWriter, r *http.Request, as actorFunc) (Actor, uuid.UUID, bool) {
	who, ok := as(r)
	if !ok {
		httpx.WriteError(w, r, http.StatusForbidden, "forbidden", "this account cannot do that")
		return Actor{}, uuid.Nil, false
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, r, http.StatusNotFound, "not_found", "order not found")
		return Actor{}, uuid.Nil, false
	}
	return who, id, true
}

// wordsOrNil returns text someone typed without the space around it, or nil
// if there is nothing else: words that are only spaces are no words.
func wordsOrNil(text *string) *string {
	if text == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*text)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

// reviewBody is what a customer says about a delivered order. The overall
// rating is asked of everyone; the rest is theirs to add.
type reviewBody struct {
	Rating         int16   `json:"rating" validate:"required,min=1,max=5"`
	FishRating     *int16  `json:"fish_rating" validate:"omitempty,min=1,max=5"`
	DeliveryRating *int16  `json:"delivery_rating" validate:"omitempty,min=1,max=5"`
	Text           *string `json:"text" validate:"omitempty,max=1000"`
	// Photos are keys from POST /v1/orders/{id}/review/photos, in the order
	// they are to be shown.
	Photos []string `json:"photos" validate:"omitempty,max=3,dive,min=1,max=200"`
}

func (h *Handler) review(w http.ResponseWriter, r *http.Request) {
	who, id, ok := h.actorAndOrder(w, r, customer)
	if !ok {
		return
	}
	var body reviewBody
	if !httpx.Bind(w, r, &body) {
		return
	}
	order, err := h.svc.Review(r.Context(), who.UserID, id, NewReview{
		Rating: body.Rating, FishRating: body.FishRating, DeliveryRating: body.DeliveryRating,
		Text: wordsOrNil(body.Text), Photos: body.Photos,
	})
	if err != nil {
		h.fail(w, r, "review order", err)
		return
	}
	httpx.AddLogField(r.Context(), "order_id", id.String())
	httpx.WriteJSON(w, http.StatusCreated, NewDetailResponse(order))
}

func (h *Handler) listMine(w http.ResponseWriter, r *http.Request) {
	who, ok := customer(r)
	if !ok {
		httpx.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "missing bearer token")
		return
	}
	search, ok := searchFrom(r.URL.Query().Get("q"))
	if !ok {
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid_query",
			"q must be at most "+strconv.Itoa(maxSearchLength)+" characters")
		return
	}
	h.list(w, r, func(f Filter, p Page) ([]Summary, error) {
		f.Search = search
		return h.svc.ListForCustomer(r.Context(), who.UserID, f, p)
	})
}

// maxSearchLength is longer than any order number or fish name.
const maxSearchLength = 60

// searchFrom tidies what a customer typed to find an order: the spaces round
// it go, and so does a leading "#", which order numbers are written with on
// screen and not stored with. It reports false for text too long to be either
// a number or a name.
func searchFrom(raw string) (search string, ok bool) {
	search = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(raw), "#"))
	return search, utf8.RuneCountInString(search) <= maxSearchLength
}

func (h *Handler) listForStore(w http.ResponseWriter, r *http.Request) {
	who, ok := storeOwner(r)
	if !ok {
		httpx.WriteError(w, r, http.StatusForbidden, "forbidden", "this account cannot do that")
		return
	}
	h.list(w, r, func(f Filter, p Page) ([]Summary, error) {
		return h.svc.ListForVendor(r.Context(), who.VendorID, f, p)
	})
}

func (h *Handler) listAll(w http.ResponseWriter, r *http.Request) {
	var store uuid.NullUUID
	if raw := r.URL.Query().Get("vendor_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			httpx.WriteError(w, r, http.StatusBadRequest, "invalid_vendor_id", "vendor_id must be a store's id")
			return
		}
		store = uuid.NullUUID{UUID: id, Valid: true}
	}
	h.list(w, r, func(f Filter, p Page) ([]Summary, error) {
		return h.svc.ListForAdmin(r.Context(), store, f, p)
	})
}

var statuses = map[string]bool{
	StatusCreated: true, StatusPlaced: true, StatusAccepted: true, StatusPreparing: true,
	StatusReadyForPickup: true, StatusOutForDelivery: true, StatusDelivered: true,
	StatusPaymentFailed: true, StatusDeclined: true, StatusCancelled: true,
}

// dateLayout is how ?from and ?to are written: a calendar day.
const dateLayout = "2006-01-02"

// filterFrom reads the narrowing all three lists share.
//
//   - status: one or more statuses, separated by commas or given as repeated
//     parameters.
//   - from, to: the first and the last day, both included, on which the
//     orders were made. A day is a day in India, like the store's hours.
//   - issue: "open" or "resolved", for the orders with a problem reported
//     that is still waiting for an answer, or has had one.
//
// It returns the code and message of the 400 to answer with when one of them
// is not what it should be.
func filterFrom(query url.Values) (f Filter, code, message string) {
	seen := map[string]bool{}
	for _, raw := range query["status"] {
		for _, status := range strings.Split(raw, ",") {
			if status == "" {
				continue
			}
			if !statuses[status] {
				return Filter{}, "invalid_status", "status must be order statuses, such as placed or delivered"
			}
			if !seen[status] {
				seen[status] = true
				f.Statuses = append(f.Statuses, status)
			}
		}
	}
	switch issue := query.Get("issue"); issue {
	case "", IssueOpen, IssueResolved:
		f.Issue = issue
	default:
		return Filter{}, "invalid_issue", "issue must be open or resolved"
	}
	switch payment := query.Get("payment"); payment {
	case "", PaymentCODDue, PaymentCODShort, PaymentPaid, PaymentVoid:
		f.Payment = payment
	default:
		return Filter{}, "invalid_payment", "payment must be cod_due, cod_short, paid or void"
	}
	day := func(name string) (*time.Time, bool) {
		raw := query.Get(name)
		if raw == "" {
			return nil, true
		}
		t, err := time.ParseInLocation(dateLayout, raw, vendors.IST)
		if err != nil {
			return nil, false
		}
		return &t, true
	}
	from, ok := day("from")
	to, ok2 := day("to")
	if !ok || !ok2 {
		return Filter{}, "invalid_date", "from and to must be dates such as 2026-12-15"
	}
	if from != nil && to != nil && to.Before(*from) {
		return Filter{}, "invalid_date", "to must not be earlier than from"
	}
	f.From = from
	if to != nil {
		// "To the 15th" includes the whole of the 15th.
		next := to.AddDate(0, 0, 1)
		f.Before = &next
	}
	return f, "", ""
}

// list reads the paging and the narrowing that all three lists share, runs
// the query one row long to learn whether there is a next page, and writes
// the page.
func (h *Handler) list(w http.ResponseWriter, r *http.Request, query func(f Filter, p Page) ([]Summary, error)) {
	limit, cursor, err := httpx.PageParams(r)
	if err != nil {
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid_page", "limit must be 1 to 100 and cursor must come from next_cursor")
		return
	}
	filter, code, message := filterFrom(r.URL.Query())
	if code != "" {
		httpx.WriteError(w, r, http.StatusBadRequest, code, message)
		return
	}
	p := Page{Limit: int32(limit) + 1} //nolint:gosec // limit is bounded by PageParams
	if cursor != nil {
		p.Before = &Position{CreatedAt: cursor.CreatedAt, ID: cursor.ID}
	}

	rows, err := query(filter, p)
	if err != nil {
		httpx.WriteInternal(w, r, h.log, "list orders", err)
		return
	}
	page := httpx.Page[Response]{Items: make([]Response, 0, len(rows))}
	if len(rows) > limit {
		rows = rows[:limit]
		last := rows[len(rows)-1]
		next := httpx.Cursor{CreatedAt: last.CreatedAt, ID: last.ID}.Encode()
		page.NextCursor = &next
	}
	for _, row := range rows {
		page.Items = append(page.Items, NewResponse(row))
	}
	httpx.WriteJSON(w, http.StatusOK, page)
}

// fail writes the response for an error from the service. Every outcome a
// client can do something about has its own code.
func (h *Handler) fail(w http.ResponseWriter, r *http.Request, op string, err error) {
	var (
		cart   *CartError
		price  *PriceChangedError
		photos *PhotoUploadLimitError
	)
	switch {
	case errors.As(err, &photos):
		// Too many reviews or reports with photographs in the hour.
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(photos.RetryAfter.Seconds()))))
		httpx.WriteError(w, r, http.StatusTooManyRequests, "rate_limited", "too many photographs sent; try again later")
	case errors.As(err, &price):
		httpx.WriteError(w, r, http.StatusConflict, "price_changed",
			"the store changed a price while you were ordering; check the new total and order again")
	case errors.Is(err, ErrOwnStore):
		httpx.WriteError(w, r, http.StatusForbidden, "own_store", "you cannot order from your own store")
	case errors.Is(err, ErrTooManyOpenOrders):
		httpx.WriteError(w, r, http.StatusConflict, "too_many_open_orders",
			"you already have "+strconv.Itoa(MaxOpenOrders)+" orders on the way; order again once one has arrived")
	case errors.Is(err, ErrOrderingPaused):
		httpx.WriteError(w, r, http.StatusTooManyRequests, "ordering_paused",
			"several of your recent orders were cancelled or declined; you can order again tomorrow")
	case errors.As(err, &cart):
		fields := make(map[string]string, len(cart.Lines))
		for i, problem := range cart.Lines {
			fields["items["+strconv.Itoa(i)+"]"] = problem
		}
		httpx.WriteFieldErrors(w, r, "cart_invalid", "some items in the cart cannot be ordered as asked", fields)
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, r, http.StatusNotFound, "not_found", "order not found")
	case errors.Is(err, ErrStoreNotFound):
		httpx.WriteError(w, r, http.StatusNotFound, "store_not_found", "no such store")
	case errors.Is(err, ErrAddressNotFound):
		httpx.WriteError(w, r, http.StatusUnprocessableEntity, "address_not_found", "that is not one of your saved addresses")
	case errors.Is(err, ErrOutsideDeliveryArea):
		httpx.WriteError(w, r, http.StatusUnprocessableEntity, "outside_delivery_area", "this store does not deliver to that address")
	case errors.Is(err, ErrOrderTooLarge):
		httpx.WriteError(w, r, http.StatusUnprocessableEntity, "order_too_large", "an order can be worth at most Rs 1,00,000")
	case errors.Is(err, ErrBelowMinimum):
		httpx.WriteError(w, r, http.StatusUnprocessableEntity, "below_minimum_order", "the cart is below this store's minimum order")
	case errors.Is(err, ErrPaymentMethodUnavailable):
		httpx.WriteError(w, r, http.StatusUnprocessableEntity, "payment_method_unavailable", "that payment method cannot be used for this order")
	case errors.Is(err, ErrKeyReused):
		httpx.WriteError(w, r, http.StatusUnprocessableEntity, "idempotency_key_reused", "this Idempotency-Key was already used for a different order")
	case errors.Is(err, ErrStoreClosed):
		httpx.WriteError(w, r, http.StatusConflict, "store_closed", "this store is not taking orders right now")
	case errors.Is(err, ErrNotDelivered):
		httpx.WriteError(w, r, http.StatusConflict, "order_not_delivered", "an order can be reviewed once it has been delivered")
	case errors.Is(err, ErrAlreadyReviewed):
		httpx.WriteError(w, r, http.StatusConflict, "already_reviewed", "this order has been reviewed already")
	case errors.Is(err, ErrIssueNotDelivered):
		httpx.WriteError(w, r, http.StatusConflict, "order_not_delivered", "a problem can be reported once the order has been delivered")
	case errors.Is(err, ErrIssueTooLate):
		httpx.WriteError(w, r, http.StatusConflict, "issue_window_closed", "a problem can be reported for a day after delivery")
	case errors.Is(err, ErrAlreadyReported):
		httpx.WriteError(w, r, http.StatusConflict, "already_reported", "a problem has been reported with this order already")
	case errors.Is(err, ErrIssueNeedsPhoto):
		httpx.WriteInvalidField(w, r, "photos", "must hold at least one photograph for this kind of problem")
	case errors.Is(err, ErrIssueNeedsNote):
		httpx.WriteInvalidField(w, r, "note", "must say what the problem was")
	case errors.Is(err, ErrNoIssue):
		httpx.WriteError(w, r, http.StatusNotFound, "no_issue", "no problem has been reported with this order")
	case errors.Is(err, ErrIssueResolved):
		httpx.WriteError(w, r, http.StatusConflict, "issue_resolved", "this report has been answered already")
	case errors.Is(err, ErrPhotoMissing):
		httpx.WriteInvalidField(w, r, "photos", "names a photograph that was not uploaded for this")
	case errors.Is(err, ErrPhotoInvalid):
		httpx.WriteInvalidField(w, r, "photos", "must be JPEG photographs of at most 1.5 MB and 2048 pixels a side")
	case errors.Is(err, ErrTooManyPhotos):
		httpx.WriteInvalidField(w, r, "photos", "can hold at most three photographs, each once")
	case errors.Is(err, ErrNotCashOrder):
		httpx.WriteError(w, r, http.StatusConflict, "not_cash_order", "this order is not paid for in cash")
	case errors.Is(err, ErrCashBeforeDelivery):
		httpx.WriteError(w, r, http.StatusConflict, "cash_before_delivery", "cash can be recorded once the order has been delivered")
	case errors.Is(err, ErrCashAlreadyRecorded):
		httpx.WriteError(w, r, http.StatusConflict, "cash_already_recorded", "a different amount is already recorded for this order; MAACH support can settle it")
	case errors.Is(err, ErrCashMoreThanDue):
		httpx.WriteInvalidField(w, r, "collected_paise", "cannot be more than the order came to")
	case errors.Is(err, ErrCashShortNeedsNote):
		httpx.WriteInvalidField(w, r, "note", "must say why less than the bill was collected")
	case errors.Is(err, ErrInvalidTransition):
		httpx.WriteError(w, r, http.StatusConflict, "invalid_transition", "the order has moved on and can no longer do that")
	default:
		httpx.WriteInternal(w, r, h.log, op, err)
	}
}

// cashBody is how much cash was taken for an order. There is no "paid in
// full" switch: whoever took the money types or confirms the figure, so that
// what is recorded is something a person looked at.
type cashBody struct {
	// CollectedPaise is a pointer so that leaving it out is told from zero,
	// which is a real answer: the customer took the fish and paid nothing.
	CollectedPaise *int32  `json:"collected_paise" validate:"required,min=0,max=10000000"`
	Note           *string `json:"note" validate:"omitempty,max=300"`
}

// recordCash handles POST .../orders/{id}/cash for a store or an admin.
func (h *Handler) recordCash(as actorFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		who, id, ok := h.actorAndOrder(w, r, as)
		if !ok {
			return
		}
		var body cashBody
		if !httpx.Bind(w, r, &body) {
			return
		}
		order, err := h.svc.RecordCash(r.Context(), id, who, *body.CollectedPaise, body.Note)
		if err != nil {
			h.fail(w, r, "record cash", err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, NewDetailResponse(order))
	}
}

// presignPhotoBody is the size of the photograph about to be uploaded. The
// upload URL accepts exactly that many bytes of JPEG.
type presignPhotoBody struct {
	SizeBytes int64 `json:"size_bytes" validate:"required,min=1,max=1500000"`
}

// presignReviewPhoto handles POST /v1/orders/{id}/review/photos: where to
// upload one photograph for the review of a delivered order.
func (h *Handler) presignReviewPhoto(w http.ResponseWriter, r *http.Request) {
	who, id, ok := h.actorAndOrder(w, r, customer)
	if !ok {
		return
	}
	var body presignPhotoBody
	if !httpx.Bind(w, r, &body) {
		return
	}
	upload, err := h.svc.PresignReviewPhoto(r.Context(), who.UserID, id, body.SizeBytes)
	h.writeUpload(w, r, "presign review photo", upload, err)
}

// writeUpload answers a request for somewhere to upload a photograph.
func (h *Handler) writeUpload(w http.ResponseWriter, r *http.Request, op string, upload PhotoUpload, err error) {
	var limit *PhotoUploadLimitError
	if errors.As(err, &limit) {
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(limit.RetryAfter.Seconds()))))
		httpx.WriteError(w, r, http.StatusTooManyRequests, "rate_limited", "too many uploads; try again later")
		return
	}
	if err != nil {
		h.fail(w, r, op, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, upload)
}

// issueBody is what a customer says was wrong with a delivered order.
type issueBody struct {
	Kind string  `json:"kind" validate:"required,oneof=short_weight not_fresh wrong_item wrong_cut missing_item damaged other"`
	Note *string `json:"note" validate:"omitempty,max=1000"`
	// Photos are keys from POST /v1/orders/{id}/issue/photos, in the order
	// they are to be shown.
	Photos []string `json:"photos" validate:"omitempty,max=3,dive,min=1,max=200"`
}

// reportIssue handles POST /v1/orders/{id}/issue: the customer says something
// was wrong with a delivered order.
func (h *Handler) reportIssue(w http.ResponseWriter, r *http.Request) {
	who, id, ok := h.actorAndOrder(w, r, customer)
	if !ok {
		return
	}
	var body issueBody
	if !httpx.Bind(w, r, &body) {
		return
	}
	order, err := h.svc.ReportIssue(r.Context(), who.UserID, id, NewIssue{
		Kind: body.Kind, Note: wordsOrNil(body.Note), Photos: body.Photos,
	})
	if err != nil {
		h.fail(w, r, "report a problem with an order", err)
		return
	}
	httpx.AddLogField(r.Context(), "order_id", id.String())
	httpx.WriteJSON(w, http.StatusCreated, NewDetailResponse(order))
}

// presignIssuePhoto handles POST /v1/orders/{id}/issue/photos: where to
// upload one photograph for a report of a problem.
func (h *Handler) presignIssuePhoto(w http.ResponseWriter, r *http.Request) {
	who, id, ok := h.actorAndOrder(w, r, customer)
	if !ok {
		return
	}
	var body presignPhotoBody
	if !httpx.Bind(w, r, &body) {
		return
	}
	upload, err := h.svc.PresignIssuePhoto(r.Context(), who.UserID, id, body.SizeBytes)
	h.writeUpload(w, r, "presign issue photo", upload, err)
}

// resolveBody is what an admin decided about a report, in words the customer
// will read.
type resolveBody struct {
	Resolution string `json:"resolution" validate:"required,max=400"`
}

// resolveIssue handles POST /v1/admin/orders/{id}/issue/resolve.
func (h *Handler) resolveIssue(w http.ResponseWriter, r *http.Request) {
	who, id, ok := h.actorAndOrder(w, r, admin)
	if !ok {
		return
	}
	var body resolveBody
	if !httpx.Bind(w, r, &body) {
		return
	}
	resolution := strings.TrimSpace(body.Resolution)
	if resolution == "" {
		httpx.WriteInvalidField(w, r, "resolution", "must say what was decided")
		return
	}
	order, err := h.svc.ResolveIssue(r.Context(), who.UserID, id, resolution)
	if err != nil {
		h.fail(w, r, "resolve the report on an order", err)
		return
	}
	httpx.AddLogField(r.Context(), "order_id", id.String())
	httpx.WriteJSON(w, http.StatusOK, NewDetailResponse(order))
}

// hideReview handles POST /v1/admin/reviews/{id}/hide and /unhide.
func (h *Handler) hideReview(hidden bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := uuid.Parse(chi.URLParam(r, "id"))
		if err != nil {
			httpx.WriteError(w, r, http.StatusNotFound, "not_found", "review not found")
			return
		}
		review, err := h.svc.SetReviewHidden(r.Context(), id, hidden)
		if errors.Is(err, ErrReviewNotFound) {
			httpx.WriteError(w, r, http.StatusNotFound, "not_found", "review not found")
			return
		}
		if err != nil {
			httpx.WriteInternal(w, r, h.log, "hide review", err)
			return
		}
		httpx.AddLogField(r.Context(), "review_id", id.String())
		httpx.WriteJSON(w, http.StatusOK, newReviewResponse(review))
	}
}

// BoughtBefore is one fish a customer has had delivered: the last time, from
// whom, and how they took it.
type BoughtBefore struct {
	FishID        uuid.UUID `json:"fish_id"`
	VendorID      uuid.UUID `json:"vendor_id"`
	VendorItemID  uuid.UUID `json:"vendor_item_id"`
	CutCode       string    `json:"cut_code"`
	QuantityGrams int32     `json:"quantity_grams"`
	DeliveredAt   time.Time `json:"delivered_at"`
}

// boughtBefore handles GET /v1/orders/bought-before: what "Buy again" is
// built from. It says what was bought, not whether it can be bought now; the
// client sets it against what is on sale.
func (h *Handler) boughtBefore(w http.ResponseWriter, r *http.Request) {
	who, ok := customer(r)
	if !ok {
		httpx.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "missing bearer token")
		return
	}
	bought, err := h.svc.BoughtBefore(r.Context(), who.UserID)
	if err != nil {
		httpx.WriteInternal(w, r, h.log, "list bought before", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, struct {
		Items []BoughtBefore `json:"items"`
	}{Items: bought})
}
