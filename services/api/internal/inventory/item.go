// Package inventory is a store's catch: which catalogue fish it sells, at what
// price per kilogram, how many grams are left, and which cuts it offers.
package inventory

import (
	"time"

	"github.com/google/uuid"

	"maach/services/api/internal/catalog"
	"maach/services/api/internal/dbgen"
	"maach/services/api/internal/i18n"
)

// Item statuses (vendor_items.status). See the column comment in migration
// 00009 for what each means; the short version is that in_stock is the only
// one a customer can buy from, and the database guarantees an in_stock item
// holds at least one minimum order.
const (
	StatusInStock    = "in_stock"
	StatusOutOfStock = "out_of_stock"
	StatusSoldOut    = "sold_out"
	StatusHidden     = "hidden"
)

// Cut is one way a store will prepare an item, with its charge per kilogram
// on top of the item's price.
type Cut struct {
	Code                string `json:"code"`
	SurchargePerKgPaise int32  `json:"surcharge_per_kg_paise"`
	// AfterCutPercent is roughly how much of the weight paid for is left once
	// the fish has been prepared this way; PiecesPerKg roughly how many pieces
	// a kilogram makes. Each is the store's own estimate, and null when the
	// store has not given one.
	AfterCutPercent *Span `json:"after_cut_percent"`
	PiecesPerKg     *Span `json:"pieces_per_kg"`
}

// Item is a listing together with the catalogue fish it is for and its cuts.
type Item struct {
	dbgen.VendorItem
	Fish dbgen.Fish
	Cuts []Cut
}

// Response is the vendor's JSON view of a listing.
type Response struct {
	ID              uuid.UUID            `json:"id"`
	Fish            catalog.FishResponse `json:"fish"`
	Sku             *string              `json:"sku"`
	NamesOverride   i18n.Names           `json:"names_override"`
	PricePerKgPaise int32                `json:"price_per_kg_paise"`
	// Deal is the deal as the store set it. One whose ends_at has passed is
	// no longer applied, and is cleared the next time the listing is edited.
	Deal       *Deal `json:"deal"`
	StockGrams int32 `json:"stock_grams"`
	// StockedAt is when the store last added stock; null if it never has
	// since this was recorded.
	StockedAt     *time.Time `json:"stocked_at"`
	Status        string     `json:"status"`
	MinOrderGrams int32      `json:"min_order_grams"`
	StepGrams     int32      `json:"step_grams"`
	Grade         *string    `json:"grade"`
	Tags          []string   `json:"tags"`
	Cuts          []Cut      `json:"cuts"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

// NewResponse converts an item to its JSON view.
func NewResponse(it Item) Response {
	var deal *Deal
	if it.DealPricePerKgPaise != nil && it.DealEndsAt != nil {
		deal = &Deal{PricePerKgPaise: *it.DealPricePerKgPaise, EndsAt: *it.DealEndsAt}
	}
	return Response{
		ID:              it.ID,
		Fish:            catalog.NewFishResponse(it.Fish),
		Sku:             it.Sku,
		NamesOverride:   it.NamesOverride,
		PricePerKgPaise: it.PricePerKgPaise,
		Deal:            deal,
		StockGrams:      it.StockGrams,
		StockedAt:       it.StockedAt,
		Status:          it.Status,
		MinOrderGrams:   it.MinOrderGrams,
		StepGrams:       it.StepGrams,
		Grade:           it.Grade,
		Tags:            it.Tags,
		Cuts:            it.Cuts,
		CreatedAt:       it.CreatedAt,
		UpdatedAt:       it.UpdatedAt,
	}
}
