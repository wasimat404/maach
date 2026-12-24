package main

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"maach/services/api/internal/inventory"
	"maach/services/api/internal/orders"
	"maach/services/api/internal/platform/httpx"
	"maach/services/api/internal/storefront"
	"maach/services/api/internal/vendors"
)

// deal is the "deal" member of a listing body: a price per kilogram until a time.
func deal(paise int, endsAt time.Time) map[string]any {
	return map[string]any{"deal": map[string]any{"price_per_kg_paise": paise, "ends_at": endsAt.Format(time.RFC3339)}}
}

func TestAStoreSetsADeal(t *testing.T) {
	a := newApp(t)
	a.now = tuesdayMorning
	token, _ := a.approvedStore("Deal Fish")
	item := a.addItem(token, a.listing("rohu")) // Rs 320/kg
	tonight := tuesdayMorning.Add(10 * time.Hour)

	if item.Deal != nil {
		t.Fatalf("a new listing has a deal: %+v", item.Deal)
	}

	refused := func(name string, body map[string]any) {
		t.Helper()
		_, res := a.patchItem(token, item.ID, body)
		if res.status != http.StatusUnprocessableEntity || res.errorBody(t).Fields["deal"] == "" {
			t.Fatalf("%s: %d %s, want 422 on deal", name, res.status, res.raw)
		}
	}
	on := func(name string, body map[string]any) inventory.Response {
		t.Helper()
		got, res := a.patchItem(token, item.ID, body)
		if res.status != http.StatusOK {
			t.Fatalf("%s: %d %s", name, res.status, res.raw)
		}
		return got
	}

	got := on("Rs 280 until tonight", deal(28000, tonight))
	if got.Deal == nil || got.Deal.PricePerKgPaise != 28000 || !got.Deal.EndsAt.Equal(tonight) || got.PricePerKgPaise != 32000 {
		t.Fatalf("after setting a deal: price %d deal %+v", got.PricePerKgPaise, got.Deal)
	}

	refused("a deal at the listing's own price", deal(32000, tonight))
	refused("a deal above it", deal(33000, tonight))
	refused("a deal that has already ended", deal(28000, tuesdayMorning.Add(-time.Minute)))
	refused("a deal ending this instant", deal(28000, tuesdayMorning))
	refused("a deal longer than a week", deal(28000, tuesdayMorning.Add(inventory.MaxDealLength+time.Minute)))
	on("a deal of exactly a week", deal(28000, tuesdayMorning.Add(inventory.MaxDealLength)))
	on("back to tonight", deal(28000, tonight))

	// The shapes a body can be wrong in are refused before any of that.
	for name, body := range map[string]map[string]any{
		"a price with no end":  {"deal": map[string]any{"price_per_kg_paise": 28000}},
		"an end with no price": {"deal": map[string]any{"ends_at": tonight.Format(time.RFC3339)}},
		"under one rupee":      deal(99, tonight),
	} {
		if _, res := a.patchItem(token, item.ID, body); res.status != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s, want 422", name, res.status, res.raw)
		}
	}
	if _, res := a.patchItem(token, item.ID, map[string]any{"deal": map[string]any{"price_per_kg_paise": 28000, "ends_at": "tonight"}}); res.status != http.StatusBadRequest {
		t.Errorf("an end that is not a time: %d %s, want 400", res.status, res.raw)
	}

	// The price cannot be walked down to the deal while the deal runs.
	refused("the price lowered to the deal", map[string]any{"price_per_kg_paise": 28000})
	refused("the price lowered below it", map[string]any{"price_per_kg_paise": 20000})
	if got := on("the price lowered, still above the deal", map[string]any{"price_per_kg_paise": 30000}); got.Deal == nil {
		t.Fatal("a price change above the deal ended it")
	}
	// Price and deal can move together in one request.
	if got := on("both at once", with(deal(20000, tonight), map[string]any{"price_per_kg_paise": 26000})); got.PricePerKgPaise != 26000 || got.Deal.PricePerKgPaise != 20000 {
		t.Fatalf("both at once: %+v", got)
	}
	// A refused change left the row as it was.
	if got := a.items(token, "").Items[0]; got.PricePerKgPaise != 26000 || got.Deal == nil || got.Deal.PricePerKgPaise != 20000 {
		t.Fatalf("after refused changes: price %d deal %+v", got.PricePerKgPaise, got.Deal)
	}

	t.Run("an edit that does not mention the deal leaves it", func(t *testing.T) {
		if got := on("stock", map[string]any{"stock_grams": 9000}); got.Deal == nil || got.Deal.PricePerKgPaise != 20000 {
			t.Fatalf("deal after a stock change: %+v", got.Deal)
		}
	})

	t.Run("null ends it", func(t *testing.T) {
		if got := on("deal: null", map[string]any{"deal": nil}); got.Deal != nil {
			t.Fatalf("deal after null: %+v", got.Deal)
		}
		on("and the price is free to move", map[string]any{"price_per_kg_paise": 15000})
	})

	t.Run("a deal whose time has passed is cleared by the next edit", func(t *testing.T) {
		on("price back up", map[string]any{"price_per_kg_paise": 32000})
		on("a deal for an hour", deal(28000, a.now.Add(time.Hour)))
		a.now = a.now.Add(2 * time.Hour)
		// It is still on the row, which is what the store's own list shows.
		if got := a.items(token, "").Items[0]; got.Deal == nil {
			t.Fatal("the ended deal vanished without an edit")
		}
		// Lowering the price below the old deal is not refused on its account.
		if got := on("the price below the ended deal", map[string]any{"price_per_kg_paise": 25000}); got.Deal != nil || got.PricePerKgPaise != 25000 {
			t.Fatalf("after the edit: price %d deal %+v", got.PricePerKgPaise, got.Deal)
		}
	})

	t.Run("a listing can start out on a deal", func(t *testing.T) {
		body := with(a.listing("katla"), deal(30000, a.now.Add(time.Hour)))
		if got := a.addItem(token, body); got.Deal == nil || got.Deal.PricePerKgPaise != 30000 {
			t.Fatalf("created with a deal: %+v", got.Deal)
		}
		res := a.call(http.MethodPost, "/v1/vendor/items", token, with(a.listing("koi"), deal(32000, a.now.Add(time.Hour))))
		if res.status != http.StatusUnprocessableEntity || res.errorBody(t).Fields["deal"] == "" {
			t.Fatalf("created with a deal at its own price: %d %s", res.status, res.raw)
		}
		res = a.call(http.MethodPost, "/v1/vendor/items", token, with(a.listing("koi"), deal(30000, a.now.Add(-time.Hour))))
		if res.status != http.StatusUnprocessableEntity || res.errorBody(t).Fields["deal"] == "" {
			t.Fatalf("created with a deal already over: %d %s", res.status, res.raw)
		}
	})

	t.Run("another store's listing cannot be put on a deal", func(t *testing.T) {
		other, _ := a.approvedStore("Other Fish")
		if _, res := a.patchItem(other, item.ID, deal(10000, a.now.Add(time.Hour))); res.status != http.StatusNotFound {
			t.Fatalf("a deal on someone else's listing: %d %s", res.status, res.raw)
		}
	})
}

// The price a customer is charged is the deal's while the deal runs and the
// listing's own from the moment it ends, whatever their screen still says.
func TestADealIsWhatTheCustomerPays(t *testing.T) {
	m := newMarket(t)
	a := m.a
	ends := a.now.Add(time.Hour)
	if _, res := a.patchItem(m.vendor, m.rohu.ID, deal(28000, ends)); res.status != http.StatusOK {
		t.Fatalf("set the deal: %d %s", res.status, res.raw)
	}
	basket := m.cart(line(m.rohu, "bengali_cut", 1500))
	price := func() orders.QuoteResponse {
		t.Helper()
		res := a.call(http.MethodPost, "/v1/cart/price", m.customer, basket)
		if res.status != http.StatusOK {
			t.Fatalf("price: %d %s", res.status, res.raw)
		}
		var q orders.QuoteResponse
		res.into(t, &q)
		return q
	}

	// 1.5 kg at Rs 280 is 42000; the cut's Rs 20/kg is charged in full: 3000.
	during := price()
	if during.Items[0].PricePerKgPaise != 28000 || during.SubtotalPaise != 42000 || during.CuttingPaise != 3000 || during.TotalPaise != 45000 {
		t.Fatalf("during the deal: %+v", during)
	}
	first, res := a.order(m.customer, uuid.NewString(), with(m.cod(line(m.rohu, "bengali_cut", 1500)), map[string]any{"expected_total_paise": during.TotalPaise}))
	if res.status != http.StatusCreated || first.TotalPaise != 45000 || first.Items[0].PricePerKgPaise != 28000 {
		t.Fatalf("ordered during the deal: %d %s", res.status, res.raw)
	}

	// The last instant of the deal is still the deal; its end is not.
	a.now = ends.Add(-time.Nanosecond)
	if q := price(); q.Items[0].PricePerKgPaise != 28000 {
		t.Fatalf("a nanosecond before the end: Rs %d/kg", q.Items[0].PricePerKgPaise/100)
	}
	a.now = ends
	after := price()
	if after.Items[0].PricePerKgPaise != 32000 || after.TotalPaise != 51000 {
		t.Fatalf("at the end: %+v", after)
	}

	// Someone whose cart was priced during the deal and who orders after it is
	// told, and not charged the higher price behind their back.
	_, res = a.order(m.customer, uuid.NewString(), with(m.cod(line(m.rohu, "bengali_cut", 1500)), map[string]any{"expected_total_paise": during.TotalPaise}))
	wantCode(t, res, http.StatusConflict, "price_changed")
	second, res := a.order(m.customer, uuid.NewString(), with(m.cod(line(m.rohu, "bengali_cut", 1500)), map[string]any{"expected_total_paise": after.TotalPaise}))
	if res.status != http.StatusCreated || second.TotalPaise != 51000 || second.Items[0].PricePerKgPaise != 32000 {
		t.Fatalf("ordered after the deal: %d %s", res.status, res.raw)
	}

	// The order placed during the deal keeps the price it was placed at.
	first, _ = a.getOrder("/v1/orders/"+first.ID.String(), m.customer)
	if first.TotalPaise != 45000 || first.Items[0].PricePerKgPaise != 28000 {
		t.Fatalf("the earlier order now reads %+v", first)
	}
}

func TestDealsFreshAndNewOnTheStorefront(t *testing.T) {
	a := newApp(t)
	a.now = tuesdayMorning
	here := at(gariahat)
	tonight := tuesdayMorning.Add(10 * time.Hour)

	priced := func(slug string, paise int) map[string]any {
		return with(a.listing(slug), map[string]any{"price_per_kg_paise": paise})
	}
	alpha, alphaStore := a.openShop("Alpha", gariahat, 3000)
	rohu := a.addItem(alpha, priced("rohu", 32000))
	ilish := a.addItem(alpha, with(priced("ilish", 180000), deal(150000, tonight))) // a sixth off
	koi := a.addItem(alpha, priced("koi", 55000))
	beta, _ := a.openShop("Beta", north(1000), 3000)
	a.addItem(beta, with(priced("ilish", 170000), deal(160000, tonight))) // about 6% off
	a.addItem(beta, with(priced("bhetki", 85000), deal(42500, tonight)))  // half price
	a.clearStorefrontCache()

	list := func(extra string) []storefront.OfferResponse {
		t.Helper()
		res := a.call(http.MethodGet, "/v1/search?"+here+extra, "", nil)
		if res.status != http.StatusOK {
			t.Fatalf("%q: %d %s", extra, res.status, res.raw)
		}
		var page httpx.Page[storefront.OfferResponse]
		res.into(t, &page)
		return page.Items
	}
	find := func(items []storefront.OfferResponse, slug, shop string) storefront.Item {
		t.Helper()
		i := slices.IndexFunc(items, func(o storefront.OfferResponse) bool { return o.Item.Fish.Slug == slug && o.Shop.Name == shop })
		if i < 0 {
			t.Fatalf("%s@%s is not in %s", slug, shop, offers(items))
		}
		return items[i].Item
	}

	t.Run("an item says its usual price and its deal", func(t *testing.T) {
		got := find(list(""), "ilish", "Alpha")
		if got.PricePerKgPaise != 180000 || got.Deal == nil || got.Deal.PricePerKgPaise != 150000 || !got.Deal.EndsAt.Equal(tonight) {
			t.Fatalf("ilish@Alpha: price %d deal %+v", got.PricePerKgPaise, got.Deal)
		}
		if got := find(list(""), "rohu", "Alpha"); got.Deal != nil {
			t.Fatalf("rohu@Alpha has a deal: %+v", got.Deal)
		}
		page, res := a.shopPage(alphaStore.Slug, "")
		if res.status != http.StatusOK {
			t.Fatalf("shop page: %d %s", res.status, res.raw)
		}
		i := slices.IndexFunc(page.Items, func(it storefront.Item) bool { return it.ID == ilish.ID })
		if i < 0 || page.Items[i].Deal == nil || page.Items[i].Deal.PricePerKgPaise != 150000 {
			t.Fatalf("the shop's own page: %+v", page.Items)
		}
	})

	t.Run("deals only, and deepest first", func(t *testing.T) {
		for extra, want := range map[string]string{
			"&on_deal=true":               "bhetki@Beta, ilish@Alpha, ilish@Beta",
			"&on_deal=true&sort=discount": "bhetki@Beta, ilish@Alpha, ilish@Beta",
			"&on_deal=false":              "bhetki@Beta, ilish@Alpha, ilish@Beta, koi@Alpha, rohu@Alpha",
			// What is on no deal follows, in the usual order.
			"&sort=discount":            "bhetki@Beta, ilish@Alpha, ilish@Beta, koi@Alpha, rohu@Alpha",
			"&on_deal=true&q=ilish":     "ilish@Alpha, ilish@Beta",
			"&on_deal=true&habitat=sea": "",
		} {
			if got := offers(list(extra)); got != want {
				t.Errorf("%s:\n   got %q\n  want %q", extra, got, want)
			}
		}
	})

	t.Run("price narrows and sorts on what is paid today", func(t *testing.T) {
		for extra, want := range map[string]string{
			// Bhetki is 425 today, not 850; Alpha's ilish 1500, under Beta's 1600.
			"&sort=price_asc":         "rohu@Alpha, bhetki@Beta, koi@Alpha, ilish@Alpha, ilish@Beta",
			"&sort=price_desc":        "ilish@Beta, ilish@Alpha, koi@Alpha, bhetki@Beta, rohu@Alpha",
			"&max_price_paise=50000":  "bhetki@Beta, rohu@Alpha",
			"&min_price_paise=150001": "ilish@Beta",
		} {
			if got := offers(list(extra)); got != want {
				t.Errorf("%s:\n   got %q\n  want %q", extra, got, want)
			}
		}
	})

	t.Run("a deal is gone the moment it ends, cache or no cache", func(t *testing.T) {
		list("") // the entry now holds the deals
		a.now = tonight
		defer func() { a.now = tuesdayMorning }()
		if got := offers(list("&on_deal=true")); got != "" {
			t.Fatalf("on deal at the end: %q", got)
		}
		if got := find(list(""), "ilish", "Alpha"); got.Deal != nil || got.PricePerKgPaise != 180000 {
			t.Fatalf("ilish@Alpha at the end: price %d deal %+v", got.PricePerKgPaise, got.Deal)
		}
		if got := offers(list("&sort=price_asc")); got != "rohu@Alpha, koi@Alpha, bhetki@Beta, ilish@Beta, ilish@Alpha" {
			t.Fatalf("by price at the end: %q", got)
		}
		page, _ := a.shopPage(alphaStore.Slug, "")
		if slices.ContainsFunc(page.Items, func(it storefront.Item) bool { return it.Deal != nil }) {
			t.Fatalf("the shop's page still shows a deal: %+v", page.Items)
		}
	})

	t.Run("fresh today is the store's stocking, by the day in India", func(t *testing.T) {
		// Everything was listed with stock this morning.
		if got := offers(list("&fresh_today=true")); got != "bhetki@Beta, ilish@Alpha, ilish@Beta, koi@Alpha, rohu@Alpha" {
			t.Fatalf("this morning: %q", got)
		}
		if got := find(list(""), "koi", "Alpha"); !got.FreshToday || got.StockedAt == nil || !got.StockedAt.Equal(tuesdayMorning) {
			t.Fatalf("koi@Alpha: fresh %v stocked %v", got.FreshToday, got.StockedAt)
		}
		defer func() { a.now = tuesdayMorning }()

		// Until midnight in Kolkata, which is 18:30 UTC.
		a.now = time.Date(2026, time.December, 15, 23, 59, 59, 0, vendors.IST)
		if got := len(list("&fresh_today=true")); got != 5 {
			t.Fatalf("a second before midnight: %d fresh", got)
		}
		a.now = time.Date(2026, time.December, 16, 0, 0, 0, 0, vendors.IST)
		if got := offers(list("&fresh_today=true")); got != "" {
			t.Fatalf("at midnight: %q", got)
		}

		// Wednesday, 07:00. Alpha brings in more rohu; it writes koi's stock
		// down and changes its price, neither of which is fish coming in.
		a.now = time.Date(2026, time.December, 16, 7, 0, 0, 0, vendors.IST)
		for id, change := range map[uuid.UUID]map[string]any{
			rohu.ID: {"stock_grams": 20000},
			koi.ID:  {"stock_grams": 5000, "price_per_kg_paise": 56000},
		} {
			if _, res := a.patchItem(alpha, id, change); res.status != http.StatusOK {
				t.Fatalf("change %v: %d %s", change, res.status, res.raw)
			}
		}
		a.clearStorefrontCache()
		if got := offers(list("&fresh_today=true")); got != "rohu@Alpha" {
			t.Fatalf("on Wednesday: %q, want only what was added to", got)
		}
	})

	t.Run("stock that comes back from a cancelled order is not fresh stock", func(t *testing.T) {
		defer func() { a.now = tuesdayMorning }()
		a.now = time.Date(2026, time.December, 17, 9, 0, 0, 0, vendors.IST)
		customer := a.customer()
		address := a.addAddress(customer, home())
		o, res := a.order(customer, uuid.NewString(), map[string]any{
			"vendor_id": alphaStore.ID, "address_id": address.ID, "payment_method": "cod",
			"items": []map[string]any{line(koi, "whole", 1000)},
		})
		if res.status != http.StatusCreated {
			t.Fatalf("order: %d %s", res.status, res.raw)
		}
		if _, res := a.postForOrder("/v1/orders/"+o.ID.String()+"/cancel", customer, nil); res.status != http.StatusOK {
			t.Fatalf("cancel: %d %s", res.status, res.raw)
		}
		a.clearStorefrontCache()
		if got := find(list(""), "koi", "Alpha"); got.FreshToday || got.AvailableGrams != 5000 {
			t.Fatalf("koi after the cancellation: fresh %v, %d g", got.FreshToday, got.AvailableGrams)
		}
	})

	t.Run("new is a listing's first week", func(t *testing.T) {
		// The rows were made by the database's clock; put them where this
		// test's clock says they belong.
		listed := func(id uuid.UUID, at time.Time) {
			t.Helper()
			if _, err := a.pool.Exec(context.Background(), `UPDATE vendor_items SET created_at = $2 WHERE id = $1`, id, at); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := a.pool.Exec(context.Background(), `UPDATE vendor_items SET created_at = $1`, tuesdayMorning.Add(-30*24*time.Hour)); err != nil {
			t.Fatal(err)
		}
		listed(koi.ID, tuesdayMorning.Add(-storefront.NewFor+time.Minute))
		listed(rohu.ID, tuesdayMorning.Add(-storefront.NewFor))
		listed(ilish.ID, tuesdayMorning.Add(-time.Hour))
		a.clearStorefrontCache()

		if got := offers(list("&new=true")); got != "ilish@Alpha, koi@Alpha" {
			t.Fatalf("new: %q", got)
		}
		if got := find(list(""), "rohu", "Alpha"); got.New {
			t.Fatal("a listing exactly a week old is still new")
		}
		if got := offers(list("&sort=newest")); !strings.HasPrefix(got, "ilish@Alpha, koi@Alpha, rohu@Alpha") {
			t.Fatalf("newest first: %q", got)
		}
	})

	t.Run("what is not a yes or a no is refused", func(t *testing.T) {
		for _, extra := range []string{"&on_deal=yes", "&fresh_today=1", "&new=TRUE"} {
			res := a.call(http.MethodGet, "/v1/search?"+here+extra, "", nil)
			if res.status != http.StatusBadRequest || res.errorBody(t).Code != "invalid_filter" {
				t.Errorf("%s: %d %s, want 400 invalid_filter", extra, res.status, res.raw)
			}
		}
	})

	t.Run("a cursor from one of the new orders pages it", func(t *testing.T) {
		var seen []string
		cursor := ""
		for range 5 {
			res := a.call(http.MethodGet, "/v1/search?"+here+"&sort=discount&limit=2"+cursor, "", nil)
			var page httpx.Page[storefront.OfferResponse]
			res.into(t, &page)
			seen = append(seen, offers(page.Items))
			if page.NextCursor == nil {
				break
			}
			cursor = "&cursor=" + *page.NextCursor
		}
		if got := strings.Join(seen, " | "); got != "bhetki@Beta, ilish@Alpha | ilish@Beta, koi@Alpha | rohu@Alpha" {
			t.Fatalf("pages = %q", got)
		}
	})
}
