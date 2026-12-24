package main

import (
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"maach/services/api/internal/orders"
)

func (a *app) boughtBefore(token string) []orders.BoughtBefore {
	a.t.Helper()
	res := a.call(http.MethodGet, "/v1/orders/bought-before", token, nil)
	if res.status != http.StatusOK {
		a.t.Fatalf("bought before: %d %s", res.status, res.raw)
	}
	var body struct {
		Items []orders.BoughtBefore `json:"items"`
	}
	res.into(a.t, &body)
	return body.Items
}

// "Buy again" is built from what a customer has had delivered: each fish
// once, as they last took it.
func TestWhatACustomerHasBoughtBefore(t *testing.T) {
	m := newMarket(t)
	a := m.a
	ilish := a.addItem(m.vendor, with(a.listing("ilish"), map[string]any{"price_per_kg_paise": 180000}))

	if got := a.boughtBefore(m.customer); got == nil || len(got) != 0 {
		t.Fatalf("a new customer has bought %+v", got)
	}

	deliver := func(lines ...map[string]any) orders.Response {
		t.Helper()
		o, res := a.order(m.customer, uuid.NewString(), m.cod(lines...))
		if res.status != http.StatusCreated {
			t.Fatalf("order: %d %s", res.status, res.raw)
		}
		a.now = a.now.Add(time.Minute)
		return m.walk(o, "delivered")
	}

	// Monday's order: rohu whole, and ilish as a Bengali cut.
	deliver(line(m.rohu, "whole", 1000), line(ilish, "bengali_cut", 750))
	// An order that is placed and never delivered is not something bought.
	if _, res := a.order(m.customer, uuid.NewString(), m.cod(line(m.rohu, "whole", 2500))); res.status != http.StatusCreated {
		t.Fatalf("open order: %d %s", res.status, res.raw)
	}
	a.now = a.now.Add(10 * time.Minute)
	// A later order of rohu, cut differently and more of it.
	second := deliver(line(m.rohu, "bengali_cut", 1500))

	got := a.boughtBefore(m.customer)
	if len(got) != 2 {
		t.Fatalf("bought before = %+v, want rohu and ilish once each", got)
	}
	rohu, hilsa := got[0], got[1]
	if rohu.FishID != m.rohu.Fish.ID || rohu.CutCode != "bengali_cut" || rohu.QuantityGrams != 1500 ||
		rohu.VendorItemID != m.rohu.ID || rohu.VendorID != m.store.ID || !rohu.DeliveredAt.Equal(*second.DeliveredAt) {
		t.Errorf("rohu, most recently bought, as it was last taken: %+v", rohu)
	}
	if hilsa.FishID != ilish.Fish.ID || hilsa.CutCode != "bengali_cut" || hilsa.QuantityGrams != 750 {
		t.Errorf("ilish: %+v", hilsa)
	}

	t.Run("a cancelled or declined order is not something bought", func(t *testing.T) {
		m.newcomer()
		o := m.placed()
		if _, res := a.postForOrder("/v1/orders/"+o.ID.String()+"/cancel", m.customer, nil); res.status != http.StatusOK {
			t.Fatalf("cancel: %d %s", res.status, res.raw)
		}
		if got := a.boughtBefore(m.customer); len(got) != 0 {
			t.Fatalf("after a cancelled order: %+v", got)
		}
	})

	t.Run("it is the caller's own, and needs a caller", func(t *testing.T) {
		if got := a.boughtBefore(a.customer()); len(got) != 0 {
			t.Fatalf("a stranger sees %+v", got)
		}
		// The store's owner is a person too, and has bought nothing.
		if got := a.boughtBefore(m.vendor); len(got) != 0 {
			t.Fatalf("the store's owner sees %+v", got)
		}
		if res := a.call(http.MethodGet, "/v1/orders/bought-before", "", nil); res.status != http.StatusUnauthorized {
			t.Fatalf("signed out: %d", res.status)
		}
	})
}

func TestAQuoteSaysWhatWouldSaveTheDeliveryFee(t *testing.T) {
	m := newMarket(t)
	a := m.a
	price := func() orders.QuoteResponse {
		t.Helper()
		res := a.call(http.MethodPost, "/v1/cart/price", m.customer, m.cart(line(m.rohu, "whole", 1000)))
		if res.status != http.StatusOK {
			t.Fatalf("price: %d %s", res.status, res.raw)
		}
		var q orders.QuoteResponse
		res.into(t, &q)
		return q
	}

	// The market's store delivers free: there is no fee to save.
	if q := price(); q.FreeDeliveryAbovePaise != nil || q.DeliveryFeePaise != 0 {
		t.Fatalf("a store that delivers free: %+v", q)
	}
	if _, res := a.patchProfile(m.vendor, map[string]any{"delivery_fee_paise": 3000, "free_delivery_above_paise": 50000}); res.status != http.StatusOK {
		t.Fatalf("set the fee: %d %s", res.status, res.raw)
	}
	// Rs 320 of rohu is under Rs 500: the fee is charged, and the line is told.
	if q := price(); q.FreeDeliveryAbovePaise == nil || *q.FreeDeliveryAbovePaise != 50000 || q.DeliveryFeePaise != 3000 {
		t.Fatalf("a fee, and a line above which there is none: %+v", q)
	}
	if _, res := a.patchProfile(m.vendor, map[string]any{"free_delivery_above_paise": nil}); res.status != http.StatusOK {
		t.Fatalf("clear the line: %d %s", res.status, res.raw)
	}
	if q := price(); q.FreeDeliveryAbovePaise != nil || q.DeliveryFeePaise != 3000 {
		t.Fatalf("a fee and no line: %+v", q)
	}
}
