package orders

import (
	"github.com/google/uuid"

	"maach/services/api/internal/catalog"
	"maach/services/api/internal/i18n"
	"maach/services/api/internal/inventory"
)

// Limits on a cart. They are generous for a household and tight enough that
// every sum below fits comfortably in the integer columns that store it.
const (
	MaxLines = 30
	// MaxTotalPaise is Rs 1,00,000. A bigger order than that is a wholesale
	// deal to be arranged with the store, not a cart.
	MaxTotalPaise = 1_00_00_000
)

// Line is one priced line of a cart or an order: a weight of one listing in
// one cut, at the prices the server read from the store's listing.
type Line struct {
	VendorItemID uuid.UUID
	// Fish is the catalogue's entry for what the listing is of. Names is what
	// the store calls it, which may differ.
	Fish                   catalog.FishResponse
	Names                  i18n.Names
	CutCode                string
	CutNames               i18n.Names
	QuantityGrams          int32
	PricePerKgPaise        int32
	CutSurchargePerKgPaise int32
	// AfterCutPercent and PiecesPerKg are what the store says the cut leaves
	// and makes. They change no price: the weight paid for is the weight
	// before cutting.
	AfterCutPercent, PiecesPerKg *inventory.Span
	// FishPaise and CuttingPaise are the two parts of LineTotalPaise.
	FishPaise      int64
	CuttingPaise   int64
	LineTotalPaise int64
}

// Totals is what an order costs. TotalPaise is always the sum of the parts.
type Totals struct {
	SubtotalPaise    int64
	CuttingPaise     int64
	DeliveryFeePaise int64
	TotalPaise       int64
}

// amount is what a weight costs at a price per kilogram, rounded to the
// nearest paisa (half a paisa rounds up). Integer arithmetic throughout: 750 g
// at Rs 333.33/kg is 24999.75 paise, charged as 25000.
func amount(grams, perKgPaise int32) int64 {
	return (int64(grams)*int64(perKgPaise) + 500) / 1000
}

// priceLine fills in what a line costs. Fish and cutting are rounded
// separately so that an order's subtotal and cutting charge are each the exact
// sum of what its lines show.
func priceLine(l Line) Line {
	l.FishPaise = amount(l.QuantityGrams, l.PricePerKgPaise)
	l.CuttingPaise = amount(l.QuantityGrams, l.CutSurchargePerKgPaise)
	l.LineTotalPaise = l.FishPaise + l.CuttingPaise
	return l
}

// DeliveryTerms are the parts of a store's settings that decide the fee.
type DeliveryTerms struct {
	FeePaise int32
	// FreeAbovePaise, when set, waives the fee for an order whose goods come
	// to at least this much.
	FreeAbovePaise *int32
}

// total adds up priced lines and applies the store's delivery fee. The fee is
// waived on the value of the goods (fish plus cutting), never on a figure that
// includes the fee itself.
func total(lines []Line, terms DeliveryTerms) Totals {
	var t Totals
	for _, l := range lines {
		t.SubtotalPaise += l.FishPaise
		t.CuttingPaise += l.CuttingPaise
	}
	goods := t.SubtotalPaise + t.CuttingPaise
	if terms.FreeAbovePaise == nil || goods < int64(*terms.FreeAbovePaise) {
		t.DeliveryFeePaise = int64(terms.FeePaise)
	}
	t.TotalPaise = goods + t.DeliveryFeePaise
	return t
}

// GoodsPaise is the value of the fish and its cutting, before delivery. A
// store's minimum order is measured against this.
func (t Totals) GoodsPaise() int64 { return t.SubtotalPaise + t.CuttingPaise }

// validQuantity reports whether a weight can be ordered of an item sold from
// minGrams upwards in steps of stepGrams: 500, 750, 1000, ... for 500 and 250.
func validQuantity(grams, minGrams, stepGrams int32) bool {
	return grams >= minGrams && (grams-minGrams)%stepGrams == 0
}
