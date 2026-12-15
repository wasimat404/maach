package vendors

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"maach/services/api/internal/dbgen"
	"maach/services/api/internal/platform/httpx"
)

var (
	// ErrNotApproved means the store is not approved, so its settings are frozen.
	ErrNotApproved = errors.New("vendors: store is not approved")
	// ErrNoOpenDay means the change would leave a store accepting orders with
	// no day of the week on which it is open.
	ErrNoOpenDay = errors.New("vendors: accepting orders needs at least one open day")
)

// Settings is a change to how a store operates. Nil fields are left as they are.
type Settings struct {
	DeliveryRadiusM  *int32
	AcceptingOrders  *bool
	VacationMode     *bool
	CodEnabled       *bool
	MinOrderPaise    *int32
	DeliveryFeePaise *int32
	// FreeDeliveryAbovePaise can be cleared (delivery is then never free), so it
	// needs to say "not sent" separately from "sent as null".
	FreeDeliveryAbovePaise httpx.Nullable[int32]
	// Hours replaces the given weekdays and leaves the others alone.
	Hours []Day
}

// UpdateSettings applies a settings change to an approved store and returns
// the store and its full week of hours as they now stand.
//
// The hours and the flags are written in one transaction, and the rule that a
// store taking orders must be open some day is checked on the result, so it
// holds whichever of the two the request changed.
func (s *Service) UpdateSettings(ctx context.Context, vendorID uuid.UUID, change Settings) (dbgen.Vendor, []dbgen.VendorHour, error) {
	for _, day := range change.Hours {
		if err := day.validate(); err != nil {
			return dbgen.Vendor{}, nil, err
		}
	}

	var (
		vendor dbgen.Vendor
		hours  []dbgen.VendorHour
	)
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)

		// The store row is updated first, even when only hours changed: it
		// confirms the store is approved and its row lock serialises two
		// settings requests for the same store.
		var err error
		vendor, err = q.UpdateVendorSettings(ctx, dbgen.UpdateVendorSettingsParams{
			ID:                     vendorID,
			DeliveryRadiusM:        change.DeliveryRadiusM,
			AcceptingOrders:        change.AcceptingOrders,
			VacationMode:           change.VacationMode,
			CodEnabled:             change.CodEnabled,
			MinOrderPaise:          change.MinOrderPaise,
			DeliveryFeePaise:       change.DeliveryFeePaise,
			SetFreeDeliveryAbove:   change.FreeDeliveryAbovePaise.Set,
			FreeDeliveryAbovePaise: change.FreeDeliveryAbovePaise.Value,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotApproved
		}
		if err != nil {
			return fmt.Errorf("update settings: %w", err)
		}

		for _, day := range change.Hours {
			params := dbgen.UpsertVendorHoursParams{
				VendorID: vendorID,
				Weekday:  int16(day.Weekday), //nolint:gosec // 0 to 6, checked by Day.validate
				Closed:   day.Closed,
			}
			if day.Opens != nil {
				params.Opens, params.Closes = day.Opens.pg(), day.Closes.pg()
			}
			if err := q.UpsertVendorHours(ctx, params); err != nil {
				return fmt.Errorf("save hours for weekday %d: %w", day.Weekday, err)
			}
		}

		if vendor.AcceptingOrders {
			open, err := q.VendorHasOpenDay(ctx, vendorID)
			if err != nil {
				return fmt.Errorf("check open days: %w", err)
			}
			if !open {
				return ErrNoOpenDay
			}
		}

		hours, err = q.ListVendorHours(ctx, vendorID)
		if err != nil {
			return fmt.Errorf("list hours: %w", err)
		}
		return nil
	})
	switch {
	case errors.Is(err, ErrNotApproved), errors.Is(err, ErrNoOpenDay):
		return dbgen.Vendor{}, nil, err
	case err != nil:
		return dbgen.Vendor{}, nil, fmt.Errorf("vendors: %w", err)
	}
	return vendor, hours, nil
}

// Hours returns the store's stored opening hours.
func (s *Service) Hours(ctx context.Context, vendorID uuid.UUID) ([]dbgen.VendorHour, error) {
	hours, err := s.queries.ListVendorHours(ctx, vendorID)
	if err != nil {
		return nil, fmt.Errorf("vendors: list hours: %w", err)
	}
	return hours, nil
}

// ProfileResponse is the vendor's own view of their store: the store itself,
// its week of opening hours, and whether a customer could order right now.
type ProfileResponse struct {
	Response
	Hours   []HoursResponse `json:"hours"`
	OpenNow bool            `json:"open_now"`
}

// NewProfileResponse builds the profile view as of the instant now.
func NewProfileResponse(v dbgen.Vendor, hours []dbgen.VendorHour, now time.Time) ProfileResponse {
	return ProfileResponse{
		Response: NewResponse(v),
		Hours:    NewWeekResponse(hours),
		OpenNow:  TakingOrders(v, hours, now),
	}
}

// TakingOrders reports whether the store would accept an order placed at t:
// approved, switched on, not on holiday, and inside today's hours.
func TakingOrders(v dbgen.Vendor, hours []dbgen.VendorHour, t time.Time) bool {
	return v.Status == StatusApproved && v.AcceptingOrders && !v.VacationMode && OpenAt(hours, t)
}

type hoursBody struct {
	Weekday *int    `json:"weekday" validate:"required,min=0,max=6"`
	Opens   *string `json:"opens"`
	Closes  *string `json:"closes"`
	Closed  bool    `json:"closed"`
}

type settingsBody struct {
	DeliveryRadiusM        *int32                `json:"delivery_radius_m" validate:"omitempty,min=500,max=15000"`
	AcceptingOrders        *bool                 `json:"accepting_orders"`
	VacationMode           *bool                 `json:"vacation_mode"`
	CodEnabled             *bool                 `json:"cod_enabled"`
	MinOrderPaise          *int32                `json:"min_order_paise" validate:"omitempty,min=0,max=1000000"`
	DeliveryFeePaise       *int32                `json:"delivery_fee_paise" validate:"omitempty,min=0,max=50000"`
	FreeDeliveryAbovePaise httpx.Nullable[int32] `json:"free_delivery_above_paise" validate:"omitempty,min=0,max=10000000"`
	Hours                  []hoursBody           `json:"hours" validate:"omitempty,max=7,dive"`
}

// days converts the request's hours, reporting the first problem as a field
// path and message.
func (b settingsBody) days() (days []Day, field, problem string) {
	seen := make(map[int]bool, len(b.Hours))
	for i, h := range b.Hours {
		at := fmt.Sprintf("hours[%d]", i)
		if seen[*h.Weekday] {
			return nil, at + ".weekday", "appears more than once"
		}
		seen[*h.Weekday] = true

		day := Day{Weekday: time.Weekday(*h.Weekday), Closed: h.Closed}
		for _, end := range []struct {
			name string
			text *string
			dst  **Clock
		}{{"opens", h.Opens, &day.Opens}, {"closes", h.Closes, &day.Closes}} {
			if end.text == nil {
				continue
			}
			clock, err := ParseClock(*end.text)
			if err != nil {
				return nil, at + "." + end.name, "must be a time written as HH:MM, from 00:00 to 23:59"
			}
			*end.dst = &clock
		}
		if day.validate() != nil {
			return nil, at, "needs opens earlier than closes, or closed set to true"
		}
		days = append(days, day)
	}
	return days, "", ""
}

// Profile handles GET /v1/vendor/profile. It runs behind RequireStore.
func (h *Handler) Profile(w http.ResponseWriter, r *http.Request) {
	vendor, _ := StoreFrom(r.Context())
	hours, err := h.svc.Hours(r.Context(), vendor.ID)
	if err != nil {
		httpx.WriteInternal(w, r, h.log, "load hours", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, NewProfileResponse(vendor, hours, time.Now()))
}

// UpdateProfile handles PATCH /v1/vendor/profile: opening hours, delivery
// radius, fees and the switches that decide whether the store takes orders.
// It runs behind RequireStore and RequireApproved.
func (h *Handler) UpdateProfile(w http.ResponseWriter, r *http.Request) {
	vendor, _ := StoreFrom(r.Context())

	var body settingsBody
	if !httpx.Bind(w, r, &body) {
		return
	}
	days, field, problem := body.days()
	if problem != "" {
		httpx.WriteInvalidField(w, r, field, problem)
		return
	}

	updated, hours, err := h.svc.UpdateSettings(r.Context(), vendor.ID, Settings{
		DeliveryRadiusM:        body.DeliveryRadiusM,
		AcceptingOrders:        body.AcceptingOrders,
		VacationMode:           body.VacationMode,
		CodEnabled:             body.CodEnabled,
		MinOrderPaise:          body.MinOrderPaise,
		DeliveryFeePaise:       body.DeliveryFeePaise,
		FreeDeliveryAbovePaise: body.FreeDeliveryAbovePaise,
		Hours:                  days,
	})
	switch {
	case errors.Is(err, ErrNoOpenDay):
		httpx.WriteError(w, r, http.StatusConflict, "no_open_day",
			"set opening hours for at least one day before accepting orders")
	case errors.Is(err, ErrNotApproved):
		// RequireApproved saw an approved store a moment ago; an admin has
		// suspended it since.
		writeNotApproved(w, r)
	case err != nil:
		httpx.WriteInternal(w, r, h.log, "update settings", err)
	default:
		httpx.WriteJSON(w, http.StatusOK, NewProfileResponse(updated, hours, time.Now()))
	}
}

// RequireApproved lets a request through only if the caller's store has been
// approved. It runs after RequireStore. Inventory and settings sit behind it:
// a store still under review, rejected or suspended has nothing on sale, so
// there is nothing for those endpoints to do.
func RequireApproved(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		vendor, ok := StoreFrom(r.Context())
		if !ok || vendor.Status != StatusApproved {
			writeNotApproved(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeNotApproved(w http.ResponseWriter, r *http.Request) {
	httpx.WriteError(w, r, http.StatusForbidden, "store_not_approved",
		"this is available once your store has been approved")
}
