package inventory

import (
	"time"

	"maach/services/api/internal/dbgen"
)

// MaxDealLength is the longest a deal may run from the moment it is set. A
// deal is for today's catch or this week's glut; a price that is lower for a
// month is the price, and should be entered as one.
const MaxDealLength = 7 * 24 * time.Hour

// Deal is a lower price per kilogram that a store offers on a listing until a
// time it names.
type Deal struct {
	PricePerKgPaise int32     `json:"price_per_kg_paise"`
	EndsAt          time.Time `json:"ends_at"`
}

// DealAt returns the deal that is running on a listing at now. A deal whose
// time has passed stays on the row until the listing is next edited, so every
// reader of a price has to ask through here, or through PayPerKgPaise.
func DealAt(item dbgen.VendorItem, now time.Time) (Deal, bool) {
	if item.DealPricePerKgPaise == nil || item.DealEndsAt == nil || !now.Before(*item.DealEndsAt) {
		return Deal{}, false
	}
	return Deal{PricePerKgPaise: *item.DealPricePerKgPaise, EndsAt: *item.DealEndsAt}, true
}

// PayPerKgPaise is what a kilogram of a listing costs a customer at now: the
// deal's price while a deal is running, the listing's own otherwise.
func PayPerKgPaise(item dbgen.VendorItem, now time.Time) int32 {
	if deal, on := DealAt(item, now); on {
		return deal.PricePerKgPaise
	}
	return item.PricePerKgPaise
}
