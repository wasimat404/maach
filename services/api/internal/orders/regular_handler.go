package orders

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"maach/services/api/internal/catalog"
	"maach/services/api/internal/i18n"
	"maach/services/api/internal/platform/httpx"
)

// RegularRoutes mounts a customer's regular orders. The caller is signed in.
func (h *Handler) RegularRoutes(r chi.Router) {
	r.Get("/", h.listRegular)
	r.Post("/", h.createRegular)
	r.Get("/{id}", h.getRegular)
	r.Patch("/{id}", h.changeRegular)
	r.Delete("/{id}", h.endRegular)
}

// dayLayout is how a calendar day is written in JSON.
const dayLayout = "2006-01-02"

// RegularItemResponse is one line of a regular order, named as the shop names
// it now.
type RegularItemResponse struct {
	VendorItemID  uuid.UUID            `json:"vendor_item_id"`
	Fish          catalog.FishResponse `json:"fish"`
	Names         i18n.Names           `json:"names"`
	CutCode       string               `json:"cut_code"`
	CutNames      i18n.Names           `json:"cut_names"`
	QuantityGrams int32                `json:"quantity_grams"`
}

// RegularRunResponse is what happened on one day a regular order came due.
type RegularRunResponse struct {
	On      string `json:"on"`
	Outcome string `json:"outcome"`
	// Reason is why the day was skipped; null for a day that was placed.
	Reason *string `json:"reason"`
	// OrderID and OrderNumber are the order that was placed; null for a day
	// that was skipped.
	OrderID     *uuid.UUID `json:"order_id"`
	OrderNumber *string    `json:"order_number"`
}

// RegularResponse is a regular order as JSON.
type RegularResponse struct {
	ID    uuid.UUID `json:"id"`
	Store struct {
		ID   uuid.UUID `json:"id"`
		Name string    `json:"name"`
		Slug string    `json:"slug"`
	} `json:"store"`
	Address struct {
		ID    uuid.UUID `json:"id"`
		Label string    `json:"label"`
		Line1 string    `json:"line1"`
		// Removed says the customer has since deleted the address. A regular
		// order to a removed address is paused the first day it comes due.
		Removed bool `json:"removed"`
	} `json:"address"`
	Items []RegularItemResponse `json:"items"`
	// Weekdays are the days it is placed on: 0 is Sunday, 6 is Saturday.
	Weekdays []int16 `json:"weekdays"`
	// PlaceAt is the time of day it is placed at, in India, as "07:30".
	PlaceAt       string `json:"place_at"`
	MaxTotalPaise *int32 `json:"max_total_paise"`
	Status        string `json:"status"`
	// NextOn is the next day it will be placed on; null unless it is active.
	NextOn    *string              `json:"next_on"`
	Runs      []RegularRunResponse `json:"runs"`
	CreatedAt time.Time            `json:"created_at"`
}

func newRegularResponse(r Regular) RegularResponse {
	res := RegularResponse{
		ID: r.ID, Items: make([]RegularItemResponse, len(r.Items)), Weekdays: r.Weekdays,
		PlaceAt:       fmt.Sprintf("%02d:%02d", r.PlaceAtMinute/60, r.PlaceAtMinute%60),
		MaxTotalPaise: r.MaxTotalPaise, Status: r.Status,
		Runs: make([]RegularRunResponse, len(r.Runs)), CreatedAt: r.CreatedAt,
	}
	res.Store.ID, res.Store.Name, res.Store.Slug = r.VendorID, r.Parties.VendorName, r.Parties.VendorSlug
	res.Address.ID, res.Address.Label, res.Address.Line1 = r.AddressID, r.Parties.AddressLabel, r.Parties.AddressLine1
	res.Address.Removed = r.Parties.AddressRemoved
	if r.NextOn != nil {
		next := r.NextOn.Format(dayLayout)
		res.NextOn = &next
	}
	for i, it := range r.Items {
		names := it.Fish.Names
		if len(it.NamesOverride) > 0 {
			names = it.NamesOverride
		}
		line := it.RegularOrderItem
		res.Items[i] = RegularItemResponse{
			VendorItemID: line.VendorItemID, Fish: catalog.NewFishResponse(it.Fish), Names: names,
			CutCode: line.CutCode, CutNames: it.CutNames, QuantityGrams: line.QuantityGrams,
		}
	}
	for i, run := range r.Runs {
		res.Runs[i] = RegularRunResponse{On: run.RunOn.Format(dayLayout), Outcome: run.Outcome, Reason: run.Reason, OrderNumber: run.OrderNumber}
		if run.OrderID.Valid {
			res.Runs[i].OrderID = &run.OrderID.UUID
		}
	}
	return res
}

// placeAtMinute reads a time of day written as "07:30" into minutes after
// midnight. Whether it is a time a regular order may have is the service's
// to say.
func placeAtMinute(text string) (int16, bool) {
	t, err := time.Parse("15:04", text)
	if err != nil {
		return 0, false
	}
	return int16(t.Hour()*60 + t.Minute()), true //nolint:gosec // at most 1439
}

// regularBody is a cart with the days and the time of day to order it on.
type regularBody struct {
	cartBody
	Weekdays      []int16 `json:"weekdays" validate:"required,min=1,max=7,dive,min=0,max=6"`
	PlaceAt       string  `json:"place_at" validate:"required,len=5"`
	MaxTotalPaise *int32  `json:"max_total_paise" validate:"omitempty,min=100,max=10000000"`
}

func (h *Handler) createRegular(w http.ResponseWriter, r *http.Request) {
	who, ok := customer(r)
	if !ok {
		httpx.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "missing bearer token")
		return
	}
	var body regularBody
	if !httpx.Bind(w, r, &body) {
		return
	}
	minute, ok := placeAtMinute(body.PlaceAt)
	if !ok {
		httpx.WriteInvalidField(w, r, "place_at", "must be a time of day such as 07:30")
		return
	}
	regular, err := h.svc.CreateRegular(r.Context(), who.UserID, NewRegular{
		Cart: body.cart(), Weekdays: body.Weekdays, PlaceAtMinute: minute, MaxTotalPaise: body.MaxTotalPaise,
	})
	if err != nil {
		h.failRegular(w, r, "set up a regular order", err)
		return
	}
	httpx.AddLogField(r.Context(), "regular_order_id", regular.ID.String())
	httpx.WriteJSON(w, http.StatusCreated, newRegularResponse(regular))
}

func (h *Handler) listRegular(w http.ResponseWriter, r *http.Request) {
	who, ok := customer(r)
	if !ok {
		httpx.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "missing bearer token")
		return
	}
	regulars, err := h.svc.ListRegular(r.Context(), who.UserID)
	if err != nil {
		httpx.WriteInternal(w, r, h.log, "list regular orders", err)
		return
	}
	// One customer has at most MaxRegularOrders, so this list is one page and
	// says so in the shape every list has.
	page := httpx.Page[RegularResponse]{Items: make([]RegularResponse, len(regulars))}
	for i, regular := range regulars {
		page.Items[i] = newRegularResponse(regular)
	}
	httpx.WriteJSON(w, http.StatusOK, page)
}

// regularID reads the customer and the id in the path. An id that is not one
// names nothing.
func (h *Handler) regularID(w http.ResponseWriter, r *http.Request) (Actor, uuid.UUID, bool) {
	who, ok := customer(r)
	if !ok {
		httpx.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "missing bearer token")
		return Actor{}, uuid.Nil, false
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, r, http.StatusNotFound, "not_found", "regular order not found")
		return Actor{}, uuid.Nil, false
	}
	return who, id, true
}

func (h *Handler) getRegular(w http.ResponseWriter, r *http.Request) {
	who, id, ok := h.regularID(w, r)
	if !ok {
		return
	}
	regular, err := h.svc.GetRegular(r.Context(), who.UserID, id)
	if err != nil {
		h.failRegular(w, r, "get a regular order", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, newRegularResponse(regular))
}

// regularChangeBody is what may be changed about a regular order. What is
// left out stays as it is. max_total_paise is read as raw JSON because null
// means something there: no limit.
type regularChangeBody struct {
	Weekdays      []int16         `json:"weekdays" validate:"omitempty,min=1,max=7,dive,min=0,max=6"`
	PlaceAt       *string         `json:"place_at" validate:"omitempty,len=5"`
	MaxTotalPaise json.RawMessage `json:"max_total_paise"`
	Status        *string         `json:"status" validate:"omitempty,oneof=active paused"`
}

func (h *Handler) changeRegular(w http.ResponseWriter, r *http.Request) {
	who, id, ok := h.regularID(w, r)
	if !ok {
		return
	}
	var body regularChangeBody
	if !httpx.Bind(w, r, &body) {
		return
	}
	change := RegularChange{Weekdays: body.Weekdays, Status: body.Status}
	if body.PlaceAt != nil {
		minute, ok := placeAtMinute(*body.PlaceAt)
		if !ok {
			httpx.WriteInvalidField(w, r, "place_at", "must be a time of day such as 07:30")
			return
		}
		change.PlaceAtMinute = &minute
	}
	if body.MaxTotalPaise != nil {
		change.SetMaxTotal = true
		if err := json.Unmarshal(body.MaxTotalPaise, &change.MaxTotalPaise); err != nil ||
			(change.MaxTotalPaise != nil && (*change.MaxTotalPaise < 100 || *change.MaxTotalPaise > 10_000_000)) {
			httpx.WriteInvalidField(w, r, "max_total_paise", "must be an amount from 100 to 10000000 paise, or null for no limit")
			return
		}
	}
	regular, err := h.svc.ChangeRegular(r.Context(), who.UserID, id, change)
	if err != nil {
		h.failRegular(w, r, "change a regular order", err)
		return
	}
	httpx.AddLogField(r.Context(), "regular_order_id", id.String())
	httpx.WriteJSON(w, http.StatusOK, newRegularResponse(regular))
}

func (h *Handler) endRegular(w http.ResponseWriter, r *http.Request) {
	who, id, ok := h.regularID(w, r)
	if !ok {
		return
	}
	if err := h.svc.EndRegular(r.Context(), who.UserID, id); err != nil {
		h.failRegular(w, r, "end a regular order", err)
		return
	}
	httpx.AddLogField(r.Context(), "regular_order_id", id.String())
	w.WriteHeader(http.StatusNoContent)
}

// failRegular writes the response for an error from the regular-order
// service. What it does not know, the cart's own errors among them, it hands
// to fail.
func (h *Handler) failRegular(w http.ResponseWriter, r *http.Request, op string, err error) {
	switch {
	case errors.Is(err, ErrRegularNotFound):
		httpx.WriteError(w, r, http.StatusNotFound, "not_found", "regular order not found")
	case errors.Is(err, ErrRegularEnded):
		httpx.WriteError(w, r, http.StatusConflict, "regular_order_ended", "this regular order has been ended")
	case errors.Is(err, ErrTooManyRegular):
		httpx.WriteError(w, r, http.StatusConflict, "too_many_regular_orders",
			fmt.Sprintf("you already have %d regular orders; end one to set up another", MaxRegularOrders))
	case errors.Is(err, ErrRegularSchedule):
		httpx.WriteInvalidField(w, r, "place_at",
			"must be on the half hour from 06:00 to 20:00, with each day of the week named at most once")
	default:
		h.fail(w, r, op, err)
	}
}
