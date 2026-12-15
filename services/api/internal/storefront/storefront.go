// Package storefront is what a customer sees before they order: the stores
// that deliver to them, a store's page, and search across those stores.
//
// It is the read-heavy side of MAACH. Every request here is anonymous and
// most of them are identical to a request someone nearby made a moment ago,
// so everything is answered from Redis and only a cache miss reaches Postgres
// (on the browse pool, never the one orders use).
//
// What is cached never depends on who asks or when. A cached entry holds
// stores and items as they are; whether a store is open, how far it is and
// whether it delivers to the exact point are worked out per request, in Go.
// That is what lets one entry serve everybody in the same few streets.
package storefront

import (
	"time"

	"github.com/google/uuid"

	"maach/services/api/internal/catalog"
	"maach/services/api/internal/dbgen"
	"maach/services/api/internal/geo"
	"maach/services/api/internal/i18n"
	"maach/services/api/internal/inventory"
	"maach/services/api/internal/vendors"
)

// Shop is the public face of a store. It is built from a vendors row by
// copying over the fields a customer may see, so anything added to that table
// later (bank details, commission) stays private unless it is added here too.
type Shop struct {
	ID                     uuid.UUID `json:"id"`
	Slug                   string    `json:"slug"`
	Name                   string    `json:"name"`
	Description            *string   `json:"description"`
	Line1                  string    `json:"line1"`
	Line2                  *string   `json:"line2"`
	City                   string    `json:"city"`
	Pincode                string    `json:"pincode"`
	Location               geo.Point `json:"location"`
	DeliveryRadiusM        int32     `json:"delivery_radius_m"`
	CodEnabled             bool      `json:"cod_enabled"`
	MinOrderPaise          int32     `json:"min_order_paise"`
	DeliveryFeePaise       int32     `json:"delivery_fee_paise"`
	FreeDeliveryAbovePaise *int32    `json:"free_delivery_above_paise"`
	RatingAvg              *float64  `json:"rating_avg"`
	RatingCount            int32     `json:"rating_count"`
	// TakingOrders is the vendor's own switch: on, and not on holiday. Opening
	// hours are applied on top of it.
	TakingOrders bool         `json:"taking_orders"`
	Hours        vendors.Week `json:"hours"`
}

func newShop(v dbgen.Vendor, hours []dbgen.VendorHour) Shop {
	return Shop{
		ID: v.ID, Slug: v.Slug, Name: v.Name, Description: v.Description,
		Line1: v.Line1, Line2: v.Line2, City: v.City, Pincode: v.Pincode,
		Location: v.Location, DeliveryRadiusM: v.DeliveryRadiusM,
		CodEnabled: v.CodEnabled, MinOrderPaise: v.MinOrderPaise, DeliveryFeePaise: v.DeliveryFeePaise,
		FreeDeliveryAbovePaise: v.FreeDeliveryAbovePaise, RatingAvg: v.RatingAvg, RatingCount: v.RatingCount,
		TakingOrders: v.AcceptingOrders && !v.VacationMode,
		Hours:        vendors.WeekFrom(hours),
	}
}

// OpenAt reports whether the store would take an order at t.
func (s Shop) OpenAt(t time.Time) bool {
	return s.TakingOrders && s.Hours.OpenAt(t)
}

// NextOpening is when the store next opens after t, or nil if that cannot be
// said: it is switched off, on holiday, or has no open day.
func (s Shop) NextOpening(t time.Time) *time.Time {
	if !s.TakingOrders {
		return nil
	}
	next, ok := s.Hours.NextOpening(t)
	if !ok {
		return nil
	}
	return &next
}

// DistanceTo is how far the store is from p, in metres.
func (s Shop) DistanceTo(p geo.Point) float64 {
	return geo.DistanceMeters(s.Location, p)
}

// Covers reports whether p is inside the store's delivery circle. The
// boundary counts as inside, as it does for ST_DWithin.
func (s Shop) Covers(p geo.Point) bool {
	return s.DistanceTo(p) <= float64(s.DeliveryRadiusM)
}

// Cut is one way a store will prepare an item.
type Cut struct {
	Code                string     `json:"code"`
	Names               i18n.Names `json:"names"`
	SurchargePerKgPaise int32      `json:"surcharge_per_kg_paise"`
}

// Item is a listing as a customer sees it. It is both what is cached and what
// is sent, so it must only ever hold what the public may know: no SKU, no
// wholesale price.
type Item struct {
	ID   uuid.UUID            `json:"id"`
	Fish catalog.FishResponse `json:"fish"`
	// Names is what the store calls the item: its own wording where it has
	// set one, otherwise the catalogue's.
	Names           i18n.Names `json:"names"`
	PricePerKgPaise int32      `json:"price_per_kg_paise"`
	// Available is false for an item the store lists but cannot sell right now.
	Available bool `json:"available"`
	// AvailableGrams is the most that can be ordered; zero when not available.
	AvailableGrams int32    `json:"available_grams"`
	MinOrderGrams  int32    `json:"min_order_grams"`
	StepGrams      int32    `json:"step_grams"`
	Grade          *string  `json:"grade"`
	Tags           []string `json:"tags"`
	Cuts           []Cut    `json:"cuts"`
}

func newItem(i dbgen.VendorItem, f dbgen.Fish, cuts []Cut) Item {
	item := Item{
		ID:              i.ID,
		Fish:            catalog.NewFishResponse(f),
		Names:           f.Names,
		PricePerKgPaise: i.PricePerKgPaise,
		Available:       i.Status == inventory.StatusInStock,
		MinOrderGrams:   i.MinOrderGrams,
		StepGrams:       i.StepGrams,
		Grade:           i.Grade,
		Tags:            i.Tags,
		Cuts:            cuts,
	}
	if i.NamesOverride != nil {
		item.Names = i.NamesOverride
	}
	if item.Available {
		item.AvailableGrams = i.StockGrams
	}
	if item.Cuts == nil {
		item.Cuts = []Cut{}
	}
	return item
}
