package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"go.uber.org/zap"

	"maach/services/api/internal/addresses"
	"maach/services/api/internal/dbgen"
	"maach/services/api/internal/inventory"
	"maach/services/api/internal/orders"
	"maach/services/api/internal/platform/dbtest"
	"maach/services/api/internal/platform/httpx"
	"maach/services/api/internal/vendors"
)

// market is what most order tests start from: a store in Gariahat that is
// open, selling rohu, and a customer who lives round the corner.
type market struct {
	a        *app
	vendor   string // the store owner's token
	store    vendors.Response
	rohu     inventory.Response // Rs 320/kg, 12 kg, whole or Bengali cut (+Rs 20/kg)
	customer string
	home     addresses.Response
}

func newMarket(t *testing.T) *market {
	t.Helper()
	a := newApp(t)
	a.now = tuesdayMorning
	m := &market{a: a}
	m.vendor, m.store = a.openShop("Gariahat Fish Centre", gariahat, 5000)
	m.rohu = a.addItem(m.vendor, a.listing("rohu"))
	m.customer = a.customer()
	m.home = a.addAddress(m.customer, home())
	return m
}

// newcomer puts a different customer, living at the same address, in the
// market's customer's place. One person may have only so many unfinished
// orders, and only so many fall through in a day; a test that needs more
// orders than that, and does not care whose they are, takes them from
// several people as a real store would.
func (m *market) newcomer() {
	m.a.t.Helper()
	m.customer = m.a.customer()
	m.home = m.a.addAddress(m.customer, home())
}

func line(item inventory.Response, cut string, grams int) map[string]any {
	return map[string]any{"vendor_item_id": item.ID, "cut_code": cut, "quantity_grams": grams}
}

// cart is a request body for POST /v1/cart/price.
func (m *market) cart(lines ...map[string]any) map[string]any {
	return map[string]any{"vendor_id": m.store.ID, "address_id": m.home.ID, "items": lines}
}

// cod is a request body for POST /v1/orders, paying cash.
func (m *market) cod(lines ...map[string]any) map[string]any {
	return with(m.cart(lines...), map[string]any{"payment_method": "cod"})
}

// order sends POST /v1/orders under a key.
func (a *app) order(token, key string, body map[string]any) (orders.Response, result) {
	a.t.Helper()
	res := a.callWith(http.MethodPost, "/v1/orders", token, body, map[string]string{"Idempotency-Key": key})
	var o orders.Response
	if res.status == http.StatusCreated || res.status == http.StatusOK {
		res.into(a.t, &o)
	}
	return o, res
}

// placed places a cash order for a kilogram of rohu and fails the test if it
// does not go through.
func (m *market) placed() orders.Response {
	m.a.t.Helper()
	o, res := m.a.order(m.customer, uuid.NewString(), m.cod(line(m.rohu, "whole", 1000)))
	if res.status != http.StatusCreated {
		m.a.t.Fatalf("place order: %d %s", res.status, res.raw)
	}
	return o
}

func (a *app) getOrder(path, token string) (orders.Response, result) {
	a.t.Helper()
	res := a.call(http.MethodGet, path, token, nil)
	var o orders.Response
	if res.status == http.StatusOK {
		res.into(a.t, &o)
	}
	return o, res
}

// stock reads an item's stock and status straight from the table.
func (a *app) stock(id uuid.UUID) (grams int, status string) {
	a.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := a.pool.QueryRow(ctx, `SELECT stock_grams, status FROM vendor_items WHERE id = $1`, id).Scan(&grams, &status); err != nil {
		a.t.Fatal(err)
	}
	return grams, status
}

func (a *app) count(query string, args ...any) int {
	a.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var n int
	if err := a.pool.QueryRow(ctx, query, args...).Scan(&n); err != nil {
		a.t.Fatal(err)
	}
	return n
}

func wantCode(t *testing.T, res result, status int, code string) httpx.ErrorDetail {
	t.Helper()
	if res.status != status {
		t.Fatalf("status = %d, want %d (%s): %s", res.status, status, code, res.raw)
	}
	detail := res.errorBody(t)
	if detail.Code != code {
		t.Fatalf("error code = %q, want %q: %s", detail.Code, code, res.raw)
	}
	return detail
}

func TestCartIsPricedFromTheStoresListings(t *testing.T) {
	m := newMarket(t)
	a := m.a
	ilish := a.addItem(m.vendor, with(a.listing("ilish"), map[string]any{
		"price_per_kg_paise": 180000, "stock_grams": 4000,
		"cuts": []map[string]any{{"code": "bengali_cut", "surcharge_per_kg_paise": 5000}},
	}))

	price := func(body map[string]any) (orders.QuoteResponse, result) {
		t.Helper()
		res := a.call(http.MethodPost, "/v1/cart/price", m.customer, body)
		var q orders.QuoteResponse
		if res.status == http.StatusOK {
			res.into(t, &q)
		}
		return q, res
	}

	// 750 g of rohu, Bengali cut:   24000 fish + 1500 cutting
	// 1 kg of rohu, whole:          32000
	// 500 g of ilish, Bengali cut:  90000 fish + 2500 cutting
	basket := m.cart(line(m.rohu, "bengali_cut", 750), line(m.rohu, "whole", 1000), line(ilish, "bengali_cut", 500))
	q, res := price(basket)
	if res.status != http.StatusOK {
		t.Fatalf("price: %d %s", res.status, res.raw)
	}
	if q.SubtotalPaise != 146000 || q.CuttingPaise != 4000 || q.DeliveryFeePaise != 0 || q.TotalPaise != 150000 {
		t.Fatalf("totals = %d fish + %d cutting + %d delivery = %d, want 146000 + 4000 + 0 = 150000",
			q.SubtotalPaise, q.CuttingPaise, q.DeliveryFeePaise, q.TotalPaise)
	}
	if len(q.Items) != 3 || q.Items[0].LineTotalPaise != 25500 || q.Items[0].PricePerKgPaise != 32000 ||
		q.Items[0].CutSurchargePerKgPaise != 2000 || q.Items[0].Names["en"] != "Rohu" ||
		q.Items[0].CutNames["en"] != "Bengali cut" || q.Items[0].CutNames["bn"] == "" || q.Items[2].LineTotalPaise != 92500 {
		t.Fatalf("lines: %+v", q.Items)
	}
	if !q.StoreOpen || !q.MeetsMinimum || q.NextOpenAt != nil || len(q.PaymentMethods) != 1 || q.PaymentMethods[0] != "cod" {
		t.Fatalf("an open store that takes cash: %+v", q)
	}
	if q.Store.Slug != m.store.Slug {
		t.Errorf("store = %+v", q.Store)
	}
	if grams, _ := a.stock(m.rohu.ID); grams != 12000 {
		t.Errorf("pricing a cart took stock: %d g left of 12000", grams)
	}

	t.Run("a line is rounded to the nearest paisa", func(t *testing.T) {
		// 750 g at Rs 333.33/kg is 24999.75 paise, and cleaning it at
		// Rs 13.33/kg is 999.75; both round up.
		koi := a.addItem(m.vendor, with(a.listing("koi"), map[string]any{
			"price_per_kg_paise": 33333,
			"cuts":               []map[string]any{{"code": "cleaned", "surcharge_per_kg_paise": 1333}},
		}))
		q, res := price(m.cart(line(koi, "cleaned", 750)))
		if res.status != http.StatusOK || q.SubtotalPaise != 25000 || q.CuttingPaise != 1000 || q.TotalPaise != 26000 || q.Items[0].LineTotalPaise != 26000 {
			t.Errorf("750 g at 33333 + 1333 paise/kg: %d %+v, want 25000 + 1000", res.status, q)
		}
	})

	t.Run("a client cannot name its own price", func(t *testing.T) {
		tampered := m.cart(with(line(m.rohu, "whole", 1000), map[string]any{"price_per_kg_paise": 1}))
		wantCode(t, a.call(http.MethodPost, "/v1/cart/price", m.customer, tampered), http.StatusBadRequest, "invalid_json")
	})

	t.Run("the store's delivery fee and its free-delivery line", func(t *testing.T) {
		if _, res := a.patchProfile(m.vendor, map[string]any{"delivery_fee_paise": 3000, "free_delivery_above_paise": 150001}); res.status != http.StatusOK {
			t.Fatalf("set fee: %d %s", res.status, res.raw)
		}
		if q, _ := price(basket); q.DeliveryFeePaise != 3000 || q.TotalPaise != 153000 {
			t.Errorf("one paisa under the line: fee %d, total %d, want 3000 and 153000", q.DeliveryFeePaise, q.TotalPaise)
		}
		a.patchProfile(m.vendor, map[string]any{"free_delivery_above_paise": 150000})
		if q, _ := price(basket); q.DeliveryFeePaise != 0 || q.TotalPaise != 150000 {
			t.Errorf("on the line: fee %d, total %d, want 0 and 150000", q.DeliveryFeePaise, q.TotalPaise)
		}
	})

	t.Run("a minimum order is reported, not refused", func(t *testing.T) {
		a.patchProfile(m.vendor, map[string]any{"min_order_paise": 50000})
		q, res := price(m.cart(line(m.rohu, "whole", 1000)))
		if res.status != http.StatusOK || q.MeetsMinimum || q.MinOrderPaise != 50000 {
			t.Errorf("Rs 320 against a Rs 500 minimum: %d %+v", res.status, q)
		}
		a.patchProfile(m.vendor, map[string]any{"min_order_paise": 0})
	})

	t.Run("a closed store still prices, and says when it opens", func(t *testing.T) {
		a.now = time.Date(2026, time.December, 15, 22, 30, 0, 0, vendors.IST)
		defer func() { a.now = tuesdayMorning }()
		q, res := price(m.cart(line(m.rohu, "whole", 1000)))
		opens := time.Date(2026, time.December, 16, 6, 0, 0, 0, vendors.IST)
		if res.status != http.StatusOK || q.StoreOpen || q.NextOpenAt == nil || !q.NextOpenAt.Equal(opens) {
			t.Errorf("at 22:30: %d open=%v next=%v, want closed until %v", res.status, q.StoreOpen, q.NextOpenAt, opens)
		}
	})

	t.Run("a store that takes no cash offers no way to pay yet", func(t *testing.T) {
		a.patchProfile(m.vendor, map[string]any{"cod_enabled": false})
		if q, _ := price(m.cart(line(m.rohu, "whole", 1000))); len(q.PaymentMethods) != 0 {
			t.Errorf("payment methods = %v, want none", q.PaymentMethods)
		}
	})

	t.Run("signed out", func(t *testing.T) {
		wantCode(t, a.call(http.MethodPost, "/v1/cart/price", "", basket), http.StatusUnauthorized, "unauthorized")
	})
}

func TestCartProblemsAreReportedLineByLine(t *testing.T) {
	m := newMarket(t)
	a := m.a
	// A second store, to try buying its fish through the first.
	otherVendor, _ := a.openShop("Lake Market", north(800), 5000)
	theirs := a.addItem(otherVendor, a.listing("katla"))
	// Katla at this store has sold out; pabda is listed but switched off.
	katla := a.addItem(m.vendor, with(a.listing("katla"), map[string]any{"stock_grams": 0}))
	pabda := a.addItem(m.vendor, with(a.listing("pabda"), map[string]any{"status": "out_of_stock"}))

	res := a.call(http.MethodPost, "/v1/cart/price", m.customer, m.cart(
		line(m.rohu, "whole", 1000),      // 0: fine
		line(m.rohu, "fillet", 500),      // 1: the store does not fillet rohu
		line(m.rohu, "bengali_cut", 600), // 2: 600 g is not 500 plus steps of 250
		line(katla, "whole", 500),        // 3: sold out
		line(pabda, "whole", 500),        // 4: switched off
		line(theirs, "whole", 500),       // 5: another store's listing
		map[string]any{"vendor_item_id": uuid.New(), "cut_code": "whole", "quantity_grams": 500}, // 6: no such listing
		line(m.rohu, "whole", 500), // 7: rohu whole is already on line 0
	))
	detail := wantCode(t, res, http.StatusUnprocessableEntity, "cart_invalid")
	want := map[string]string{
		"items[1]": "is not offered in that cut",
		"items[2]": "is sold from 500 g in steps of 250 g",
		"items[3]": "is no longer on sale",
		"items[4]": "is no longer on sale",
		"items[5]": "is no longer on sale",
		"items[6]": "is no longer on sale",
		"items[7]": "is in the cart twice in the same cut",
	}
	if len(detail.Fields) != len(want) {
		t.Fatalf("fields = %v, want %v", detail.Fields, want)
	}
	for field, message := range want {
		if detail.Fields[field] != message {
			t.Errorf("%s = %q, want %q", field, detail.Fields[field], message)
		}
	}

	t.Run("two cuts of one fish share its stock", func(t *testing.T) {
		// 12 kg in stock: 7 kg whole and 5.5 kg cut is half a kilogram too much.
		res := a.call(http.MethodPost, "/v1/cart/price", m.customer, m.cart(line(m.rohu, "whole", 7000), line(m.rohu, "bengali_cut", 5500)))
		detail := wantCode(t, res, http.StatusUnprocessableEntity, "cart_invalid")
		if detail.Fields["items[0]"] != "has only 12 kg left" || detail.Fields["items[1]"] != "has only 12 kg left" {
			t.Errorf("fields = %v", detail.Fields)
		}
		if res := a.call(http.MethodPost, "/v1/cart/price", m.customer, m.cart(line(m.rohu, "whole", 7000), line(m.rohu, "bengali_cut", 5000))); res.status != http.StatusOK {
			t.Errorf("exactly the stock: %d %s", res.status, res.raw)
		}
	})

	t.Run("the address must be the customer's own", func(t *testing.T) {
		stranger := a.customer()
		theirHome := a.addAddress(stranger, home())
		body := with(m.cart(line(m.rohu, "whole", 1000)), map[string]any{"address_id": theirHome.ID})
		wantCode(t, a.call(http.MethodPost, "/v1/cart/price", m.customer, body), http.StatusUnprocessableEntity, "address_not_found")
	})

	t.Run("the store must deliver to the address", func(t *testing.T) {
		far := a.addAddress(m.customer, with(home(), map[string]any{"label": "Office", "lat": saltLake.Lat, "lng": saltLake.Lng}))
		body := with(m.cart(line(m.rohu, "whole", 1000)), map[string]any{"address_id": far.ID})
		wantCode(t, a.call(http.MethodPost, "/v1/cart/price", m.customer, body), http.StatusUnprocessableEntity, "outside_delivery_area")
	})

	t.Run("the store must be approved", func(t *testing.T) {
		vendorToken := a.signIn(dbtest.RandomPhone(t), "vendor")
		pending := a.registerStore(vendorToken, "Not Yet Open")
		body := with(m.cart(line(m.rohu, "whole", 1000)), map[string]any{"vendor_id": pending.ID})
		wantCode(t, a.call(http.MethodPost, "/v1/cart/price", m.customer, body), http.StatusNotFound, "store_not_found")
	})

	t.Run("the body is validated", func(t *testing.T) {
		for name, body := range map[string]map[string]any{
			"no items":       m.cart(),
			"zero grams":     m.cart(line(m.rohu, "whole", 0)),
			"negative grams": m.cart(line(m.rohu, "whole", -500)),
		} {
			if res := a.call(http.MethodPost, "/v1/cart/price", m.customer, body); res.status != http.StatusUnprocessableEntity || res.errorBody(t).Code != "validation_failed" {
				t.Errorf("%s: %d %s", name, res.status, res.raw)
			}
		}
	})
}

func TestPlacingACashOrder(t *testing.T) {
	m := newMarket(t)
	a := m.a
	body := with(m.cod(line(m.rohu, "bengali_cut", 750), line(m.rohu, "whole", 1000)), map[string]any{"customer_note": "Ring the bell twice"})

	o, res := a.order(m.customer, uuid.NewString(), body)
	if res.status != http.StatusCreated {
		t.Fatalf("place: %d %s", res.status, res.raw)
	}
	if !strings.HasPrefix(o.Number, "FC-2") || o.Status != "placed" || o.PaymentMethod != "cod" || o.PaymentStatus != "cod_due" {
		t.Fatalf("order = %s %s %s %s", o.Number, o.Status, o.PaymentMethod, o.PaymentStatus)
	}
	if o.SubtotalPaise != 56000 || o.CuttingPaise != 1500 || o.DeliveryFeePaise != 0 || o.DiscountPaise != 0 || o.TotalPaise != 57500 {
		t.Fatalf("totals: %+v", o)
	}
	if o.PlacedAt == nil || !o.PlacedAt.Equal(tuesdayMorning) || o.AcceptedAt != nil {
		t.Errorf("placed_at = %v, accepted_at = %v", o.PlacedAt, o.AcceptedAt)
	}
	if o.CustomerNote == nil || *o.CustomerNote != "Ring the bell twice" || o.Store.Name != "Gariahat Fish Centre" || o.CustomerPhone == nil {
		t.Errorf("note, store or phone missing: %+v", o)
	}
	if len(o.Items) != 2 || o.Items[0].Names["en"] != "Rohu" || o.Items[0].Names["bn"] == "" ||
		o.Items[0].CutNames["en"] != "Bengali cut" || o.Items[1].CutNames["en"] != "Whole" {
		t.Fatalf("items: %+v", o.Items)
	}
	if len(o.Events) != 1 || o.Events[0].FromStatus != nil || o.Events[0].ToStatus != "placed" || o.Events[0].ActorRole != "customer" {
		t.Fatalf("events: %+v", o.Events)
	}
	if grams, status := a.stock(m.rohu.ID); grams != 12000-1750 || status != "in_stock" {
		t.Errorf("stock = %d g %s, want 10250 g in_stock", grams, status)
	}

	t.Run("the lines stay in the order of the cart", func(t *testing.T) {
		katla := a.addItem(m.vendor, a.listing("katla"))
		ilish := a.addItem(m.vendor, a.listing("ilish"))
		carts := [][]map[string]any{
			{line(katla, "whole", 500), line(m.rohu, "whole", 500), line(ilish, "whole", 500), line(m.rohu, "bengali_cut", 500)},
			{line(m.rohu, "bengali_cut", 500), line(ilish, "whole", 500), line(m.rohu, "whole", 500), line(katla, "whole", 500)},
		}
		for _, lines := range carts {
			placed, res := a.order(m.customer, uuid.NewString(), m.cod(lines...))
			if res.status != http.StatusCreated {
				t.Fatalf("place: %d %s", res.status, res.raw)
			}
			read, _ := a.getOrder("/v1/orders/"+placed.ID.String(), m.customer)
			for _, got := range [][]orders.ItemResponse{placed.Items, read.Items} {
				if len(got) != len(lines) {
					t.Fatalf("%d lines, want %d", len(got), len(lines))
				}
				for i, want := range lines {
					if got[i].VendorItemID != want["vendor_item_id"] || got[i].CutCode != want["cut_code"] {
						t.Errorf("line %d is %s %s, want %v %v", i+1, got[i].VendorItemID, got[i].CutCode, want["vendor_item_id"], want["cut_code"])
					}
				}
			}
		}
	})

	t.Run("the order keeps the prices and the address of the moment", func(t *testing.T) {
		if _, res := a.patchItem(m.vendor, m.rohu.ID, map[string]any{"price_per_kg_paise": 99900}); res.status != http.StatusOK {
			t.Fatalf("reprice: %d %s", res.status, res.raw)
		}
		if res := a.call(http.MethodPatch, "/v1/me/addresses/"+m.home.ID.String(), m.customer, map[string]any{"line1": "Somewhere Else"}); res.status != http.StatusOK {
			t.Fatalf("edit address: %d %s", res.status, res.raw)
		}
		if res := a.call(http.MethodDelete, "/v1/me/addresses/"+m.home.ID.String(), m.customer, nil); res.status != http.StatusNoContent {
			t.Fatalf("remove address: %d %s", res.status, res.raw)
		}
		again, res := a.getOrder("/v1/orders/"+o.ID.String(), m.customer)
		if res.status != http.StatusOK || again.TotalPaise != 57500 || again.Items[1].PricePerKgPaise != 32000 {
			t.Errorf("after a price change: %d total %d", res.status, again.TotalPaise)
		}
		var address orders.AddressSnapshot
		if err := json.Unmarshal(again.Address, &address); err != nil || address.Line1 != "12 Hindustan Park" || address.Location != gariahat {
			t.Errorf("address snapshot = %s (%v)", again.Address, err)
		}
	})
}

func TestOrdersThatAreRefusedLeaveNothingBehind(t *testing.T) {
	m := newMarket(t)
	a := m.a
	kilo := line(m.rohu, "whole", 1000)

	refused := func(name string, status int, code string, send func() result) {
		t.Helper()
		t.Run(name, func(t *testing.T) {
			wantCode(t, send(), status, code)
			if n := a.count(`SELECT count(*) FROM orders`); n != 0 {
				t.Errorf("%d orders were written", n)
			}
			if grams, _ := a.stock(m.rohu.ID); grams != 12000 {
				t.Errorf("stock = %d g, want the full 12000", grams)
			}
		})
	}
	place := func(body map[string]any) func() result {
		return func() result { _, res := a.order(m.customer, uuid.NewString(), body); return res }
	}

	refused("without an idempotency key", http.StatusBadRequest, "idempotency_key_required", func() result {
		return a.call(http.MethodPost, "/v1/orders", m.customer, m.cod(kilo))
	})
	refused("with a key that is too short", http.StatusBadRequest, "idempotency_key_required", func() result {
		_, res := a.order(m.customer, "short", m.cod(kilo))
		return res
	})
	refused("online payment is not switched on", http.StatusUnprocessableEntity, "payment_method_unavailable",
		place(with(m.cart(kilo), map[string]any{"payment_method": "razorpay"})))
	refused("an unknown payment method", http.StatusUnprocessableEntity, "validation_failed",
		place(with(m.cart(kilo), map[string]any{"payment_method": "barter"})))
	refused("more than the store has", http.StatusUnprocessableEntity, "cart_invalid", place(m.cod(line(m.rohu, "whole", 12250))))
	refused("signed out", http.StatusUnauthorized, "unauthorized", func() result {
		_, res := a.order("", uuid.NewString(), m.cod(kilo))
		return res
	})

	a.patchProfile(m.vendor, map[string]any{"min_order_paise": 50000})
	refused("below the store's minimum", http.StatusUnprocessableEntity, "below_minimum_order", place(m.cod(kilo)))
	a.patchProfile(m.vendor, map[string]any{"min_order_paise": 0, "cod_enabled": false})
	refused("cash at a store that takes none", http.StatusUnprocessableEntity, "payment_method_unavailable", place(m.cod(kilo)))
	a.patchProfile(m.vendor, map[string]any{"cod_enabled": true, "vacation_mode": true})
	refused("the store is on holiday", http.StatusConflict, "store_closed", place(m.cod(kilo)))
	a.patchProfile(m.vendor, map[string]any{"vacation_mode": false, "accepting_orders": false})
	refused("the store has stopped taking orders", http.StatusConflict, "store_closed", place(m.cod(kilo)))
	a.patchProfile(m.vendor, map[string]any{"accepting_orders": true})

	a.now = time.Date(2026, time.December, 15, 21, 0, 0, 0, vendors.IST)
	refused("at closing time", http.StatusConflict, "store_closed", place(m.cod(kilo)))
	a.now = time.Date(2026, time.December, 15, 20, 59, 0, 0, vendors.IST)
	if _, res := a.order(m.customer, uuid.NewString(), m.cod(kilo)); res.status != http.StatusCreated {
		t.Fatalf("a minute before closing: %d %s", res.status, res.raw)
	}
}

func TestAnOrderIsCreatedOncePerKey(t *testing.T) {
	m := newMarket(t)
	a := m.a
	key := uuid.NewString()
	body := m.cod(line(m.rohu, "whole", 1000))

	first, res := a.order(m.customer, key, body)
	if res.status != http.StatusCreated {
		t.Fatalf("first: %d %s", res.status, res.raw)
	}
	again, res := a.order(m.customer, key, body)
	if res.status != http.StatusOK || again.ID != first.ID || again.Number != first.Number {
		t.Fatalf("retry: %d, order %s, want 200 and %s", res.status, again.Number, first.Number)
	}
	if grams, _ := a.stock(m.rohu.ID); grams != 11000 {
		t.Errorf("stock = %d g after one order sent twice, want 11000", grams)
	}

	t.Run("the retry is recognised whatever order its lines are in", func(t *testing.T) {
		key := uuid.NewString()
		one, res := a.order(m.customer, key, m.cod(line(m.rohu, "whole", 500), line(m.rohu, "bengali_cut", 750)))
		if res.status != http.StatusCreated {
			t.Fatalf("first: %d %s", res.status, res.raw)
		}
		two, res := a.order(m.customer, key, m.cod(line(m.rohu, "bengali_cut", 750), line(m.rohu, "whole", 500)))
		if res.status != http.StatusOK || two.ID != one.ID {
			t.Errorf("same cart, lines swapped: %d %s", res.status, res.raw)
		}
	})

	t.Run("a retry still answers after the store has closed", func(t *testing.T) {
		a.patchProfile(m.vendor, map[string]any{"accepting_orders": false})
		defer a.patchProfile(m.vendor, map[string]any{"accepting_orders": true})
		if again, res := a.order(m.customer, key, body); res.status != http.StatusOK || again.ID != first.ID {
			t.Errorf("retry at a closed store: %d %s", res.status, res.raw)
		}
	})

	t.Run("the same key with a different cart is refused", func(t *testing.T) {
		_, res := a.order(m.customer, key, m.cod(line(m.rohu, "whole", 2000)))
		wantCode(t, res, http.StatusUnprocessableEntity, "idempotency_key_reused")
	})

	t.Run("a key belongs to one customer", func(t *testing.T) {
		neighbour := a.customer()
		theirHome := a.addAddress(neighbour, home())
		theirs, res := a.order(neighbour, key, with(m.cod(line(m.rohu, "whole", 1000)), map[string]any{"address_id": theirHome.ID}))
		if res.status != http.StatusCreated || theirs.ID == first.ID {
			t.Errorf("another customer using the same key: %d, order %s", res.status, theirs.Number)
		}
	})

	t.Run("the same request sent many times at once", func(t *testing.T) {
		before, _ := a.stock(m.rohu.ID)
		key := uuid.NewString()
		const copies = 12
		ids := make([]uuid.UUID, copies)
		statuses := make([]int, copies)
		var wg sync.WaitGroup
		for i := range copies {
			wg.Add(1)
			go func() {
				defer wg.Done()
				o, res := a.order(m.customer, key, body)
				ids[i], statuses[i] = o.ID, res.status
			}()
		}
		wg.Wait()

		created := 0
		for i := range copies {
			if statuses[i] != http.StatusCreated && statuses[i] != http.StatusOK {
				t.Fatalf("copy %d: status %d", i, statuses[i])
			}
			if ids[i] != ids[0] {
				t.Fatalf("copy %d got order %s, copy 0 got %s", i, ids[i], ids[0])
			}
			if statuses[i] == http.StatusCreated {
				created++
			}
		}
		if created != 1 {
			t.Errorf("%d copies were told they created the order, want exactly 1", created)
		}
		if after, _ := a.stock(m.rohu.ID); before-after != 1000 {
			t.Errorf("stock fell by %d g for one order, want 1000", before-after)
		}
	})
}

// The promise that matters most: fish that is not there is never sold.
func TestTheLastFishIsSoldOnce(t *testing.T) {
	m := newMarket(t)
	a := m.a
	// 5 kg of ilish and thirty customers who each want a kilogram and a half.
	ilish := a.addItem(m.vendor, with(a.listing("ilish"), map[string]any{"stock_grams": 5000}))
	const buyers = 30
	tokens := make([]string, buyers)
	bodies := make([]map[string]any, buyers)
	for i := range buyers {
		tokens[i] = a.customer()
		address := a.addAddress(tokens[i], home())
		bodies[i] = with(m.cod(line(ilish, "whole", 1500)), map[string]any{"address_id": address.ID})
	}

	statuses := make([]int, buyers)
	var wg sync.WaitGroup
	for i := range buyers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, res := a.order(tokens[i], uuid.NewString(), bodies[i])
			statuses[i] = res.status
		}()
	}
	wg.Wait()

	sold := 0
	for i, status := range statuses {
		switch status {
		case http.StatusCreated:
			sold++
		case http.StatusUnprocessableEntity:
		default:
			t.Errorf("buyer %d: status %d, want 201 or 422", i, status)
		}
	}
	// Three orders of 1.5 kg fit in 5 kg; 500 g is left, which is the least
	// the item sells, so it stays on sale.
	if sold != 3 {
		t.Errorf("%d orders went through, want 3", sold)
	}
	if grams, status := a.stock(ilish.ID); grams != 500 || status != "in_stock" {
		t.Errorf("left = %d g %s, want 500 g in_stock", grams, status)
	}
	if grams := a.count(`SELECT coalesce(sum(quantity_grams), 0) FROM order_items WHERE vendor_item_id = $1`, ilish.ID); grams != 4500 {
		t.Errorf("orders hold %d g of ilish, want 4500", grams)
	}
}

func TestStockFollowsOrders(t *testing.T) {
	m := newMarket(t)
	a := m.a
	// 1.25 kg of pabda: one kilogram sold leaves less than the 500 g minimum.
	pabda := a.addItem(m.vendor, with(a.listing("pabda"), map[string]any{"stock_grams": 1250}))
	a.clearStorefrontCache()
	onSale := func() bool {
		t.Helper()
		page, res := a.shopPage(m.store.Slug, "")
		if res.status != http.StatusOK {
			t.Fatalf("shop page: %d", res.status)
		}
		for _, item := range page.Items {
			if item.ID == pabda.ID {
				return item.Available
			}
		}
		t.Fatal("pabda is not on the shop page")
		return false
	}
	if !onSale() {
		t.Fatal("pabda should start on sale")
	}

	o, res := a.order(m.customer, uuid.NewString(), m.cod(line(pabda, "whole", 1000)))
	if res.status != http.StatusCreated {
		t.Fatalf("place: %d %s", res.status, res.raw)
	}
	if grams, status := a.stock(pabda.ID); grams != 250 || status != "sold_out" {
		t.Fatalf("after the order: %d g %s, want 250 g sold_out", grams, status)
	}
	// The page was cached a moment ago; the order must not leave it saying
	// the fish can still be bought.
	if onSale() {
		t.Error("the shop page still offers pabda after it sold out")
	}

	t.Run("a cancelled order gives the fish back and puts it on sale again", func(t *testing.T) {
		cancelled, res := a.postForOrder("/v1/orders/"+o.ID.String()+"/cancel", m.customer, nil)
		if res.status != http.StatusOK || cancelled.Status != "cancelled" || cancelled.PaymentStatus != "void" || cancelled.CancelledAt == nil {
			t.Fatalf("cancel: %d %+v", res.status, cancelled)
		}
		if grams, status := a.stock(pabda.ID); grams != 1250 || status != "in_stock" {
			t.Errorf("after the cancel: %d g %s, want 1250 g in_stock", grams, status)
		}
		if !onSale() {
			t.Error("the shop page does not offer pabda again")
		}
	})

	t.Run("an item the vendor switched off stays off when stock comes back", func(t *testing.T) {
		o := m.placed()
		if _, res := a.patchItem(m.vendor, m.rohu.ID, map[string]any{"status": "out_of_stock"}); res.status != http.StatusOK {
			t.Fatalf("switch off: %d %s", res.status, res.raw)
		}
		if _, res := a.postForOrder("/v1/orders/"+o.ID.String()+"/cancel", m.customer, nil); res.status != http.StatusOK {
			t.Fatalf("cancel: %d %s", res.status, res.raw)
		}
		if grams, status := a.stock(m.rohu.ID); grams != 12000 || status != "out_of_stock" {
			t.Errorf("rohu = %d g %s, want 12000 g and still out_of_stock", grams, status)
		}
	})
}

// postForOrder sends an action that answers with the order as it now stands.
func (a *app) postForOrder(path, token string, body any) (orders.Response, result) {
	a.t.Helper()
	res := a.call(http.MethodPost, path, token, body)
	var o orders.Response
	if res.status == http.StatusOK {
		res.into(a.t, &o)
	}
	return o, res
}

// When a fish has run out, the customers still asking for it are told so at
// once. They do not queue behind whoever is at the listing at that moment:
// an order being placed, a shop changing its price.
func TestASoldOutCartIsRefusedWithoutWaitingItsTurn(t *testing.T) {
	m := newMarket(t)
	a := m.a
	// 1.25 kg of pabda: one kilogram sold leaves less than the 500 g minimum.
	pabda := a.addItem(m.vendor, with(a.listing("pabda"), map[string]any{"stock_grams": 1250}))
	if _, res := a.order(m.customer, uuid.NewString(), m.cod(line(pabda, "whole", 1000))); res.status != http.StatusCreated {
		t.Fatalf("place: %d %s", res.status, res.raw)
	}

	// Somebody holds the listing, as an order being placed does, for longer
	// than a database statement is allowed to wait.
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	held, err := a.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = held.Rollback(ctx) }()
	if _, err := held.Exec(ctx, `SELECT 1 FROM vendor_items WHERE id = $1 FOR UPDATE`, pabda.ID); err != nil {
		t.Fatal(err)
	}

	m.newcomer()
	began := time.Now()
	_, res := a.order(m.customer, uuid.NewString(), m.cod(line(pabda, "whole", 1000)))
	waited := time.Since(began)
	detail := wantCode(t, res, http.StatusUnprocessableEntity, "cart_invalid")
	if len(detail.Fields) != 1 {
		t.Fatalf("the refusal names %d lines, want the one: %s", len(detail.Fields), res.raw)
	}
	if waited > time.Second {
		t.Fatalf("told \"sold out\" after %s: the request waited for the listing instead of reading it", waited)
	}

	t.Run("and a cart that can be bought still waits, and is sold what is there", func(t *testing.T) {
		// Rohu has plenty. Its order has to wait for the lock on rohu, which
		// nobody holds, so it goes straight through while pabda stays held.
		if _, res := a.order(m.customer, uuid.NewString(), m.cod(line(m.rohu, "whole", 1000))); res.status != http.StatusCreated {
			t.Fatalf("an order for another fish: %d %s", res.status, res.raw)
		}
	})

	// The early answer is read at most a quarter of a second ago. Fish that
	// comes back is therefore on sale again within that long, not at once;
	// the test allows a second.
	t.Run("fish that comes back can be bought again within a moment", func(t *testing.T) {
		if err := held.Rollback(ctx); err != nil {
			t.Fatal(err)
		}
		if _, res := a.patchItem(m.vendor, pabda.ID, map[string]any{"stock_grams": 5000}); res.status != http.StatusOK {
			t.Fatalf("restock: %d %s", res.status, res.raw)
		}
		deadline := time.Now().Add(time.Second)
		for {
			_, res := a.order(m.customer, uuid.NewString(), m.cod(line(pabda, "whole", 1000)))
			if res.status == http.StatusCreated {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("still refused a second after the shop restocked: %d %s", res.status, res.raw)
			}
			time.Sleep(50 * time.Millisecond)
		}
	})

	t.Run("what the refusal is about is decided as it always was", func(t *testing.T) {
		// A cart for more than there is, at a store that does not exist: the
		// store comes first.
		body := m.cod(line(pabda, "whole", 500000))
		body["vendor_id"] = uuid.NewString()
		_, res := a.order(m.customer, uuid.NewString(), body)
		wantCode(t, res, http.StatusNotFound, "store_not_found")
	})
}

// Placing an order locks the customer's own row, so that their orders are
// counted one at a time. That lock must not stand in the way of anything that
// merely refers to the customer: while one of their orders waits for a fish,
// another of theirs being declined has to be able to write them a
// notification. When it could not, the two waited for each other until the
// database gave up on one.
func TestTheCustomersLockLetsReferencesToThemThrough(t *testing.T) {
	m := newMarket(t)
	a := m.a
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var customer uuid.UUID
	if err := a.pool.QueryRow(ctx, `SELECT user_id FROM addresses WHERE id = $1`, m.home.ID).Scan(&customer); err != nil {
		t.Fatal(err)
	}

	// An order of theirs is being placed: their row is locked.
	placing, err := a.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = placing.Rollback(ctx) }()
	if _, err := dbgen.New(placing).LockUser(ctx, customer); err != nil {
		t.Fatal(err)
	}

	t.Run("a notification for them can be written", func(t *testing.T) {
		declining, err := a.pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = declining.Rollback(ctx) }()
		// Half a second is far longer than an insert takes and far shorter
		// than the lock above is held for.
		if _, err := declining.Exec(ctx, `SET LOCAL lock_timeout = '500ms'`); err != nil {
			t.Fatal(err)
		}
		if _, err := declining.Exec(ctx, `INSERT INTO notifications (user_id, kind, title, body) VALUES ($1, 'order_declined', 'Declined', '')`, customer); err != nil {
			t.Fatalf("writing a notification for a customer whose order is being placed: %v", err)
		}
	})

	t.Run("but a second order of theirs waits", func(t *testing.T) {
		second, err := a.pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = second.Rollback(ctx) }()
		if _, err := second.Exec(ctx, `SET LOCAL lock_timeout = '300ms'`); err != nil {
			t.Fatal(err)
		}
		_, err = dbgen.New(second).LockUser(ctx, customer)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "55P03" {
			t.Fatalf("a second lock on the customer = %v, want it to wait (lock_not_available)", err)
		}
	})
}

// hangsUp is a feed whose listener is the customer: the moment the order is
// announced, the request that placed it is over.
type hangsUp struct{ hangUp context.CancelFunc }

func (h hangsUp) Announce(context.Context, uuid.UUID) { h.hangUp() }

// Once an order has committed it is placed, whatever becomes of the request.
// A customer whose connection drops in that instant, or whose request runs
// out of time, is still given the order, and is not told it failed.
func TestAnOrderThatCommittedIsAnsweredEvenIfTheRequestIsOver(t *testing.T) {
	m := newMarket(t)
	a := m.a
	base, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var customer uuid.UUID
	if err := a.pool.QueryRow(base, `SELECT user_id FROM addresses WHERE id = $1`, m.home.ID).Scan(&customer); err != nil {
		t.Fatal(err)
	}

	request, hangUp := context.WithCancel(base)
	defer hangUp()
	svc := orders.NewService(a.pool, hangsUp{hangUp}, func(context.Context, uuid.UUID) {}, func(context.Context, []uuid.UUID) {}, nil, zap.NewNop(), func() time.Time { return a.now })

	placed, created, err := svc.Place(request, customer, orders.NewOrder{
		Cart: orders.Cart{
			VendorID: m.store.ID, AddressID: m.home.ID,
			Lines: []orders.CartLine{{VendorItemID: m.rohu.ID, CutCode: "whole", QuantityGrams: 1000}},
		},
		PaymentMethod: "cod", IdempotencyKey: uuid.NewString(),
	})
	if request.Err() == nil {
		t.Fatal("the request was never ended: the test did not test anything")
	}
	if err != nil || !created || placed.Status != "placed" {
		t.Fatalf("placing = (%s, created %v, %v), want the placed order", placed.Status, created, err)
	}
	if n := a.count(`SELECT count(*) FROM orders WHERE customer_id = $1`, customer); n != 1 {
		t.Fatalf("%d orders in the database, want the one", n)
	}

	t.Run("and so is a step along the way", func(t *testing.T) {
		request, hangUp := context.WithCancel(base)
		defer hangUp()
		svc := orders.NewService(a.pool, hangsUp{hangUp}, func(context.Context, uuid.UUID) {}, func(context.Context, []uuid.UUID) {}, nil, zap.NewNop(), func() time.Time { return a.now })
		moved, err := svc.Transition(request, placed.ID, orders.StatusCancelled, orders.AsCustomer(customer), nil)
		if err != nil || moved.Status != "cancelled" {
			t.Fatalf("cancelling = (%s, %v), want the cancelled order", moved.Status, err)
		}
	})
}
