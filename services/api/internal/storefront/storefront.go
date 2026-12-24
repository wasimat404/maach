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
	// TypicalDeliveryMinutes is how long the store's recent deliveries took,
	// and TypicalDeliveryAsOf when that was worked out. Whether it is still
	// worth showing depends on the moment it is shown at
	// (vendors.UsualDeliveryMinutes), so both are kept.
	TypicalDeliveryMinutes *int16     `json:"typical_delivery_minutes"`
	TypicalDeliveryAsOf    *time.Time `json:"typical_delivery_as_of"`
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
		TypicalDeliveryMinutes: v.TypicalDeliveryMinutes, TypicalDeliveryAsOf: v.TypicalDeliveryAsOf,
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
	// AfterCutPercent and PiecesPerKg are the store's own estimates of what
	// this cut leaves and makes; null where it has given none.
	AfterCutPercent *inventory.Span `json:"after_cut_percent"`
	PiecesPerKg     *inventory.Span `json:"pieces_per_kg"`
}

// NewFor is how long a listing counts as new after a store first lists it.
const NewFor = 7 * 24 * time.Hour

// Item is a listing as a customer sees it. It is both what is cached and what
// is sent, so it must only ever hold what the public may know: no SKU, no
// wholesale price.
//
// A cached Item holds what is true until the store changes it. Three things
// about a listing also depend on the time of day, and those are settled per
// request by At, on the way out: a deal runs until a time, and "fresh today"
// and "new" are both ages.
type Item struct {
	ID   uuid.UUID            `json:"id"`
	Fish catalog.FishResponse `json:"fish"`
	// Names is what the store calls the item: its own wording where it has
	// set one, otherwise the catalogue's.
	Names i18n.Names `json:"names"`
	// PricePerKgPaise is the store's usual price. While Deal is set, the
	// customer pays the deal's price instead; see PayPerKgPaise.
	PricePerKgPaise int32 `json:"price_per_kg_paise"`
	// Deal is a lower price the store is offering until a time. On an Item
	// that has been through At it is a deal that is running.
	Deal *inventory.Deal `json:"deal"`
	// StockedAt is when the store last added stock; null if that is not known.
	StockedAt *time.Time `json:"stocked_at"`
	// ListedAt is when the store first put this fish on its list.
	ListedAt time.Time `json:"listed_at"`
	// FreshToday says the store added stock today, by the clock in India, and
	// still has it. New says the listing is younger than NewFor. Both are
	// false in the cache and set by At.
	FreshToday bool `json:"fresh_today"`
	New        bool `json:"new"`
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
		StockedAt:       i.StockedAt,
		ListedAt:        i.CreatedAt,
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
	// The deal is cached with its end, whenever that is: an entry made a
	// moment before a deal ends is read for half a minute after.
	if i.DealPricePerKgPaise != nil && i.DealEndsAt != nil {
		item.Deal = &inventory.Deal{PricePerKgPaise: *i.DealPricePerKgPaise, EndsAt: *i.DealEndsAt}
	}
	return item
}

// At returns the item as it stands at now: without a deal that has ended, and
// saying whether it is fresh today and whether it is new. The receiver, which
// may be shared with other requests, is not changed.
func (i Item) At(now time.Time) Item {
	if i.Deal != nil && !now.Before(i.Deal.EndsAt) {
		i.Deal = nil
	}
	i.FreshToday = i.Available && i.StockedAt != nil && sameDayInIndia(*i.StockedAt, now)
	i.New = now.Sub(i.ListedAt) < NewFor
	return i
}

// PayPerKgPaise is what a kilogram costs the customer: the deal's price when
// there is a deal, the usual price otherwise. It is meant for an Item that
// has been through At.
func (i Item) PayPerKgPaise() int32 {
	if i.Deal != nil {
		return i.Deal.PricePerKgPaise
	}
	return i.PricePerKgPaise
}

// PercentOff is how far below the usual price a deal is, as a percentage; 0
// with no deal.
func (i Item) PercentOff() float64 {
	if i.Deal == nil {
		return 0
	}
	return 100 * float64(i.PricePerKgPaise-i.Deal.PricePerKgPaise) / float64(i.PricePerKgPaise)
}

// sameDayInIndia reports whether two moments fall on one calendar day where
// the stores are. A store that stocked at six this morning is fresh today
// until midnight in Kolkata, whatever the server's own time zone.
func sameDayInIndia(a, b time.Time) bool {
	ay, am, ad := a.In(vendors.IST).Date()
	by, bm, bd := b.In(vendors.IST).Date()
	return ay == by && am == bm && ad == bd
}
