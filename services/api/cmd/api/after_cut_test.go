package main

import (
	"net/http"
	"slices"
	"testing"

	"github.com/google/uuid"

	"maach/services/api/internal/inventory"
	"maach/services/api/internal/orders"
	"maach/services/api/internal/storefront"
)

// span is a range as a request body carries it.
func span(low, high int) map[string]any { return map[string]any{"min": low, "max": high} }

func sameSpan(got *inventory.Span, low, high int16) bool {
	return got != nil && got.Min == low && got.Max == high
}

// A store says what a cut leaves of the weight paid for and how many pieces
// it makes; the customer is told the same on the shop's page, in the cart and
// on the order, and the order goes on saying it.
func TestWhatACutLeavesAndMakes(t *testing.T) {
	m := newMarket(t)
	a := m.a
	katla := a.addItem(m.vendor, with(a.listing("katla"), map[string]any{
		"cuts": []map[string]any{
			{"code": "whole"},
			{"code": "bengali_cut", "surcharge_per_kg_paise": 2000, "after_cut_percent": span(75, 80), "pieces_per_kg": span(10, 12)},
			{"code": "curry_cut", "surcharge_per_kg_paise": 2000, "after_cut_percent": span(70, 70)},
		},
	}))
	cutOf := func(cuts []inventory.Cut, code string) inventory.Cut {
		t.Helper()
		i := slices.IndexFunc(cuts, func(c inventory.Cut) bool { return c.Code == code })
		if i < 0 {
			t.Fatalf("no %s among %+v", code, cuts)
		}
		return cuts[i]
	}

	t.Run("the store's own listing says it back", func(t *testing.T) {
		whole, bengali, curry := cutOf(katla.Cuts, "whole"), cutOf(katla.Cuts, "bengali_cut"), cutOf(katla.Cuts, "curry_cut")
		if whole.AfterCutPercent != nil || whole.PiecesPerKg != nil {
			t.Errorf("whole, with nothing said: %+v", whole)
		}
		if !sameSpan(bengali.AfterCutPercent, 75, 80) || !sameSpan(bengali.PiecesPerKg, 10, 12) {
			t.Errorf("bengali cut: %+v %+v", bengali.AfterCutPercent, bengali.PiecesPerKg)
		}
		// A range may be a single figure, and one of the two may be given alone.
		if !sameSpan(curry.AfterCutPercent, 70, 70) || curry.PiecesPerKg != nil {
			t.Errorf("curry cut: %+v %+v", curry.AfterCutPercent, curry.PiecesPerKg)
		}
	})

	t.Run("the shop's page tells the customer", func(t *testing.T) {
		page, res := a.shopPage(m.store.Slug, "")
		if res.status != http.StatusOK {
			t.Fatalf("shop page: %d %s", res.status, res.raw)
		}
		i := slices.IndexFunc(page.Items, func(it storefront.Item) bool { return it.ID == katla.ID })
		j := slices.IndexFunc(page.Items[i].Cuts, func(c storefront.Cut) bool { return c.Code == "bengali_cut" })
		if cut := page.Items[i].Cuts[j]; !sameSpan(cut.AfterCutPercent, 75, 80) || !sameSpan(cut.PiecesPerKg, 10, 12) {
			t.Fatalf("on the shop's page: %+v", cut)
		}
	})

	basket := m.cart(line(katla, "bengali_cut", 1500), line(katla, "whole", 500))
	t.Run("so does the cart, and the price is on the weight before cutting", func(t *testing.T) {
		res := a.call(http.MethodPost, "/v1/cart/price", m.customer, basket)
		var q orders.QuoteResponse
		res.into(t, &q)
		if res.status != http.StatusOK || !sameSpan(q.Items[0].AfterCutPercent, 75, 80) || !sameSpan(q.Items[0].PiecesPerKg, 10, 12) ||
			q.Items[1].AfterCutPercent != nil || q.Items[1].PiecesPerKg != nil {
			t.Fatalf("quote: %d %+v", res.status, q.Items)
		}
		// 1.5 kg at Rs 320 is 480, plus 30 for the cut: the full weight, not three quarters of it.
		if q.Items[0].LineTotalPaise != 51000 {
			t.Errorf("the cut line costs %d paise, want 51000", q.Items[0].LineTotalPaise)
		}
	})

	o, res := a.order(m.customer, uuid.NewString(), with(basket, map[string]any{"payment_method": "cod"}))
	if res.status != http.StatusCreated {
		t.Fatalf("order: %d %s", res.status, res.raw)
	}

	t.Run("and the order, which keeps saying it after the store changes its mind", func(t *testing.T) {
		if !sameSpan(o.Items[0].AfterCutPercent, 75, 80) || !sameSpan(o.Items[0].PiecesPerKg, 10, 12) || o.Items[1].AfterCutPercent != nil {
			t.Fatalf("the order as placed: %+v", o.Items)
		}
		_, res := a.patchItem(m.vendor, katla.ID, map[string]any{"cuts": []map[string]any{
			{"code": "whole"},
			{"code": "bengali_cut", "surcharge_per_kg_paise": 2000, "after_cut_percent": span(60, 65)},
		}})
		if res.status != http.StatusOK {
			t.Fatalf("change the cuts: %d %s", res.status, res.raw)
		}
		for who, path := range map[string]string{
			m.customer: "/v1/orders/" + o.ID.String(),
			m.vendor:   "/v1/vendor/orders/" + o.ID.String(),
			// The admin, who is asked to settle a complaint about weight.
			a.adminToken(): "/v1/admin/orders/" + o.ID.String(),
		} {
			got, res := a.getOrder(path, who)
			if res.status != http.StatusOK || !sameSpan(got.Items[0].AfterCutPercent, 75, 80) || !sameSpan(got.Items[0].PiecesPerKg, 10, 12) {
				t.Errorf("%s: %d %+v", path, res.status, got.Items[0])
			}
		}
	})

	t.Run("replacing a listing's cuts replaces what is said of them", func(t *testing.T) {
		got := a.items(m.vendor, "").Items
		i := slices.IndexFunc(got, func(it inventory.Response) bool { return it.ID == katla.ID })
		bengali := cutOf(got[i].Cuts, "bengali_cut")
		if len(got[i].Cuts) != 2 || !sameSpan(bengali.AfterCutPercent, 60, 65) || bengali.PiecesPerKg != nil {
			t.Fatalf("after the change: %+v", got[i].Cuts)
		}
	})

	t.Run("what is not a range is refused", func(t *testing.T) {
		for name, cut := range map[string]map[string]any{
			"a range that runs downwards": {"code": "whole", "after_cut_percent": span(80, 75)},
			"more than all of it":         {"code": "whole", "after_cut_percent": span(90, 101)},
			"none of it":                  {"code": "whole", "after_cut_percent": span(0, 50)},
			"a bound left out":            {"code": "whole", "after_cut_percent": map[string]any{"min": 80}},
			"no pieces":                   {"code": "whole", "pieces_per_kg": span(0, 0)},
			"pieces without number":       {"code": "whole", "pieces_per_kg": span(10, 501)},
			"pieces running downwards":    {"code": "whole", "pieces_per_kg": span(12, 10)},
		} {
			_, res := a.patchItem(m.vendor, katla.ID, map[string]any{"cuts": []map[string]any{cut}})
			if res.status != http.StatusUnprocessableEntity || res.errorBody(t).Fields["cuts"] == "" {
				t.Errorf("%s: %d %s, want 422 on cuts", name, res.status, res.raw)
			}
		}
		// And the listing is as it was.
		got := a.items(m.vendor, "").Items
		i := slices.IndexFunc(got, func(it inventory.Response) bool { return it.ID == katla.ID })
		if len(got[i].Cuts) != 2 {
			t.Fatalf("after refused changes: %+v", got[i].Cuts)
		}
	})
}
