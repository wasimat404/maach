package main

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"maach/services/api/internal/catalog"
	"maach/services/api/internal/inventory"
	"maach/services/api/internal/platform/dbtest"
	"maach/services/api/internal/platform/httpx"
	"maach/services/api/internal/vendors"
)

// approvedStore signs a new vendor in, registers a store and has an admin
// approve it. It returns the vendor's token and the store.
func (a *app) approvedStore(name string) (string, vendors.Response) {
	a.t.Helper()
	token := a.signIn(dbtest.RandomPhone(a.t), "vendor")
	store := a.registerStore(token, name)
	res := a.call(http.MethodPost, fmt.Sprintf("/v1/admin/vendors/%s/approve", store.ID), a.adminToken(), nil)
	if res.status != http.StatusOK {
		a.t.Fatalf("approve %q: %d %s", name, res.status, res.raw)
	}
	res.into(a.t, &store)
	return token, store
}

// fishID looks a seeded fish up by slug.
func (a *app) fishID(slug string) uuid.UUID {
	a.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var id uuid.UUID
	if err := a.pool.QueryRow(ctx, `SELECT id FROM fish WHERE slug = $1`, slug).Scan(&id); err != nil {
		a.t.Fatalf("fish %q: %v", slug, err)
	}
	return id
}

// listing is a valid POST /v1/vendor/items body: rohu at Rs 320/kg, 12 kg in
// stock, sold whole or as a Bengali cut for Rs 20/kg extra.
func (a *app) listing(slug string) map[string]any {
	return map[string]any{
		"fish_id":            a.fishID(slug),
		"price_per_kg_paise": 32000,
		"stock_grams":        12000,
		"cuts": []map[string]any{
			{"code": "bengali_cut", "surcharge_per_kg_paise": 2000},
			{"code": "whole"},
		},
	}
}

func (a *app) addItem(token string, body map[string]any) inventory.Response {
	a.t.Helper()
	res := a.call(http.MethodPost, "/v1/vendor/items", token, body)
	if res.status != http.StatusCreated {
		a.t.Fatalf("add item: %d %s", res.status, res.raw)
	}
	var item inventory.Response
	res.into(a.t, &item)
	return item
}

func (a *app) patchItem(token string, id uuid.UUID, body any) (inventory.Response, result) {
	a.t.Helper()
	res := a.call(http.MethodPatch, fmt.Sprintf("/v1/vendor/items/%s", id), token, body)
	var item inventory.Response
	if res.status == http.StatusOK {
		res.into(a.t, &item)
	}
	return item, res
}

func (a *app) items(token, query string) httpx.Page[inventory.Response] {
	a.t.Helper()
	res := a.call(http.MethodGet, "/v1/vendor/items?"+query, token, nil)
	if res.status != http.StatusOK {
		a.t.Fatalf("list items ?%s: %d %s", query, res.status, res.raw)
	}
	var page httpx.Page[inventory.Response]
	res.into(a.t, &page)
	return page
}

func TestVendorListsAFish(t *testing.T) {
	a := newApp(t)
	token, _ := a.approvedStore("Gariahat Fish Stall")

	body := a.listing("rohu")
	body["sku"] = " RH-01 "
	body["grade"] = "  Large, 2 kg+ "
	body["tags"] = []string{"Fresh", "fresh", " Morning Catch "}
	body["names_override"] = map[string]string{"en": "Gariahat Rohu"}
	item := a.addItem(token, body)

	if item.Fish.Slug != "rohu" || item.Fish.Names["bn"] != "রুই" || item.Fish.Category != catalog.CategoryFreshwater {
		t.Errorf("fish = %+v", item.Fish)
	}
	if item.PricePerKgPaise != 32000 || item.StockGrams != 12000 {
		t.Errorf("price/stock = %d/%d", item.PricePerKgPaise, item.StockGrams)
	}
	if item.Status != inventory.StatusInStock {
		t.Errorf("status = %s, want a stocked listing to go on sale", item.Status)
	}
	if item.MinOrderGrams != 500 || item.StepGrams != 250 {
		t.Errorf("min/step = %d/%d, want the defaults 500/250", item.MinOrderGrams, item.StepGrams)
	}
	if item.Sku == nil || *item.Sku != "RH-01" || item.Grade == nil || *item.Grade != "Large, 2 kg+" {
		t.Errorf("sku/grade = %v/%v, want them trimmed", item.Sku, item.Grade)
	}
	if !slices.Equal(item.Tags, []string{"fresh", "morning catch"}) {
		t.Errorf("tags = %v", item.Tags)
	}
	if item.NamesOverride["en"] != "Gariahat Rohu" {
		t.Errorf("names_override = %v", item.NamesOverride)
	}
	// Cuts come back in the catalogue's display order, not the order sent.
	want := []inventory.Cut{{Code: "whole"}, {Code: "bengali_cut", SurchargePerKgPaise: 2000}}
	if !slices.Equal(item.Cuts, want) {
		t.Errorf("cuts = %+v, want %+v", item.Cuts, want)
	}

	res := a.call(http.MethodGet, fmt.Sprintf("/v1/vendor/items/%s", item.ID), token, nil)
	var fetched inventory.Response
	res.into(t, &fetched)
	if res.status != http.StatusOK || fetched.ID != item.ID || len(fetched.Cuts) != 2 {
		t.Fatalf("get: %d %+v", res.status, fetched)
	}

	t.Run("a listing without the optional fields stores them as absent", func(t *testing.T) {
		plain := a.addItem(token, a.listing("katla"))
		if plain.Sku != nil || plain.Grade != nil || plain.NamesOverride != nil || len(plain.Tags) != 0 {
			t.Errorf("plain listing = %+v", plain)
		}
		var overrideIsNull, tagsIsEmptyArray bool
		if err := a.pool.QueryRow(context.Background(),
			`SELECT names_override IS NULL, tags = '{}' FROM vendor_items WHERE id = $1`, plain.ID).
			Scan(&overrideIsNull, &tagsIsEmptyArray); err != nil {
			t.Fatal(err)
		}
		if !overrideIsNull || !tagsIsEmptyArray {
			t.Errorf("stored names_override NULL = %v, tags empty = %v", overrideIsNull, tagsIsEmptyArray)
		}
	})

	t.Run("a listing with no stock starts sold out", func(t *testing.T) {
		body := a.listing("pabda")
		body["stock_grams"] = 0
		if item := a.addItem(token, body); item.Status != inventory.StatusSoldOut {
			t.Errorf("status = %s", item.Status)
		}
	})

	t.Run("the same fish cannot be listed twice", func(t *testing.T) {
		res := a.call(http.MethodPost, "/v1/vendor/items", token, a.listing("rohu"))
		if res.status != http.StatusConflict || res.errorBody(t).Code != "already_listed" {
			t.Fatalf("second rohu: %d %s", res.status, res.raw)
		}
	})

	t.Run("a SKU is unique within the store", func(t *testing.T) {
		body := a.listing("tangra")
		body["sku"] = "RH-01"
		res := a.call(http.MethodPost, "/v1/vendor/items", token, body)
		if res.status != http.StatusConflict || res.errorBody(t).Code != "sku_taken" {
			t.Fatalf("duplicate sku: %d %s", res.status, res.raw)
		}
		// Another store is free to use it.
		other, _ := a.approvedStore("Lake Market Fish")
		if item := a.addItem(other, body); item.Sku == nil || *item.Sku != "RH-01" {
			t.Errorf("other store's sku = %v", item.Sku)
		}
	})
}

func TestCreateItemValidation(t *testing.T) {
	a := newApp(t)
	token, _ := a.approvedStore("Validation Fish")

	admin := a.adminToken()
	retired := a.fishID("tuna")
	if res := a.call(http.MethodPatch, fmt.Sprintf("/v1/admin/fish/%s", retired), admin, map[string]any{"is_active": false}); res.status != http.StatusOK {
		t.Fatalf("retire tuna: %d", res.status)
	}

	with := func(change func(map[string]any)) map[string]any {
		body := a.listing("ilish")
		change(body)
		return body
	}
	cases := []struct {
		name  string
		body  map[string]any
		field string
	}{
		{"no fish", with(func(b map[string]any) { delete(b, "fish_id") }), "fish_id"},
		{"fish id is not an id", with(func(b map[string]any) { b["fish_id"] = "rohu" }), "fish_id"},
		{"fish not in the catalogue", with(func(b map[string]any) { b["fish_id"] = uuid.New() }), "fish_id"},
		{"retired fish", with(func(b map[string]any) { b["fish_id"] = retired }), "fish_id"},
		{"no price", with(func(b map[string]any) { delete(b, "price_per_kg_paise") }), "price_per_kg_paise"},
		{"price below Rs 1", with(func(b map[string]any) { b["price_per_kg_paise"] = 99 }), "price_per_kg_paise"},
		{"price above Rs 50,000", with(func(b map[string]any) { b["price_per_kg_paise"] = 5000001 }), "price_per_kg_paise"},
		{"negative stock", with(func(b map[string]any) { b["stock_grams"] = -1 }), "stock_grams"},
		{"stock above 2,000 kg", with(func(b map[string]any) { b["stock_grams"] = 2000001 }), "stock_grams"},
		{"minimum order too small", with(func(b map[string]any) { b["min_order_grams"] = 49 }), "min_order_grams"},
		{"step too large", with(func(b map[string]any) { b["step_grams"] = 5001 }), "step_grams"},
		{"no cuts", with(func(b map[string]any) { delete(b, "cuts") }), "cuts"},
		{"empty cuts", with(func(b map[string]any) { b["cuts"] = []any{} }), "cuts"},
		{"unknown cut", with(func(b map[string]any) { b["cuts"] = []map[string]any{{"code": "minced"}} }), "cuts[0].code"},
		{"cut listed twice", with(func(b map[string]any) {
			b["cuts"] = []map[string]any{{"code": "whole"}, {"code": "whole", "surcharge_per_kg_paise": 500}}
		}), "cuts"},
		{"negative surcharge", with(func(b map[string]any) {
			b["cuts"] = []map[string]any{{"code": "whole", "surcharge_per_kg_paise": -1}}
		}), "cuts[0].surcharge_per_kg_paise"},
		{"sku with spaces", with(func(b map[string]any) { b["sku"] = "RH 01" }), "sku"},
		{"sold_out is not the vendor's to set", with(func(b map[string]any) { b["status"] = "sold_out" }), "status"},
		{"in stock with nothing to sell", with(func(b map[string]any) { b["status"] = "in_stock"; b["stock_grams"] = 250 }), "status"},
		{"nine tags", with(func(b map[string]any) { b["tags"] = []string{"a", "b", "c", "d", "e", "f", "g", "h", "i"} }), "tags"},
		{"override without english", with(func(b map[string]any) { b["names_override"] = map[string]string{"bn": "ইলিশ"} }), "names_override"},
	}
	for _, tt := range cases {
		res := a.call(http.MethodPost, "/v1/vendor/items", token, tt.body)
		if res.status != http.StatusUnprocessableEntity {
			t.Errorf("%s: status %d, want 422: %s", tt.name, res.status, res.raw)
			continue
		}
		if detail := res.errorBody(t); detail.Fields[tt.field] == "" {
			t.Errorf("%s: fields = %v, want an error on %q", tt.name, detail.Fields, tt.field)
		}
	}
	if page := a.items(token, ""); len(page.Items) != 0 {
		t.Errorf("rejected requests created %d listings", len(page.Items))
	}

	t.Run("a vendor may hide a listing or hold it back from the start", func(t *testing.T) {
		for slug, status := range map[string]string{"ilish": "hidden", "koi": "out_of_stock"} {
			body := a.listing(slug)
			body["status"] = status
			if item := a.addItem(token, body); item.Status != status {
				t.Errorf("%s: status = %s, want %s", slug, item.Status, status)
			}
		}
	})
}

// The stock and status rules, which are what keep "in stock" honest:
// see the comment on UpdateVendorItem in queries/vendor_items.sql.
func TestItemStatusFollowsStock(t *testing.T) {
	a := newApp(t)
	token, _ := a.approvedStore("Status Fish")
	item := a.addItem(token, a.listing("rohu")) // 12 kg, min order 500 g, in stock

	step := func(name string, body map[string]any, wantStatus string, wantStock int32) {
		t.Helper()
		got, res := a.patchItem(token, item.ID, body)
		if res.status != http.StatusOK {
			t.Fatalf("%s: %d %s", name, res.status, res.raw)
		}
		if got.Status != wantStatus || got.StockGrams != wantStock {
			t.Fatalf("%s: status %s stock %d, want %s %d", name, got.Status, got.StockGrams, wantStatus, wantStock)
		}
	}
	refuse := func(name string, body map[string]any) {
		t.Helper()
		_, res := a.patchItem(token, item.ID, body)
		if res.status != http.StatusUnprocessableEntity || res.errorBody(t).Fields["status"] == "" {
			t.Fatalf("%s: %d %s, want 422 on status", name, res.status, res.raw)
		}
	}

	step("stock down to exactly one minimum order stays on sale", map[string]any{"stock_grams": 500}, "in_stock", 500)
	step("stock below one minimum order sells out", map[string]any{"stock_grams": 499}, "sold_out", 499)
	step("a price change does not touch status", map[string]any{"price_per_kg_paise": 34000}, "sold_out", 499)
	step("restocking a sold-out item puts it back on sale", map[string]any{"stock_grams": 8000}, "in_stock", 8000)

	step("the vendor switches it off", map[string]any{"status": "out_of_stock"}, "out_of_stock", 8000)
	step("restocking a switched-off item leaves it off", map[string]any{"stock_grams": 9000}, "out_of_stock", 9000)
	step("one tap puts it back", map[string]any{"status": "in_stock"}, "in_stock", 9000)

	step("raising the minimum order above the stock sells it out", map[string]any{"min_order_grams": 10000}, "sold_out", 9000)
	step("lowering it again puts it back", map[string]any{"min_order_grams": 1000}, "in_stock", 9000)

	step("hiding", map[string]any{"status": "hidden"}, "hidden", 9000)
	step("a hidden item ignores stock changes", map[string]any{"stock_grams": 0}, "hidden", 0)
	refuse("in stock with no stock", map[string]any{"status": "in_stock"})
	step("stock and status together", map[string]any{"status": "in_stock", "stock_grams": 3000}, "in_stock", 3000)
	refuse("in stock while emptying it", map[string]any{"status": "in_stock", "stock_grams": 0})

	// A refused change must leave the row exactly as it was.
	got := a.items(token, "").Items[0]
	if got.Status != "in_stock" || got.StockGrams != 3000 {
		t.Fatalf("after a refused change: status %s stock %d", got.Status, got.StockGrams)
	}
}

func TestUpdateItemFields(t *testing.T) {
	a := newApp(t)
	token, _ := a.approvedStore("Patch Fish")
	body := a.listing("bhetki")
	body["sku"], body["grade"], body["tags"] = "BK-1", "Medium", []string{"boneless"}
	body["names_override"] = map[string]string{"en": "Kolkata Bhetki", "bn": "কলকাতা ভেটকি"}
	item := a.addItem(token, body)

	t.Run("an empty patch changes nothing", func(t *testing.T) {
		got, res := a.patchItem(token, item.ID, map[string]any{})
		if res.status != http.StatusOK || got.PricePerKgPaise != item.PricePerKgPaise || *got.Sku != "BK-1" ||
			*got.Grade != "Medium" || len(got.Tags) != 1 || len(got.Cuts) != 2 || got.NamesOverride["bn"] == "" {
			t.Fatalf("empty patch: %d %+v", res.status, got)
		}
	})

	t.Run("null clears, absent keeps", func(t *testing.T) {
		got, res := a.patchItem(token, item.ID, map[string]any{"grade": nil})
		if res.status != http.StatusOK || got.Grade != nil || got.Sku == nil || got.NamesOverride == nil {
			t.Fatalf("clear grade: %d %+v", res.status, got)
		}
		got, res = a.patchItem(token, item.ID, map[string]any{"sku": nil, "names_override": nil, "tags": []string{}})
		if res.status != http.StatusOK || got.Sku != nil || got.NamesOverride != nil || len(got.Tags) != 0 {
			t.Fatalf("clear the rest: %d %+v", res.status, got)
		}
		got, res = a.patchItem(token, item.ID, map[string]any{"sku": "BK-2", "grade": "Large", "names_override": map[string]string{"en": "Big Bhetki"}})
		if res.status != http.StatusOK || *got.Sku != "BK-2" || *got.Grade != "Large" || got.NamesOverride["en"] != "Big Bhetki" || got.NamesOverride["bn"] != "" {
			t.Fatalf("set again: %d %+v", res.status, got)
		}
	})

	t.Run("cuts are replaced as a set", func(t *testing.T) {
		got, res := a.patchItem(token, item.ID, map[string]any{"cuts": []map[string]any{
			{"code": "fillet", "surcharge_per_kg_paise": 8000},
			{"code": "whole"},
			{"code": "steaks", "surcharge_per_kg_paise": 3000},
		}})
		want := []inventory.Cut{{Code: "whole"}, {Code: "steaks", SurchargePerKgPaise: 3000}, {Code: "fillet", SurchargePerKgPaise: 8000}}
		if res.status != http.StatusOK || !slices.Equal(got.Cuts, want) {
			t.Fatalf("replace cuts: %d %+v", res.status, got.Cuts)
		}
		// Changing one surcharge and dropping one cut in the same request.
		got, res = a.patchItem(token, item.ID, map[string]any{"cuts": []map[string]any{
			{"code": "fillet", "surcharge_per_kg_paise": 9000}, {"code": "whole"},
		}})
		want = []inventory.Cut{{Code: "whole"}, {Code: "fillet", SurchargePerKgPaise: 9000}}
		if res.status != http.StatusOK || !slices.Equal(got.Cuts, want) {
			t.Fatalf("change cuts: %d %+v", res.status, got.Cuts)
		}
	})

	t.Run("a patch that fails halfway changes nothing", func(t *testing.T) {
		// The price is fine, the status is not; neither may be applied, nor the cuts.
		_, res := a.patchItem(token, item.ID, map[string]any{
			"price_per_kg_paise": 99900, "stock_grams": 0, "status": "in_stock",
			"cuts": []map[string]any{{"code": "curry_cut"}},
		})
		if res.status != http.StatusUnprocessableEntity {
			t.Fatalf("status %d: %s", res.status, res.raw)
		}
		got := a.items(token, "").Items[0]
		if got.PricePerKgPaise != 32000 || got.StockGrams != 12000 || len(got.Cuts) != 2 || got.Cuts[1].Code != "fillet" {
			t.Fatalf("row changed despite the failure: %+v", got)
		}
	})

	t.Run("rejections", func(t *testing.T) {
		for name, tt := range map[string]struct {
			body  map[string]any
			field string
		}{
			"price too low":       {map[string]any{"price_per_kg_paise": 0}, "price_per_kg_paise"},
			"negative stock":      {map[string]any{"stock_grams": -5}, "stock_grams"},
			"cuts emptied":        {map[string]any{"cuts": []any{}}, "cuts"},
			"unknown cut":         {map[string]any{"cuts": []map[string]any{{"code": "whole"}, {"code": "diced"}}}, "cuts[1].code"},
			"sold_out by hand":    {map[string]any{"status": "sold_out"}, "status"},
			"grade too long":      {map[string]any{"grade": "0123456789012345678901234567890"}, "grade"},
			"malformed sku":       {map[string]any{"sku": "-leading-hyphen"}, "sku"},
			"override without en": {map[string]any{"names_override": map[string]string{"bn": "ভেটকি"}}, "names_override"},
		} {
			_, res := a.patchItem(token, item.ID, tt.body)
			if res.status != http.StatusUnprocessableEntity || res.errorBody(t).Fields[tt.field] == "" {
				t.Errorf("%s: %d %s, want 422 on %s", name, res.status, res.raw, tt.field)
			}
		}
		if _, res := a.patchItem(token, item.ID, map[string]any{"fish_id": a.fishID("rohu")}); res.status != http.StatusBadRequest {
			t.Errorf("changing the fish of a listing: %d, want 400 (unknown field)", res.status)
		}
	})
}

func TestInventoryListFiltersAndPages(t *testing.T) {
	a := newApp(t)
	token, _ := a.approvedStore("Paging Fish")

	slugs := []string{"rohu", "katla", "ilish", "pabda", "tangra"}
	var newestFirst []uuid.UUID
	for _, slug := range slugs {
		item := a.addItem(token, a.listing(slug))
		newestFirst = append([]uuid.UUID{item.ID}, newestFirst...)
	}
	if _, res := a.patchItem(token, newestFirst[0], map[string]any{"status": "hidden"}); res.status != http.StatusOK {
		t.Fatal("hide tangra")
	}
	if _, res := a.patchItem(token, newestFirst[1], map[string]any{"stock_grams": 0}); res.status != http.StatusOK {
		t.Fatal("empty pabda")
	}

	var seen []uuid.UUID
	cursor := ""
	for pages := 1; ; pages++ {
		page := a.items(token, "limit=2&cursor="+cursor)
		for _, it := range page.Items {
			seen = append(seen, it.ID)
			if len(it.Cuts) != 2 {
				t.Errorf("item %s came back with %d cuts", it.Fish.Slug, len(it.Cuts))
			}
		}
		if page.NextCursor == nil {
			if pages != 3 {
				t.Errorf("5 items at 2 per page took %d pages", pages)
			}
			break
		}
		cursor = *page.NextCursor
	}
	if !slices.Equal(seen, newestFirst) {
		t.Errorf("paged order = %v, want newest first %v", seen, newestFirst)
	}

	for status, want := range map[string]int{"in_stock": 3, "sold_out": 1, "hidden": 1, "out_of_stock": 0} {
		if got := len(a.items(token, "status="+status).Items); got != want {
			t.Errorf("status=%s: %d items, want %d", status, got, want)
		}
	}
	for _, query := range []string{"status=fresh", "limit=0", "cursor=!!!"} {
		if res := a.call(http.MethodGet, "/v1/vendor/items?"+query, token, nil); res.status != http.StatusBadRequest {
			t.Errorf("?%s: %d, want 400", query, res.status)
		}
	}
}

func TestRemovingAListing(t *testing.T) {
	a := newApp(t)
	token, _ := a.approvedStore("Removal Fish")
	item := a.addItem(token, a.listing("rohu"))
	path := fmt.Sprintf("/v1/vendor/items/%s", item.ID)

	if res := a.call(http.MethodDelete, path, token, nil); res.status != http.StatusNoContent || len(res.raw) != 0 {
		t.Fatalf("delete: %d %s", res.status, res.raw)
	}
	for _, method := range []string{http.MethodGet, http.MethodDelete} {
		if res := a.call(method, path, token, nil); res.status != http.StatusNotFound {
			t.Errorf("%s after delete: %d", method, res.status)
		}
	}
	if _, res := a.patchItem(token, item.ID, map[string]any{"stock_grams": 1000}); res.status != http.StatusNotFound {
		t.Errorf("patch after delete: %d", res.status)
	}
	if page := a.items(token, ""); len(page.Items) != 0 {
		t.Errorf("a removed listing is still listed")
	}

	// The row survives for order history, off sale.
	var status string
	var deleted bool
	if err := a.pool.QueryRow(context.Background(),
		`SELECT status, deleted_at IS NOT NULL FROM vendor_items WHERE id = $1`, item.ID).Scan(&status, &deleted); err != nil {
		t.Fatalf("the row is gone: %v", err)
	}
	if status != "hidden" || !deleted {
		t.Errorf("removed row: status %s deleted %v", status, deleted)
	}

	// And the fish can be listed afresh.
	if again := a.addItem(token, a.listing("rohu")); again.ID == item.ID {
		t.Error("relisting reused the removed row")
	}
}

func TestBulkStatus(t *testing.T) {
	a := newApp(t)
	token, _ := a.approvedStore("Bulk Fish")

	rohu := a.addItem(token, a.listing("rohu"))
	katla := a.addItem(token, a.listing("katla"))
	empty := a.listing("pabda")
	empty["stock_grams"] = 0
	pabda := a.addItem(token, empty) // sold_out, nothing to sell
	hide := a.listing("tangra")
	hide["status"] = "hidden"
	tangra := a.addItem(token, hide)

	// A second store whose stock must not move.
	otherToken, _ := a.approvedStore("Bystander Fish")
	bystander := a.addItem(otherToken, a.listing("rohu"))

	bulk := func(status string) inventory.BulkResult {
		t.Helper()
		res := a.call(http.MethodPost, "/v1/vendor/items/bulk-status", token, map[string]string{"status": status})
		if res.status != http.StatusOK {
			t.Fatalf("bulk %s: %d %s", status, res.status, res.raw)
		}
		var out inventory.BulkResult
		res.into(t, &out)
		return out
	}
	statuses := func() map[uuid.UUID]string {
		out := map[uuid.UUID]string{}
		for _, it := range a.items(token, "").Items {
			out[it.ID] = it.Status
		}
		return out
	}

	if got := bulk("out_of_stock"); got.Updated != 3 || got.Skipped != 0 {
		t.Fatalf("all out: %+v, want 3 updated (rohu, katla and the sold-out pabda)", got)
	}
	got := statuses()
	if got[rohu.ID] != "out_of_stock" || got[katla.ID] != "out_of_stock" || got[pabda.ID] != "out_of_stock" || got[tangra.ID] != "hidden" {
		t.Fatalf("after all out: %v", got)
	}

	// With everything off, restocking must not put anything back on sale.
	if restocked, _ := a.patchItem(token, pabda.ID, map[string]any{"stock_grams": 100}); restocked.Status != "out_of_stock" {
		t.Fatalf("restocked while off: %s", restocked.Status)
	}

	if got := bulk("in_stock"); got.Updated != 2 || got.Skipped != 1 {
		t.Fatalf("all in: %+v, want 2 updated and pabda skipped for lack of stock", got)
	}
	got = statuses()
	if got[rohu.ID] != "in_stock" || got[katla.ID] != "in_stock" || got[pabda.ID] != "out_of_stock" || got[tangra.ID] != "hidden" {
		t.Fatalf("after all in: %v", got)
	}
	if again := bulk("in_stock"); again.Updated != 0 || again.Skipped != 1 {
		t.Errorf("repeating all in: %+v", again)
	}

	if it := a.items(otherToken, "").Items[0]; it.ID != bystander.ID || it.Status != "in_stock" {
		t.Errorf("another store's listing changed: %+v", it)
	}

	for _, status := range []string{"hidden", "sold_out", ""} {
		res := a.call(http.MethodPost, "/v1/vendor/items/bulk-status", token, map[string]string{"status": status})
		if res.status != http.StatusUnprocessableEntity {
			t.Errorf("bulk %q: %d, want 422", status, res.status)
		}
	}
}

// Handoff section 8: a vendor can only ever act on their own store.
func TestVendorsCannotTouchEachOthersListings(t *testing.T) {
	a := newApp(t)
	owner, _ := a.approvedStore("Owner Fish")
	intruder, _ := a.approvedStore("Intruder Fish")
	item := a.addItem(owner, a.listing("rohu"))
	path := fmt.Sprintf("/v1/vendor/items/%s", item.ID)

	if res := a.call(http.MethodGet, path, intruder, nil); res.status != http.StatusNotFound {
		t.Errorf("get: %d", res.status)
	}
	if _, res := a.patchItem(intruder, item.ID, map[string]any{"price_per_kg_paise": 100, "cuts": []map[string]any{{"code": "fillet"}}}); res.status != http.StatusNotFound {
		t.Errorf("patch: %d", res.status)
	}
	if res := a.call(http.MethodDelete, path, intruder, nil); res.status != http.StatusNotFound {
		t.Errorf("delete: %d", res.status)
	}
	if page := a.items(intruder, ""); len(page.Items) != 0 {
		t.Errorf("the intruder's list shows %d items", len(page.Items))
	}

	res := a.call(http.MethodGet, path, owner, nil)
	var after inventory.Response
	res.into(t, &after)
	if after.PricePerKgPaise != 32000 || len(after.Cuts) != 2 || after.Status != "in_stock" {
		t.Fatalf("the owner's listing was changed: %+v", after)
	}
}

func TestInventoryNeedsAnApprovedStore(t *testing.T) {
	a := newApp(t)
	admin := a.adminToken()

	requests := []struct{ method, path string }{
		{http.MethodGet, "/v1/vendor/items"},
		{http.MethodPost, "/v1/vendor/items"},
		{http.MethodPost, "/v1/vendor/items/bulk-status"},
		{http.MethodGet, "/v1/vendor/items/7f2c1a52-0d7c-4d0e-9a53-2f0c5d1b7e11"},
		{http.MethodPatch, "/v1/vendor/items/7f2c1a52-0d7c-4d0e-9a53-2f0c5d1b7e11"},
		{http.MethodDelete, "/v1/vendor/items/7f2c1a52-0d7c-4d0e-9a53-2f0c5d1b7e11"},
		{http.MethodPatch, "/v1/vendor/profile"},
	}
	expect := func(who, token string, status int, code string) {
		t.Helper()
		for _, rq := range requests {
			res := a.call(rq.method, rq.path, token, map[string]any{})
			if res.status != status || res.errorBody(t).Code != code {
				t.Errorf("%s %s %s: %d %s, want %d %s", who, rq.method, rq.path, res.status, res.raw, status, code)
			}
		}
	}

	expect("anonymous", "", http.StatusUnauthorized, "unauthorized")
	expect("customer", a.signIn(dbtest.RandomPhone(t), "customer"), http.StatusForbidden, "forbidden")
	expect("admin", admin, http.StatusForbidden, "forbidden")

	vendor := a.signIn(dbtest.RandomPhone(t), "vendor")
	expect("vendor with no store", vendor, http.StatusNotFound, "vendor_not_registered")

	store := a.registerStore(vendor, "Waiting Fish")
	expect("store under review", vendor, http.StatusForbidden, "store_not_approved")

	if res := a.call(http.MethodPost, fmt.Sprintf("/v1/admin/vendors/%s/reject", store.ID), admin, map[string]string{"reason": "licence unreadable"}); res.status != http.StatusOK {
		t.Fatalf("reject: %d", res.status)
	}
	expect("rejected store", vendor, http.StatusForbidden, "store_not_approved")

	approved, approvedStore := a.approvedStore("Open Fish")
	item := a.addItem(approved, a.listing("rohu"))
	if res := a.call(http.MethodPost, fmt.Sprintf("/v1/admin/vendors/%s/suspend", approvedStore.ID), admin, nil); res.status != http.StatusOK {
		t.Fatalf("suspend: %d", res.status)
	}
	expect("suspended store", approved, http.StatusForbidden, "store_not_approved")
	_ = item
}

// Two requests racing to list the same fish: exactly one may win, and the
// loser gets a clean conflict rather than a 500.
func TestConcurrentListingOfTheSameFish(t *testing.T) {
	a := newApp(t)
	token, _ := a.approvedStore("Racing Fish")
	body := a.listing("rohu")

	const racers = 8
	statuses := make([]int, racers)
	var wg sync.WaitGroup
	for i := range racers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			statuses[i] = a.call(http.MethodPost, "/v1/vendor/items", token, body).status
		}()
	}
	wg.Wait()

	created, conflicts := 0, 0
	for _, s := range statuses {
		switch s {
		case http.StatusCreated:
			created++
		case http.StatusConflict:
			conflicts++
		}
	}
	if created != 1 || conflicts != racers-1 {
		t.Fatalf("statuses = %v, want one 201 and the rest 409", statuses)
	}
	if n := len(a.items(token, "").Items); n != 1 {
		t.Fatalf("%d listings exist", n)
	}
}

// A store sets its stock as a total, and a total is only right against what
// the store was looking at. Orders that came in while it typed are not to be
// wiped out by the figure it saves.
func TestAStoresStockEditDoesNotOverwriteOrdersPlacedMeanwhile(t *testing.T) {
	m := newMarket(t)
	a := m.a
	// The store opens its rohu to edit it: 12 kg on the screen.
	seen := m.rohu.StockGrams
	if seen != 12000 {
		t.Fatalf("the market's rohu starts at %d g", seen)
	}
	// While the form is open, a customer buys a kilogram and a half.
	if _, res := a.order(m.customer, uuid.NewString(), m.cod(line(m.rohu, "whole", 1500))); res.status != http.StatusCreated {
		t.Fatalf("place: %d %s", res.status, res.raw)
	}

	t.Run("a new figure typed from the old one is refused, and nothing is saved", func(t *testing.T) {
		// A delivery of three kilograms: the store types 15, meaning 12 + 3.
		_, res := a.patchItem(m.vendor, m.rohu.ID, map[string]any{
			"stock_grams": 15000, "stock_seen_grams": seen, "price_per_kg_paise": 35000,
		})
		detail := wantCode(t, res, http.StatusConflict, "stock_changed")
		if !strings.Contains(detail.Message, "10500 g") {
			t.Fatalf("the refusal does not say what the listing holds now: %q", detail.Message)
		}
		if grams, _ := a.stock(m.rohu.ID); grams != 10500 {
			t.Fatalf("stock = %d g after a refused edit, want the 10500 g the order left", grams)
		}
		if price := a.count(`SELECT price_per_kg_paise FROM vendor_items WHERE id = $1`, m.rohu.ID); price != 32000 {
			t.Fatalf("the price was changed to %d by an edit that was refused", price)
		}
	})

	t.Run("typed again from the true figure, it is saved", func(t *testing.T) {
		item, res := a.patchItem(m.vendor, m.rohu.ID, map[string]any{"stock_grams": 13500, "stock_seen_grams": 10500})
		if res.status != http.StatusOK || item.StockGrams != 13500 {
			t.Fatalf("edit from the true figure: %d %s", res.status, res.raw)
		}
	})

	t.Run("a form that left the stock alone does not put the old figure back", func(t *testing.T) {
		// The form is opened at 13.5 kg, a kilogram is ordered, and the store
		// saves a new price. Its form sends every field, the stock included,
		// exactly as it was shown.
		m.newcomer()
		if _, res := a.order(m.customer, uuid.NewString(), m.cod(line(m.rohu, "whole", 1000))); res.status != http.StatusCreated {
			t.Fatalf("place: %d %s", res.status, res.raw)
		}
		item, res := a.patchItem(m.vendor, m.rohu.ID, map[string]any{
			"stock_grams": 13500, "stock_seen_grams": 13500, "price_per_kg_paise": 34000,
		})
		if res.status != http.StatusOK || item.PricePerKgPaise != 34000 {
			t.Fatalf("a change of price: %d %s", res.status, res.raw)
		}
		if item.StockGrams != 12500 {
			t.Fatalf("stock = %d g after a change of price alone, want the 12500 g that is there", item.StockGrams)
		}
	})

	t.Run("an edit that does not say what it saw is taken as it is", func(t *testing.T) {
		// What a client that does not know the field still gets.
		item, res := a.patchItem(m.vendor, m.rohu.ID, map[string]any{"stock_grams": 8000})
		if res.status != http.StatusOK || item.StockGrams != 8000 {
			t.Fatalf("a plain edit: %d %s", res.status, res.raw)
		}
	})
}
