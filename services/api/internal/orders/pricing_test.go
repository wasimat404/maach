package orders

import "testing"

func TestAmountRoundsToTheNearestPaisa(t *testing.T) {
	tests := []struct {
		grams, perKg int32
		want         int64
	}{
		{1000, 32000, 32000}, // a kilogram costs the price per kilogram
		{500, 32000, 16000},  // half of it, half
		{750, 33333, 25000},  // 24999.75 rounds up
		{250, 33333, 8333},   // 8333.25 rounds down
		{1, 500, 1},          // exactly half a paisa rounds up
		{1, 499, 0},          // just under half rounds down
		{0, 32000, 0},        // nothing costs nothing
		{750, 0, 0},          // a free cut adds nothing
		{2_000_000, 2_000_000_000, 4_000_000_000_000}, // far past int32, no overflow
	}
	for _, tt := range tests {
		if got := amount(tt.grams, tt.perKg); got != tt.want {
			t.Errorf("amount(%d g, %d paise/kg) = %d, want %d", tt.grams, tt.perKg, got, tt.want)
		}
	}
}

func TestLineIsTheSumOfFishAndCutting(t *testing.T) {
	// 750 g of rohu at Rs 320/kg, Bengali cut at Rs 20/kg.
	l := priceLine(Line{QuantityGrams: 750, PricePerKgPaise: 32000, CutSurchargePerKgPaise: 2000})
	if l.FishPaise != 24000 || l.CuttingPaise != 1500 || l.LineTotalPaise != 25500 {
		t.Fatalf("line = fish %d + cutting %d = %d, want 24000 + 1500 = 25500", l.FishPaise, l.CuttingPaise, l.LineTotalPaise)
	}
}

func TestTotalAppliesTheDeliveryFee(t *testing.T) {
	lines := []Line{
		priceLine(Line{QuantityGrams: 1000, PricePerKgPaise: 32000, CutSurchargePerKgPaise: 2000}), // 32000 + 2000
		priceLine(Line{QuantityGrams: 500, PricePerKgPaise: 180000}),                               // 90000
	}
	threshold := func(paise int32) *int32 { return &paise }

	tests := []struct {
		name    string
		terms   DeliveryTerms
		wantFee int64
	}{
		{"a flat fee", DeliveryTerms{FeePaise: 3000}, 3000},
		{"no fee at all", DeliveryTerms{}, 0},
		{"below the free-delivery line", DeliveryTerms{FeePaise: 3000, FreeAbovePaise: threshold(124001)}, 3000},
		{"exactly on the line is free", DeliveryTerms{FeePaise: 3000, FreeAbovePaise: threshold(124000)}, 0},
		{"above the line", DeliveryTerms{FeePaise: 3000, FreeAbovePaise: threshold(50000)}, 0},
		// The line is drawn on goods. If it were drawn on the total, an order
		// of 124000 with a 3000 fee would talk itself over a 126000 line.
		{"the fee does not count towards the line", DeliveryTerms{FeePaise: 3000, FreeAbovePaise: threshold(126000)}, 3000},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := total(lines, tt.terms)
			if got.SubtotalPaise != 122000 || got.CuttingPaise != 2000 || got.GoodsPaise() != 124000 {
				t.Fatalf("goods = %d fish + %d cutting, want 122000 + 2000", got.SubtotalPaise, got.CuttingPaise)
			}
			if got.DeliveryFeePaise != tt.wantFee {
				t.Errorf("delivery fee = %d, want %d", got.DeliveryFeePaise, tt.wantFee)
			}
			if got.TotalPaise != 124000+tt.wantFee {
				t.Errorf("total = %d, want %d", got.TotalPaise, 124000+tt.wantFee)
			}
		})
	}
}

func TestValidQuantity(t *testing.T) {
	tests := []struct {
		grams int32
		want  bool
	}{
		{500, true}, {750, true}, {1000, true}, {5250, true},
		{499, false}, {250, false}, {0, false}, {-500, false},
		{600, false}, {751, false},
	}
	for _, tt := range tests {
		if got := validQuantity(tt.grams, 500, 250); got != tt.want {
			t.Errorf("validQuantity(%d g, from 500 in steps of 250) = %v, want %v", tt.grams, got, tt.want)
		}
	}
	// A listing sold only by the kilogram.
	if !validQuantity(3000, 1000, 1000) || validQuantity(1500, 1000, 1000) {
		t.Error("from 1000 in steps of 1000: 3000 must be valid and 1500 must not")
	}
}
