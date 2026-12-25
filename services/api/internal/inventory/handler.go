package inventory

import (
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"go.uber.org/zap"

	"maach/services/api/internal/i18n"
	"maach/services/api/internal/platform/httpx"
	"maach/services/api/internal/vendors"
)

// Limits on a listing. They are product limits, tighter than what the columns
// can hold, and are repeated in the `validate` tags below because tags cannot
// reference constants.
//
//	price     Rs 1 to Rs 50,000 per kg (the dearest ilish is about Rs 4,000)
//	stock     up to 2,000 kg
//	min order 50 g to 20 kg
//	step      50 g to 5 kg
//	surcharge up to Rs 5,000 per kg
const (
	maxTags      = 8
	maxTagLength = 24
)

var skuPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,31}$`)

// Handler exposes a store's inventory to its owner.
type Handler struct {
	svc *Service
	log *zap.Logger
}

// NewHandler returns the inventory HTTP handler.
func NewHandler(svc *Service, log *zap.Logger) *Handler {
	return &Handler{svc: svc, log: log}
}

// Routes returns the router mounted at /v1/vendor/items. The caller puts it
// behind vendors.RequireStore and vendors.RequireApproved, so every handler
// here can rely on vendors.StoreFrom.
func (h *Handler) Routes() chi.Router {
	r := chi.NewRouter()
	r.Get("/", h.list)
	r.Post("/", h.create)
	r.Post("/bulk-status", h.bulkStatus)
	r.Get("/{id}", h.get)
	r.Patch("/{id}", h.update)
	r.Delete("/{id}", h.remove)
	return r
}

type cutBody struct {
	Code                string `json:"code" validate:"required,oneof=whole cleaned bengali_cut curry_cut steaks fillet"`
	SurchargePerKgPaise int32  `json:"surcharge_per_kg_paise" validate:"min=0,max=500000"`
	// What the store says of this cut, each a range and each optional. That a
	// range runs upwards and lies within its limits is checked by checkCuts.
	AfterCutPercent *Span `json:"after_cut_percent"`
	PiecesPerKg     *Span `json:"pieces_per_kg"`
}

// dealBody is a deal as a store sends it. Whether it is below the listing's
// price, and ends when a deal may, is for the service and the table to say:
// both depend on more than this body.
type dealBody struct {
	PricePerKgPaise int32     `json:"price_per_kg_paise" validate:"min=100,max=5000000"`
	EndsAt          time.Time `json:"ends_at" validate:"required"`
}

type createBody struct {
	FishID          string     `json:"fish_id" validate:"required,uuid"`
	Sku             *string    `json:"sku"`
	NamesOverride   i18n.Names `json:"names_override"`
	PricePerKgPaise *int32     `json:"price_per_kg_paise" validate:"required,min=100,max=5000000"`
	StockGrams      int32      `json:"stock_grams" validate:"min=0,max=2000000"`
	MinOrderGrams   *int32     `json:"min_order_grams" validate:"omitempty,min=50,max=20000"`
	StepGrams       *int32     `json:"step_grams" validate:"omitempty,min=50,max=5000"`
	Grade           *string    `json:"grade" validate:"omitempty,max=30"`
	Tags            []string   `json:"tags"`
	Status          *string    `json:"status" validate:"omitempty,oneof=in_stock out_of_stock hidden"`
	Cuts            []cutBody  `json:"cuts" validate:"required,min=1,max=6,dive"`
	Deal            *dealBody  `json:"deal"`
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	store, _ := vendors.StoreFrom(r.Context())

	var body createBody
	if !httpx.Bind(w, r, &body) {
		return
	}
	cuts, ok := checkCuts(w, r, body.Cuts)
	if !ok || !checkTags(w, r, body.Tags) {
		return
	}
	sku, ok := checkSku(w, r, body.Sku)
	if !ok {
		return
	}

	in := NewItem{
		FishID:          uuid.MustParse(body.FishID), // the uuid tag has already checked it
		Sku:             sku,
		NamesOverride:   body.NamesOverride,
		PricePerKgPaise: *body.PricePerKgPaise,
		StockGrams:      body.StockGrams,
		MinOrderGrams:   500,
		StepGrams:       250,
		Grade:           blankToNil(body.Grade),
		Tags:            body.Tags,
		Status:          body.Status,
		Cuts:            cuts,
	}
	if body.MinOrderGrams != nil {
		in.MinOrderGrams = *body.MinOrderGrams
	}
	if body.StepGrams != nil {
		in.StepGrams = *body.StepGrams
	}
	if body.Deal != nil {
		in.Deal = &Deal{PricePerKgPaise: body.Deal.PricePerKgPaise, EndsAt: body.Deal.EndsAt}
	}

	item, err := h.svc.Create(r.Context(), store.ID, in)
	if err != nil {
		h.writeError(w, r, "create item", err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, NewResponse(item))
}

type updateBody struct {
	PricePerKgPaise *int32                     `json:"price_per_kg_paise" validate:"omitempty,min=100,max=5000000"`
	StockGrams      *int32                     `json:"stock_grams" validate:"omitempty,min=0,max=2000000"`
	StockSeenGrams  *int32                     `json:"stock_seen_grams" validate:"omitempty,min=0,max=2000000"`
	MinOrderGrams   *int32                     `json:"min_order_grams" validate:"omitempty,min=50,max=20000"`
	StepGrams       *int32                     `json:"step_grams" validate:"omitempty,min=50,max=5000"`
	Sku             httpx.Nullable[string]     `json:"sku"`
	NamesOverride   httpx.Nullable[i18n.Names] `json:"names_override"`
	Grade           httpx.Nullable[string]     `json:"grade" validate:"omitempty,max=30"`
	Tags            *[]string                  `json:"tags"`
	Status          *string                    `json:"status" validate:"omitempty,oneof=in_stock out_of_stock hidden"`
	Cuts            *[]cutBody                 `json:"cuts" validate:"omitempty,min=1,max=6,dive"`
	// Deal set to null ends the deal; left out, it is not touched.
	Deal httpx.Nullable[dealBody] `json:"deal"`
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	store, _ := vendors.StoreFrom(r.Context())
	id, ok := itemID(w, r)
	if !ok {
		return
	}

	var body updateBody
	if !httpx.Bind(w, r, &body) {
		return
	}
	patch := Patch{
		PricePerKgPaise: body.PricePerKgPaise,
		StockGrams:      body.StockGrams,
		StockSeenGrams:  body.StockSeenGrams,
		MinOrderGrams:   body.MinOrderGrams,
		StepGrams:       body.StepGrams,
		NamesOverride:   body.NamesOverride,
		Tags:            body.Tags,
		Status:          body.Status,
	}
	if body.Cuts != nil {
		if patch.Cuts, ok = checkCuts(w, r, *body.Cuts); !ok {
			return
		}
	}
	if body.Tags != nil && !checkTags(w, r, *body.Tags) {
		return
	}
	if body.Sku.Set {
		sku, ok := checkSku(w, r, body.Sku.Value)
		if !ok {
			return
		}
		patch.Sku = httpx.Nullable[string]{Set: true, Value: sku}
	}
	if body.Grade.Set {
		patch.Grade = httpx.Nullable[string]{Set: true, Value: blankToNil(body.Grade.Value)}
	}
	if body.Deal.Set {
		patch.Deal.Set = true
		if deal := body.Deal.Value; deal != nil {
			patch.Deal.Value = &Deal{PricePerKgPaise: deal.PricePerKgPaise, EndsAt: deal.EndsAt}
		}
	}

	item, err := h.svc.Update(r.Context(), store.ID, id, patch)
	if err != nil {
		h.writeError(w, r, "update item", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, NewResponse(item))
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	store, _ := vendors.StoreFrom(r.Context())
	id, ok := itemID(w, r)
	if !ok {
		return
	}
	item, err := h.svc.Get(r.Context(), store.ID, id)
	if err != nil {
		h.writeError(w, r, "get item", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, NewResponse(item))
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	store, _ := vendors.StoreFrom(r.Context())

	limit, cursor, err := httpx.PageParams(r)
	if err != nil {
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid_page", "limit must be 1 to 100 and cursor must come from next_cursor")
		return
	}
	// One extra row tells us whether there is a next page.
	filter := ListFilter{Before: cursor, Limit: limit + 1}
	if status := r.URL.Query().Get("status"); status != "" {
		switch status {
		case StatusInStock, StatusOutOfStock, StatusSoldOut, StatusHidden:
			filter.Status = &status
		default:
			httpx.WriteError(w, r, http.StatusBadRequest, "invalid_status", "status must be one of in_stock, out_of_stock, sold_out, hidden")
			return
		}
	}

	items, err := h.svc.List(r.Context(), store.ID, filter)
	if err != nil {
		httpx.WriteInternal(w, r, h.log, "list items", err)
		return
	}
	page := httpx.Page[Response]{Items: make([]Response, 0, limit)}
	if len(items) > limit {
		items = items[:limit]
		last := items[limit-1]
		next := httpx.Cursor{CreatedAt: last.CreatedAt, ID: last.ID}.Encode()
		page.NextCursor = &next
	}
	for _, it := range items {
		page.Items = append(page.Items, NewResponse(it))
	}
	httpx.WriteJSON(w, http.StatusOK, page)
}

func (h *Handler) remove(w http.ResponseWriter, r *http.Request) {
	store, _ := vendors.StoreFrom(r.Context())
	id, ok := itemID(w, r)
	if !ok {
		return
	}
	if err := h.svc.Remove(r.Context(), store.ID, id); err != nil {
		h.writeError(w, r, "remove item", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type bulkStatusBody struct {
	Status string `json:"status" validate:"required,oneof=in_stock out_of_stock"`
}

func (h *Handler) bulkStatus(w http.ResponseWriter, r *http.Request) {
	store, _ := vendors.StoreFrom(r.Context())
	var body bulkStatusBody
	if !httpx.Bind(w, r, &body) {
		return
	}
	result, err := h.svc.MarkAll(r.Context(), store.ID, body.Status)
	if err != nil {
		httpx.WriteInternal(w, r, h.log, "bulk status", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, result)
}

// writeError maps what the service can return to a response.
func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, op string, err error) {
	var moved *StockMovedError
	switch {
	case errors.As(err, &moved):
		httpx.WriteError(w, r, http.StatusConflict, "stock_changed",
			fmt.Sprintf("the stock changed while you were editing: it is now %d g. Nothing was saved; check the figure and save again", moved.NowGrams))
	case errors.Is(err, ErrItemNotFound):
		writeItemNotFound(w, r)
	case errors.Is(err, ErrUnknownFish):
		httpx.WriteInvalidField(w, r, "fish_id", "is not a fish in the catalogue")
	case errors.Is(err, ErrAlreadyListed):
		httpx.WriteError(w, r, http.StatusConflict, "already_listed", "your store already lists this fish; edit that listing instead")
	case errors.Is(err, ErrSkuTaken):
		httpx.WriteError(w, r, http.StatusConflict, "sku_taken", "another of your listings already uses this SKU")
	case errors.Is(err, ErrNeedsStock):
		httpx.WriteInvalidField(w, r, "status", "cannot be in_stock until stock covers at least one minimum order")
	case errors.Is(err, ErrDealNotBelowPrice):
		httpx.WriteInvalidField(w, r, "deal", "must be below the listing's price per kilogram")
	case errors.Is(err, ErrDealEnd):
		httpx.WriteInvalidField(w, r, "deal", "must end in the future, at most 7 days from now")
	case errors.Is(err, i18n.ErrInvalidNames):
		httpx.WriteInvalidField(w, r, "names_override", "needs an English name; names are en, bn and hi only, up to 60 characters each")
	default:
		httpx.WriteInternal(w, r, h.log, op, err)
	}
}

func writeItemNotFound(w http.ResponseWriter, r *http.Request) {
	httpx.WriteError(w, r, http.StatusNotFound, "not_found", "item not found")
}

func itemID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeItemNotFound(w, r)
		return uuid.Nil, false
	}
	return id, true
}

// checkCuts converts the request's cuts and rejects a cut listed twice, which
// would otherwise leave it unclear which surcharge applies, and a range that
// is not one.
func checkCuts(w http.ResponseWriter, r *http.Request, in []cutBody) ([]Cut, bool) {
	cuts := make([]Cut, len(in))
	seen := make(map[string]bool, len(in))
	for i, c := range in {
		if seen[c.Code] {
			httpx.WriteInvalidField(w, r, "cuts", "lists "+c.Code+" more than once")
			return nil, false
		}
		seen[c.Code] = true
		if !c.AfterCutPercent.within(MaxAfterCutPercent) {
			httpx.WriteInvalidField(w, r, "cuts", "has an after_cut_percent for "+c.Code+" that is not a range from 1 to 100")
			return nil, false
		}
		if !c.PiecesPerKg.within(MaxPiecesPerKg) {
			httpx.WriteInvalidField(w, r, "cuts", "has a pieces_per_kg for "+c.Code+" that is not a range from 1 to 500")
			return nil, false
		}
		cuts[i] = Cut(c)
	}
	return cuts, true
}

func checkTags(w http.ResponseWriter, r *http.Request, tags []string) bool {
	if len(tags) > maxTags {
		httpx.WriteInvalidField(w, r, "tags", "can hold at most 8 tags")
		return false
	}
	for _, tag := range tags {
		if len([]rune(strings.TrimSpace(tag))) > maxTagLength {
			httpx.WriteInvalidField(w, r, "tags", "has a tag longer than 24 characters")
			return false
		}
	}
	return true
}

// checkSku trims a SKU and checks its shape. A blank SKU means "no SKU".
func checkSku(w http.ResponseWriter, r *http.Request, sku *string) (*string, bool) {
	sku = blankToNil(sku)
	if sku != nil && !skuPattern.MatchString(*sku) {
		httpx.WriteInvalidField(w, r, "sku", "must be 1 to 32 letters, digits, dots, hyphens or underscores, starting with a letter or digit")
		return nil, false
	}
	return sku, true
}

func blankToNil(s *string) *string {
	if s == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*s)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}
