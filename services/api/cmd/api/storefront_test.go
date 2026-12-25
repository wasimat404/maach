package main

import (
	"context"
	"fmt"
	"math"
	"math/rand/v2"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"maach/services/api/internal/geo"
	"maach/services/api/internal/platform/dbtest"
	"maach/services/api/internal/platform/httpx"
	"maach/services/api/internal/storefront"
	"maach/services/api/internal/vendors"
)

// The storefront tests are set around Gariahat. A thousandth of a degree of
// latitude is 111 m, so north(1000) is a point one kilometre up the road.
var gariahat = geo.Point{Lat: 22.5177, Lng: 88.3653}

var saltLake = geo.Point{Lat: 22.5760, Lng: 88.4337}

func north(metres float64) geo.Point {
	return geo.Point{Lat: gariahat.Lat + metres/111194.9, Lng: gariahat.Lng}
}

// tuesdayMorning is when these tests happen unless they move the clock: a
// store open 06:00 to 21:00 is open. 15 December 2026 is a Tuesday.
var tuesdayMorning = time.Date(2026, time.December, 15, 10, 0, 0, 0, vendors.IST)

func allWeek(opens, closes string) []map[string]any {
	week := make([]map[string]any, 7)
	for d := range week {
		week[d] = day(d, opens, closes)
	}
	return week
}

// shop registers a store at a place and has it approved. It is not yet open.
func (a *app) shop(name string, at geo.Point, radiusM int) (token string, store vendors.Response) {
	a.t.Helper()
	token = a.signIn(dbtest.RandomPhone(a.t), "vendor")
	details := storeDetails(name)
	details["lat"], details["lng"], details["delivery_radius_m"] = at.Lat, at.Lng, radiusM
	res := a.call(http.MethodPost, "/v1/vendor/register", token, details)
	if res.status != http.StatusCreated {
		a.t.Fatalf("register %q: %d %s", name, res.status, res.raw)
	}
	res.into(a.t, &store)
	if res := a.call(http.MethodPost, fmt.Sprintf("/v1/admin/vendors/%s/approve", store.ID), a.adminToken(), nil); res.status != http.StatusOK {
		a.t.Fatalf("approve %q: %d %s", name, res.status, res.raw)
	}
	return token, store
}

// openShop is shop, then open 06:00 to 21:00 every day and taking orders.
func (a *app) openShop(name string, at geo.Point, radiusM int) (token string, store vendors.Response) {
	a.t.Helper()
	token, store = a.shop(name, at, radiusM)
	if _, res := a.patchProfile(token, map[string]any{"hours": allWeek("06:00", "21:00"), "accepting_orders": true}); res.status != http.StatusOK {
		a.t.Fatalf("open %q: %d %s", name, res.status, res.raw)
	}
	return token, store
}

// clearStorefrontCache empties this test's corner of Redis, which is how a
// test skips the thirty seconds a real customer would wait for fresh data.
func (a *app) clearStorefrontCache() {
	a.t.Helper()
	a.storefront.ForgetEverything()
	if keys := a.cacheKeys("*"); len(keys) > 0 {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := a.rdb.Del(ctx, keys...).Err(); err != nil {
			a.t.Fatal(err)
		}
	}
}

// cacheKeys lists this test's cache keys matching a pattern.
func (a *app) cacheKeys(pattern string) []string {
	a.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var keys []string
	iter := a.rdb.Scan(ctx, 0, a.cacheNamespace+pattern, 1000).Iterator()
	for iter.Next(ctx) {
		keys = append(keys, iter.Val())
	}
	if err := iter.Err(); err != nil {
		a.t.Fatal(err)
	}
	return keys
}

func at(p geo.Point) string {
	return fmt.Sprintf("lat=%v&lng=%v", p.Lat, p.Lng)
}

func (a *app) nearby(p geo.Point, extra string) httpx.Page[storefront.ShopResponse] {
	a.t.Helper()
	res := a.call(http.MethodGet, "/v1/vendors?"+at(p)+extra, "", nil)
	if res.status != http.StatusOK {
		a.t.Fatalf("nearby %+v%s: %d %s", p, extra, res.status, res.raw)
	}
	var page httpx.Page[storefront.ShopResponse]
	res.into(a.t, &page)
	return page
}

func shopNames(shops []storefront.ShopResponse) string {
	names := make([]string, len(shops))
	for i, s := range shops {
		names[i] = s.Name
	}
	return strings.Join(names, ", ")
}

func (a *app) shopPage(slug, query string) (storefront.ShopPageResponse, result) {
	a.t.Helper()
	res := a.call(http.MethodGet, "/v1/vendors/"+slug+"?"+query, "", nil)
	var page storefront.ShopPageResponse
	if res.status == http.StatusOK {
		res.into(a.t, &page)
	}
	return page, res
}

func itemNames(items []storefront.Item) string {
	names := make([]string, len(items))
	for i, it := range items {
		names[i] = it.Names["en"]
	}
	return strings.Join(names, ", ")
}

func (a *app) search(q string, p geo.Point, extra string) httpx.Page[storefront.OfferResponse] {
	a.t.Helper()
	res := a.call(http.MethodGet, "/v1/search?q="+url.QueryEscape(q)+"&"+at(p)+extra, "", nil)
	if res.status != http.StatusOK {
		a.t.Fatalf("search %q: %d %s", q, res.status, res.raw)
	}
	var page httpx.Page[storefront.OfferResponse]
	res.into(a.t, &page)
	return page
}

// offers renders search results as "fish@Store, ..." for comparison.
func offers(items []storefront.OfferResponse) string {
	parts := make([]string, len(items))
	for i, o := range items {
		parts[i] = o.Item.Fish.Slug + "@" + o.Shop.Name
	}
	return strings.Join(parts, ", ")
}

// M3 "done when": a customer at a Kolkata address sees only the stores whose
// delivery circle covers it.
func TestNearbyShowsOnlyStoresWhoseCircleCoversThePoint(t *testing.T) {
	a := newApp(t)
	a.now = tuesdayMorning
	a.openShop("Wide", gariahat, 3000)
	a.openShop("Small", north(30), 500)
	a.openShop("Salt Lake", saltLake, 3000)

	t.Run("inside the wide circle only", func(t *testing.T) {
		page := a.nearby(north(1145), "")
		if got := shopNames(page.Items); got != "Wide" {
			t.Fatalf("stores = %q, want only Wide (Small's 500 m does not reach)", got)
		}
		if d := *page.Items[0].DistanceM; d != 1145 {
			t.Errorf("distance = %d m, want 1145", d)
		}
	})

	t.Run("inside both, the nearer first", func(t *testing.T) {
		page := a.nearby(north(250), "")
		if got := shopNames(page.Items); got != "Small, Wide" {
			t.Fatalf("stores = %q, want Small (220 m) then Wide (250 m)", got)
		}
	})

	t.Run("across town", func(t *testing.T) {
		if got := shopNames(a.nearby(saltLake, "").Items); got != "Salt Lake" {
			t.Fatalf("stores = %q, want only Salt Lake", got)
		}
	})

	t.Run("somewhere nobody delivers is an empty page, not an error", func(t *testing.T) {
		page := a.nearby(geo.Point{Lat: 22.45, Lng: 88.25}, "")
		if page.Items == nil || len(page.Items) != 0 || page.NextCursor != nil {
			t.Fatalf("page = %+v, want an empty list", page)
		}
	})

	t.Run("the answer may be cached by the browser", func(t *testing.T) {
		res := a.call(http.MethodGet, "/v1/vendors?"+at(gariahat), "", nil)
		if got := res.header.Get("Cache-Control"); got != "public, max-age=30" {
			t.Fatalf("Cache-Control = %q", got)
		}
	})
}

// farCornerOfCell returns a point in the same cache cell as p and more than
// beyondM metres from it: the cell's farthest corner, nudged inwards so that
// it is in the cell and not on its edge.
func farCornerOfCell(t *testing.T, p geo.Point, beyondM float64) geo.Point {
	t.Helper()
	cell := geo.CellAt(p)
	far := p
	for _, lat := range []float64{cell.Bounds.MinLat + 1e-6, cell.Bounds.MaxLat - 1e-6} {
		for _, lng := range []float64{cell.Bounds.MinLng + 1e-6, cell.Bounds.MaxLng - 1e-6} {
			if corner := (geo.Point{Lat: lat, Lng: lng}); geo.DistanceMeters(p, corner) > geo.DistanceMeters(p, far) {
				far = corner
			}
		}
	}
	if geo.CellAt(far).Hash != cell.Hash || geo.DistanceMeters(p, far) <= beyondM {
		t.Fatalf("test setup: %+v must share the cell with %+v and be over %.0f m from it (it is %.0f m)", far, p, beyondM, geo.DistanceMeters(p, far))
	}
	return far
}

// Two people in the same few streets share one cache entry. They must still
// each get the answer for where they are standing.
func TestNearbyIsExactWithinOneCacheCell(t *testing.T) {
	a := newApp(t)
	a.now = tuesdayMorning
	a.openShop("Corner Stall", gariahat, 500)

	cell := geo.CellAt(gariahat)
	far := farCornerOfCell(t, gariahat, 500)

	// Asked in this order, the second answer comes from the entry the first
	// request stored.
	if got := shopNames(a.nearby(far, "").Items); got != "" {
		t.Fatalf("%.0f m from a stall that delivers 500 m: got %q, want nothing", geo.DistanceMeters(gariahat, far), got)
	}
	if got := shopNames(a.nearby(gariahat, "").Items); got != "Corner Stall" {
		t.Fatalf("at the stall's door: got %q, want Corner Stall", got)
	}
	if got := shopNames(a.nearby(far, "").Items); got != "" {
		t.Fatalf("back at the far corner: got %q, want nothing", got)
	}
	if keys := a.cacheKeys("*cell:*"); len(keys) != 1 || !strings.HasSuffix(keys[0], "cell:"+cell.Hash) {
		t.Fatalf("cache keys = %v, want the one entry for cell %s", keys, cell.Hash)
	}
}

// The list is computed in Go from a cached superset. The database is the
// authority on who delivers where, so for scattered stores and customers the
// two must name the same stores in the same order.
func TestNearbyAgreesWithPostGIS(t *testing.T) {
	a := newApp(t)
	a.now = tuesdayMorning
	rng := rand.New(rand.NewPCG(7, 11))
	within := func(b geo.Bounds) geo.Point {
		return geo.Point{Lat: b.MinLat + rng.Float64()*(b.MaxLat-b.MinLat), Lng: b.MinLng + rng.Float64()*(b.MaxLng-b.MinLng)}
	}
	city := geo.Bounds{MinLat: 22.48, MaxLat: 22.62, MinLng: 88.30, MaxLng: 88.45}

	for i := range 12 {
		// Radii from a stall that serves its own lane to one that crosses the city.
		radius := []int{500, 800, 1500, 3000, 6000, 15000}[i%6]
		a.openShop(fmt.Sprintf("Store %02d", i), within(city), radius)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	covered := 0
	for range 150 {
		p := within(city)
		rows, err := a.pool.Query(ctx, `
			SELECT name FROM vendors
			 WHERE status = 'approved' AND ST_DWithin(location, $1::geography, delivery_radius_m, false)
			 ORDER BY ST_Distance(location, $1::geography, false)`, p)
		if err != nil {
			t.Fatal(err)
		}
		var want []string
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err != nil {
				t.Fatal(err)
			}
			want = append(want, name)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}

		if got := shopNames(a.nearby(p, "&limit=100").Items); got != strings.Join(want, ", ") {
			t.Fatalf("at %+v\n  API:     %s\n  PostGIS: %s", p, got, strings.Join(want, ", "))
		}
		covered += len(want)
	}
	// Guard against a setup in which both sides trivially agree on nothing.
	if covered < 150 {
		t.Fatalf("only %d store sightings across 150 points; the setup is too sparse to prove anything", covered)
	}
}

func TestNearbyPutsOpenStoresFirst(t *testing.T) {
	a := newApp(t)
	a.now = tuesdayMorning

	a.openShop("Far And Open", north(2000), 5000)

	wednesdays, _ := a.shop("Wednesdays Only", north(500), 5000)
	a.patchProfile(wednesdays, map[string]any{"hours": []map[string]any{day(3, "06:00", "13:00")}, "accepting_orders": true})

	holiday, _ := a.openShop("On Holiday", north(100), 5000)
	a.patchProfile(holiday, map[string]any{"vacation_mode": true})

	// Hours set, but the owner has not switched ordering on.
	off, _ := a.shop("Switched Off", north(200), 5000)
	a.patchProfile(off, map[string]any{"hours": allWeek("06:00", "21:00")})

	byName := func(page httpx.Page[storefront.ShopResponse]) map[string]storefront.ShopResponse {
		m := map[string]storefront.ShopResponse{}
		for _, s := range page.Items {
			m[s.Name] = s
		}
		return m
	}
	wednesdaySix := time.Date(2026, time.December, 16, 6, 0, 0, 0, vendors.IST)

	t.Run("Tuesday morning", func(t *testing.T) {
		page := a.nearby(gariahat, "")
		if got := shopNames(page.Items); got != "Far And Open, On Holiday, Switched Off, Wednesdays Only" {
			t.Fatalf("order = %q, want the open store first and the closed ones by distance", got)
		}
		shops := byName(page)
		if s := shops["Far And Open"]; !s.OpenNow || s.NextOpenAt != nil {
			t.Errorf("open store: open_now %v next_open_at %v", s.OpenNow, s.NextOpenAt)
		}
		if s := shops["Wednesdays Only"]; s.OpenNow || s.NextOpenAt == nil || !s.NextOpenAt.Equal(wednesdaySix) {
			t.Errorf("Wednesdays Only: open_now %v next_open_at %v, want closed until %v", s.OpenNow, s.NextOpenAt, wednesdaySix)
		}
		// A store on holiday or switched off has hours, but no promise to keep them.
		for _, name := range []string{"On Holiday", "Switched Off"} {
			if s := shops[name]; s.OpenNow || s.NextOpenAt != nil {
				t.Errorf("%s: open_now %v next_open_at %v, want closed with no reopening time", name, s.OpenNow, s.NextOpenAt)
			}
		}
	})

	// The clock moves; the cache is not touched. What is cached is the hours,
	// and "open" is decided when the question is asked.
	t.Run("Wednesday morning, from the same cache entry", func(t *testing.T) {
		a.now = time.Date(2026, time.December, 16, 7, 0, 0, 0, vendors.IST)
		if got := shopNames(a.nearby(gariahat, "").Items); got != "Wednesdays Only, Far And Open, On Holiday, Switched Off" {
			t.Fatalf("order = %q", got)
		}
	})

	t.Run("Tuesday night everything is closed", func(t *testing.T) {
		a.now = time.Date(2026, time.December, 15, 22, 0, 0, 0, vendors.IST)
		page := a.nearby(gariahat, "")
		if got := shopNames(page.Items); got != "On Holiday, Switched Off, Wednesdays Only, Far And Open" {
			t.Fatalf("order = %q, want plain distance order", got)
		}
		if s := byName(page)["Far And Open"]; s.OpenNow || s.NextOpenAt == nil || !s.NextOpenAt.Equal(wednesdaySix) {
			t.Errorf("Far And Open at night: open_now %v next_open_at %v", s.OpenNow, s.NextOpenAt)
		}
	})
}

func TestNearbyListsOnlyApprovedStores(t *testing.T) {
	a := newApp(t)
	a.now = tuesdayMorning
	admin := a.adminToken()

	_, approved := a.openShop("Approved", gariahat, 3000)

	pending := a.signIn(dbtest.RandomPhone(t), "vendor")
	a.registerStore(pending, "Still Pending")

	rejected := a.signIn(dbtest.RandomPhone(t), "vendor")
	rejectedStore := a.registerStore(rejected, "Rejected")
	if res := a.call(http.MethodPost, fmt.Sprintf("/v1/admin/vendors/%s/reject", rejectedStore.ID), admin, map[string]string{"reason": "licence unreadable"}); res.status != http.StatusOK {
		t.Fatalf("reject: %d %s", res.status, res.raw)
	}

	if got := shopNames(a.nearby(gariahat, "").Items); got != "Approved" {
		t.Fatalf("stores = %q, want only Approved", got)
	}

	if res := a.call(http.MethodPost, fmt.Sprintf("/v1/admin/vendors/%s/suspend", approved.ID), admin, nil); res.status != http.StatusOK {
		t.Fatalf("suspend: %d %s", res.status, res.raw)
	}
	a.clearStorefrontCache()
	if got := shopNames(a.nearby(gariahat, "").Items); got != "" {
		t.Fatalf("after suspension: %q, want no stores", got)
	}
}

func TestNearbyPaging(t *testing.T) {
	a := newApp(t)
	a.now = tuesdayMorning
	for i, name := range []string{"A", "B", "C", "D", "E"} {
		a.openShop("Store "+name, north(float64(200*(i+1))), 5000)
	}

	var seen []string
	cursor, pages := "", 0
	for {
		page := a.nearby(gariahat, "&limit=2"+cursor)
		pages++
		for _, s := range page.Items {
			seen = append(seen, s.Name)
		}
		if page.NextCursor == nil {
			break
		}
		if len(page.Items) != 2 {
			t.Fatalf("page %d has %d stores but says there are more", pages, len(page.Items))
		}
		cursor = "&cursor=" + *page.NextCursor
	}
	if got := strings.Join(seen, ", "); got != "Store A, Store B, Store C, Store D, Store E" || pages != 3 {
		t.Fatalf("walked %d pages: %q", pages, got)
	}

	// A store opens nearer than everything between two requests. The second
	// page still starts after the last store the customer saw.
	first := a.nearby(gariahat, "&limit=2")
	a.openShop("Newcomer", north(50), 5000)
	a.clearStorefrontCache()
	second := a.nearby(gariahat, "&limit=2&cursor="+*first.NextCursor)
	if got := shopNames(second.Items); got != "Store C, Store D" {
		t.Fatalf("page two after a newcomer = %q, want Store C, Store D (no repeat of Store B)", got)
	}

	for _, bad := range []string{"&limit=0", "&limit=101", "&limit=two", "&cursor=%25%25%25", "&cursor=bm90IGpzb24"} {
		res := a.call(http.MethodGet, "/v1/vendors?"+at(gariahat)+bad, "", nil)
		if res.status != http.StatusBadRequest || res.errorBody(t).Code != "invalid_page" {
			t.Errorf("%s: %d %s, want 400 invalid_page", bad, res.status, res.raw)
		}
	}
}

func TestStorefrontLocationParameters(t *testing.T) {
	a := newApp(t)
	a.now = tuesdayMorning

	for _, path := range []string{"/v1/vendors?", "/v1/search?q=ilish&"} {
		for _, bad := range []string{"", "lat=22.5", "lng=88.3", "lat=north&lng=88.3", "lat=NaN&lng=88.3", "lat=22.5&lng=Inf", "lat=91&lng=88.3", "lat=22.5&lng=181"} {
			res := a.call(http.MethodGet, path+bad, "", nil)
			if res.status != http.StatusBadRequest || res.errorBody(t).Code != "invalid_location" {
				t.Errorf("%s%s: %d %s, want 400 invalid_location", path, bad, res.status, res.raw)
			}
		}
		// Well formed, but Delhi.
		res := a.call(http.MethodGet, path+"lat=28.6139&lng=77.2090", "", nil)
		if res.status != http.StatusUnprocessableEntity || res.errorBody(t).Code != "outside_service_area" {
			t.Errorf("%sDelhi: %d %s, want 422 outside_service_area", path, res.status, res.raw)
		}
	}
	// A request we refused must not have left anything in the cache.
	if keys := a.cacheKeys("*"); len(keys) != 0 {
		t.Fatalf("refused requests created cache entries: %v", keys)
	}
}

func TestShopPage(t *testing.T) {
	a := newApp(t)
	a.now = tuesdayMorning
	token, store := a.openShop("Lake Market Fish", gariahat, 3000)

	rohu := a.addItem(token, a.listing("rohu"))
	a.addItem(token, with(a.listing("katla"), map[string]any{"names_override": map[string]string{"en": "Big Katla"}, "sku": "KAT-01"}))
	a.addItem(token, with(a.listing("ilish"), map[string]any{"stock_grams": 0}))
	a.addItem(token, with(a.listing("bhetki"), map[string]any{"status": "out_of_stock"}))
	a.addItem(token, with(a.listing("pabda"), map[string]any{"status": "hidden"}))
	removed := a.addItem(token, a.listing("tangra"))
	if res := a.call(http.MethodDelete, fmt.Sprintf("/v1/vendor/items/%s", removed.ID), token, nil); res.status != http.StatusNoContent {
		t.Fatalf("remove: %d", res.status)
	}

	page, res := a.shopPage(store.Slug, "")
	if res.status != http.StatusOK {
		t.Fatalf("store page: %d %s", res.status, res.raw)
	}

	t.Run("items: what can be bought first, hidden and removed never", func(t *testing.T) {
		if got := itemNames(page.Items); got != "Big Katla, Rohu, Bhetki, Ilish" {
			t.Fatalf("items = %q", got)
		}
		got := page.Items[1]
		if got.ID != rohu.ID || got.Fish.Slug != "rohu" || got.Names["bn"] != "রুই" || got.PricePerKgPaise != 32000 ||
			!got.Available || got.AvailableGrams != 12000 || got.MinOrderGrams != 500 || got.StepGrams != 250 {
			t.Errorf("rohu = %+v", got)
		}
		// Cuts come in the catalogue's order, whatever order the vendor sent.
		if len(got.Cuts) != 2 || got.Cuts[0].Code != "whole" || got.Cuts[0].SurchargePerKgPaise != 0 || got.Cuts[0].Names["en"] != "Whole" ||
			got.Cuts[1].Code != "bengali_cut" || got.Cuts[1].SurchargePerKgPaise != 2000 || got.Cuts[1].Names["bn"] == "" {
			t.Errorf("rohu cuts = %+v", got.Cuts)
		}
		if katla := page.Items[0]; katla.Fish.Names["en"] != "Katla" || katla.Names["en"] != "Big Katla" {
			t.Errorf("katla = %+v, want the store's wording beside the catalogue's", katla)
		}
		for _, sold := range page.Items[2:] {
			if sold.Available || sold.AvailableGrams != 0 {
				t.Errorf("%s: available %v with %d g, want unavailable with nothing to order", sold.Names["en"], sold.Available, sold.AvailableGrams)
			}
		}
	})

	t.Run("the store", func(t *testing.T) {
		s := page.Shop
		if s.ID != store.ID || s.Slug != "lake-market-fish" || s.Name != "Lake Market Fish" || s.City != "Kolkata" ||
			s.Line1 != "Stall 14, Gariahat Market" || s.Pincode != "700019" || s.Location != gariahat || s.DeliveryRadiusM != 3000 {
			t.Errorf("store = %+v", s)
		}
		if !s.OpenNow || s.NextOpenAt != nil || !s.CodEnabled {
			t.Errorf("open_now %v next_open_at %v cod %v", s.OpenNow, s.NextOpenAt, s.CodEnabled)
		}
		if len(s.Hours) != 7 || s.Hours[0].Weekday != 0 || *s.Hours[2].Opens != "06:00" || *s.Hours[2].Closes != "21:00" || s.Hours[2].Closed {
			t.Errorf("hours = %+v", s.Hours)
		}
		if s.DistanceM != nil || s.Delivers != nil {
			t.Errorf("no point was given, yet distance_m = %v and delivers = %v", s.DistanceM, s.Delivers)
		}
	})

	t.Run("nothing private is published", func(t *testing.T) {
		for _, secret := range []string{"sku", "KAT-01", "wholesale", "phone", "+9198300", "email", "example.com", "commission", "owner", "stock_grams", "accepting_orders", "taking_orders", "status"} {
			if strings.Contains(string(res.raw), secret) {
				t.Errorf("the public page contains %q:\n%s", secret, res.raw)
			}
		}
	})

	t.Run("with a point it says how far and whether it delivers", func(t *testing.T) {
		near, _ := a.shopPage(store.Slug, at(north(1145)))
		if near.Shop.DistanceM == nil || *near.Shop.DistanceM != 1145 || near.Shop.Delivers == nil || !*near.Shop.Delivers {
			t.Errorf("1145 m away: distance %v delivers %v", near.Shop.DistanceM, near.Shop.Delivers)
		}
		far, _ := a.shopPage(store.Slug, at(saltLake))
		if far.Shop.Delivers == nil || *far.Shop.Delivers || *far.Shop.DistanceM < 9000 {
			t.Errorf("Salt Lake: distance %v delivers %v", far.Shop.DistanceM, far.Shop.Delivers)
		}
		// The page can be looked at from anywhere; it just will not deliver there.
		if delhi, res := a.shopPage(store.Slug, "lat=28.6139&lng=77.2090"); res.status != http.StatusOK || *delhi.Shop.Delivers {
			t.Errorf("from Delhi: %d delivers %v", res.status, delhi.Shop.Delivers)
		}
		if _, res := a.shopPage(store.Slug, "lat=22.5"); res.status != http.StatusBadRequest || res.errorBody(t).Code != "invalid_location" {
			t.Errorf("half a point: %d %s", res.status, res.raw)
		}
	})

	t.Run("items are paged in the same order", func(t *testing.T) {
		first, _ := a.shopPage(store.Slug, "limit=3")
		if got := itemNames(first.Items); got != "Big Katla, Rohu, Bhetki" || first.NextCursor == nil {
			t.Fatalf("page one = %q, next %v", got, first.NextCursor)
		}
		second, _ := a.shopPage(store.Slug, "limit=3&cursor="+*first.NextCursor)
		if got := itemNames(second.Items); got != "Ilish" || second.NextCursor != nil || second.Shop.ID != store.ID {
			t.Fatalf("page two = %q, next %v", got, second.NextCursor)
		}
	})
}

func TestShopPageExistsOnlyForApprovedStores(t *testing.T) {
	a := newApp(t)
	a.now = tuesdayMorning
	admin := a.adminToken()

	for _, slug := range []string{"no-such-store", "Not_A_Slug", "-leading-hyphen", "double--hyphen", strings.Repeat("a", 101)} {
		if _, res := a.shopPage(slug, ""); res.status != http.StatusNotFound {
			t.Errorf("%q: %d, want 404", slug, res.status)
		}
	}
	// None of them leaves anything behind. There is no end to the names that
	// name no store, and whoever asks for them chooses what would be stored.
	if keys := a.cacheKeys("*shop:*"); len(keys) != 0 {
		t.Fatalf("cache keys = %v, want nothing kept for stores that do not exist", keys)
	}

	owner := a.signIn(dbtest.RandomPhone(t), "vendor")
	store := a.registerStore(owner, "New Arrival")
	if _, res := a.shopPage(store.Slug, ""); res.status != http.StatusNotFound {
		t.Fatalf("a store awaiting review has a public page: %d", res.status)
	}

	// Approval and suspension both show at once, not when the cache expires.
	if res := a.call(http.MethodPost, fmt.Sprintf("/v1/admin/vendors/%s/approve", store.ID), admin, nil); res.status != http.StatusOK {
		t.Fatalf("approve: %d %s", res.status, res.raw)
	}
	if page, res := a.shopPage(store.Slug, ""); res.status != http.StatusOK || page.Shop.OpenNow {
		t.Fatalf("just approved: %d open_now %v, want a page for a store that is not open yet", res.status, page.Shop.OpenNow)
	}
	if res := a.call(http.MethodPost, fmt.Sprintf("/v1/admin/vendors/%s/suspend", store.ID), admin, nil); res.status != http.StatusOK {
		t.Fatalf("suspend: %d %s", res.status, res.raw)
	}
	if _, res := a.shopPage(store.Slug, ""); res.status != http.StatusNotFound {
		t.Fatalf("just suspended: %d, want 404", res.status)
	}
}

func TestShopPageIsCachedAndVendorChangesShowAtOnce(t *testing.T) {
	a := newApp(t)
	a.now = tuesdayMorning
	token, store := a.openShop("Fresh Catch", gariahat, 3000)
	rohu := a.addItem(token, a.listing("rohu"))

	price := func() int32 {
		t.Helper()
		page, res := a.shopPage(store.Slug, "")
		if res.status != http.StatusOK || len(page.Items) != 1 {
			t.Fatalf("store page: %d %s", res.status, res.raw)
		}
		return page.Items[0].PricePerKgPaise
	}
	if got := price(); got != 32000 {
		t.Fatalf("price = %d", got)
	}

	// A change made behind the API's back is not seen: the page is being
	// served from Redis, which is the point of it.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := a.pool.Exec(ctx, `UPDATE vendor_items SET price_per_kg_paise = 99900 WHERE id = $1`, rohu.ID); err != nil {
		t.Fatal(err)
	}
	if got := price(); got != 32000 {
		t.Fatalf("price = %d straight after a direct database change; the page is not being served from the cache", got)
	}
	a.clearStorefrontCache()
	if got := price(); got != 99900 {
		t.Fatalf("price = %d after the cache entry was dropped, want 99900", got)
	}

	// The vendor's own changes drop the page themselves.
	if _, res := a.patchItem(token, rohu.ID, map[string]any{"price_per_kg_paise": 35000}); res.status != http.StatusOK {
		t.Fatalf("patch: %d %s", res.status, res.raw)
	}
	if got := price(); got != 35000 {
		t.Fatalf("price = %d right after the vendor changed it to 35000", got)
	}

	if res := a.call(http.MethodPost, "/v1/vendor/items/bulk-status", token, map[string]string{"status": "out_of_stock"}); res.status != http.StatusOK {
		t.Fatalf("bulk: %d %s", res.status, res.raw)
	}
	if page, _ := a.shopPage(store.Slug, ""); page.Items[0].Available {
		t.Fatal("the item still shows as available right after the vendor marked everything out of stock")
	}

	a.patchProfile(token, map[string]any{"vacation_mode": true})
	if page, _ := a.shopPage(store.Slug, ""); page.Shop.OpenNow {
		t.Fatal("the store still shows as open right after going on holiday")
	}

	// A request the API refused changed nothing, and must not drop the page:
	// the entry from the request above has to survive it.
	before := a.cacheKeys("*shop:*")
	if _, res := a.patchItem(token, rohu.ID, map[string]any{"price_per_kg_paise": -5}); res.status != http.StatusUnprocessableEntity {
		t.Fatalf("invalid patch: %d", res.status)
	}
	if after := a.cacheKeys("*shop:*"); len(before) != 1 || !slices.Equal(before, after) {
		t.Fatalf("a refused change dropped the cached page: before %v, after %v", before, after)
	}
}

func TestSearch(t *testing.T) {
	a := newApp(t)
	a.now = tuesdayMorning

	alpha, _ := a.openShop("Alpha", gariahat, 3000)
	a.addItem(alpha, with(a.listing("ilish"), map[string]any{"price_per_kg_paise": 180000}))
	a.addItem(alpha, a.listing("rohu"))
	a.addItem(alpha, a.listing("bhola"))
	a.addItem(alpha, with(a.listing("pabda"), map[string]any{"status": "hidden"}))

	beta, _ := a.openShop("Beta", north(1000), 3000)
	a.addItem(beta, with(a.listing("ilish"), map[string]any{"price_per_kg_paise": 170000}))
	a.addItem(beta, a.listing("bhetki"))

	// Sells ilish, but too far away to deliver to Gariahat.
	gamma, _ := a.openShop("Gamma", saltLake, 1000)
	a.addItem(gamma, a.listing("ilish"))

	// Delivers here, but is closed on Tuesdays.
	delta, _ := a.shop("Delta", north(500), 3000)
	a.patchProfile(delta, map[string]any{"hours": []map[string]any{day(3, "06:00", "13:00")}, "accepting_orders": true})
	a.addItem(delta, a.listing("ilish"))

	// Lists ilish, but has none today.
	epsilon, _ := a.openShop("Epsilon", north(200), 3000)
	a.addItem(epsilon, with(a.listing("ilish"), map[string]any{"stock_grams": 0}))

	t.Run("on sale, from stores that deliver here, open and near first", func(t *testing.T) {
		page := a.search("hilsha", gariahat, "")
		if got := offers(page.Items); got != "ilish@Alpha, ilish@Beta, ilish@Delta" {
			t.Fatalf("offers = %q", got)
		}
		first := page.Items[0]
		if first.Item.PricePerKgPaise != 180000 || !first.Item.Available || len(first.Item.Cuts) != 2 ||
			first.Shop.Slug != "alpha" || *first.Shop.DistanceM != 0 || !first.Shop.OpenNow {
			t.Errorf("first offer = %+v", first)
		}
		if closed := page.Items[2].Shop; closed.OpenNow || closed.NextOpenAt == nil || *closed.DistanceM != 500 {
			t.Errorf("Delta = %+v, want closed with a reopening time", closed)
		}
	})

	t.Run("in Bengali", func(t *testing.T) {
		if got := offers(a.search("ইলিশ", gariahat, "").Items); got != "ilish@Alpha, ilish@Beta, ilish@Delta" {
			t.Fatalf("offers = %q", got)
		}
	})

	t.Run("somewhere else, other stores", func(t *testing.T) {
		if got := offers(a.search("ilish", saltLake, "").Items); got != "ilish@Gamma" {
			t.Fatalf("offers = %q, want only Gamma", got)
		}
	})

	t.Run("the better match outranks the nearer store", func(t *testing.T) {
		// "bhetki" is bhetki's own name and only part of an alias of bhola.
		// Bhetki is a kilometre away at Beta; bhola is right here at Alpha.
		if got := offers(a.search("bhetki", gariahat, "").Items); got != "bhetki@Beta, bhola@Alpha" {
			t.Fatalf("offers = %q", got)
		}
	})

	t.Run("hidden items are not found", func(t *testing.T) {
		if got := offers(a.search("pabda", gariahat, "").Items); got != "" {
			t.Fatalf("offers = %q, want none", got)
		}
	})

	t.Run("a fish nobody nearby sells, and a word that is no fish", func(t *testing.T) {
		for _, q := range []string{"golda chingri", "bicycle"} {
			page := a.search(q, gariahat, "")
			if page.Items == nil || len(page.Items) != 0 || page.NextCursor != nil {
				t.Errorf("%q: %+v, want an empty page", q, page)
			}
		}
	})

	t.Run("paging", func(t *testing.T) {
		var seen []string
		cursor := ""
		for range 5 {
			page := a.search("hilsha", gariahat, "&limit=1"+cursor)
			seen = append(seen, offers(page.Items))
			if page.NextCursor == nil {
				break
			}
			cursor = "&cursor=" + *page.NextCursor
		}
		if got := strings.Join(seen, " | "); got != "ilish@Alpha | ilish@Beta | ilish@Delta" {
			t.Fatalf("pages = %q", got)
		}
	})

	t.Run("a one-letter query is refused", func(t *testing.T) {
		for _, q := range []string{"", "h", " h "} {
			res := a.call(http.MethodGet, "/v1/search?q="+url.QueryEscape(q)+"&"+at(gariahat), "", nil)
			if res.status != http.StatusBadRequest || res.errorBody(t).Code != "query_too_short" {
				t.Errorf("q=%q: %d %s", q, res.status, res.raw)
			}
		}
	})

	// What is typed never becomes a key in the shared cache: a search reads
	// what browsing keeps, the stores near the place and what each has on
	// sale, whatever the words were.
	t.Run("no search adds an entry of its own to the cache", func(t *testing.T) {
		a.clearStorefrontCache()
		a.search("ilish", gariahat, "")
		after := a.cacheKeys("*")
		if len(after) == 0 {
			t.Fatal("the first search cached nothing")
		}
		queries := []string{"ILISH", "  Ilish  ", "rohu", "chingri", "no such fish", "zzzz", "ilis", "hils"}
		for _, q := range queries {
			a.search(q, gariahat, "")
		}
		if keys := a.cacheKeys("*"); len(keys) != len(after) {
			t.Fatalf("after %d more searches in one place the cache holds %v, want what the first left: %v", len(queries), keys, after)
		}
		for _, key := range after {
			for _, q := range append(queries, "ilish") {
				if strings.Contains(strings.ToLower(key), strings.ToLower(strings.TrimSpace(q))) {
					t.Fatalf("cache key %q holds what was typed (%q)", key, q)
				}
			}
		}
	})

	// Requests for one place share one slice of what is on sale there. A
	// search narrows it for itself and must leave it as it found it.
	t.Run("searching within a category leaves the shared entry whole", func(t *testing.T) {
		a.clearStorefrontCache()
		whole := offers(a.search("ilish", gariahat, "").Items)
		var wg sync.WaitGroup
		for range 20 {
			wg.Add(3)
			go func() { defer wg.Done(); a.search("ilish", gariahat, "&category=sea") }()
			go func() { defer wg.Done(); a.search("bhetki", gariahat, "&category=sea") }()
			go func() { defer wg.Done(); a.search("rohu", gariahat, "") }()
		}
		wg.Wait()
		if got := offers(a.search("ilish", gariahat, "").Items); got != whole || whole == "" {
			t.Fatalf("after narrowed searches, ilish finds %q; before them it found %q", got, whole)
		}
	})

	t.Run("nothing private is published", func(t *testing.T) {
		res := a.call(http.MethodGet, "/v1/search?q=ilish&"+at(gariahat), "", nil)
		for _, secret := range []string{"sku", "wholesale", "phone", "email", "commission", "owner", "stock_grams", "vendor_id"} {
			if strings.Contains(string(res.raw), secret) {
				t.Errorf("search results contain %q:\n%s", secret, res.raw)
			}
		}
	})
}

// Leaving q out of a search is browsing: everything on sale from the stores
// that deliver to the point.
func TestBrowse(t *testing.T) {
	a := newApp(t)
	a.now = tuesdayMorning

	alpha, _ := a.openShop("Alpha", gariahat, 3000)
	a.addItem(alpha, a.listing("rohu"))
	a.addItem(alpha, a.listing("ilish"))
	a.addItem(alpha, a.listing("tiger-prawn"))
	a.addItem(alpha, with(a.listing("pabda"), map[string]any{"status": "hidden"}))
	a.addItem(alpha, with(a.listing("katla"), map[string]any{"stock_grams": 0}))

	beta, _ := a.openShop("Beta", north(1000), 3000)
	a.addItem(beta, a.listing("ilish"))
	a.addItem(beta, a.listing("bhetki"))

	// Too far away to deliver to Gariahat.
	gamma, _ := a.openShop("Gamma", saltLake, 1000)
	a.addItem(gamma, a.listing("crab"))

	// Delivers here, but is closed on Tuesdays.
	delta, _ := a.shop("Delta", north(500), 3000)
	a.patchProfile(delta, map[string]any{"hours": []map[string]any{day(3, "06:00", "13:00")}, "accepting_orders": true})
	a.addItem(delta, a.listing("ilish"))

	browse := func(p geo.Point, extra string) httpx.Page[storefront.OfferResponse] {
		t.Helper()
		res := a.call(http.MethodGet, "/v1/search?"+at(p)+extra, "", nil)
		if res.status != http.StatusOK {
			t.Fatalf("browse %q: %d %s", extra, res.status, res.raw)
		}
		var page httpx.Page[storefront.OfferResponse]
		res.into(t, &page)
		return page
	}

	t.Run("everything on sale here, by fish, then open and near first", func(t *testing.T) {
		got := offers(browse(gariahat, "").Items)
		want := "bhetki@Beta, ilish@Alpha, ilish@Beta, ilish@Delta, rohu@Alpha, tiger-prawn@Alpha"
		if got != want {
			t.Fatalf("offers = %q\n   want %q", got, want)
		}
	})

	t.Run("one category", func(t *testing.T) {
		for category, want := range map[string]string{
			"freshwater": "ilish@Alpha, ilish@Beta, ilish@Delta, rohu@Alpha",
			"sea":        "bhetki@Beta",
			"prawn":      "tiger-prawn@Alpha",
			"crab":       "",
		} {
			page := browse(gariahat, "&category="+category)
			if got := offers(page.Items); got != want {
				t.Errorf("%s: offers = %q, want %q", category, got, want)
			}
			if page.Items == nil {
				t.Errorf("%s: items is null, want an empty list", category)
			}
		}
	})

	t.Run("somewhere else, other stores", func(t *testing.T) {
		if got := offers(browse(saltLake, "").Items); got != "crab@Gamma" {
			t.Fatalf("offers = %q, want only Gamma's", got)
		}
	})

	t.Run("a search can be kept to one category too", func(t *testing.T) {
		// "bhetki" finds bhetki and, through an alias, bhola; both are sea fish.
		if got := offers(a.search("bhetki", gariahat, "&category=sea").Items); got != "bhetki@Beta" {
			t.Errorf("sea: offers = %q", got)
		}
		if got := offers(a.search("bhetki", gariahat, "&category=prawn").Items); got != "" {
			t.Errorf("prawn: offers = %q, want none", got)
		}
	})

	t.Run("a category that is not one", func(t *testing.T) {
		for _, path := range []string{"/v1/search?category=shark&", "/v1/search?q=ilish&category=shark&"} {
			res := a.call(http.MethodGet, path+at(gariahat), "", nil)
			if res.status != http.StatusBadRequest || res.errorBody(t).Code != "invalid_category" {
				t.Errorf("%s: %d %s", path, res.status, res.raw)
			}
		}
	})

	t.Run("paging", func(t *testing.T) {
		var seen []string
		cursor := ""
		for range 8 {
			page := browse(gariahat, "&limit=2"+cursor)
			seen = append(seen, offers(page.Items))
			if page.NextCursor == nil {
				break
			}
			cursor = "&cursor=" + *page.NextCursor
		}
		if got := strings.Join(seen, " | "); got != "bhetki@Beta, ilish@Alpha | ilish@Beta, ilish@Delta | rohu@Alpha, tiger-prawn@Alpha" {
			t.Fatalf("pages = %q", got)
		}
	})

	// What a store has on sale is kept once, whatever is asked of it: a
	// category is picked out of that list, not cached beside it.
	t.Run("a category is picked out of what is already kept", func(t *testing.T) {
		a.clearStorefrontCache()
		browse(gariahat, "")
		everything := a.cacheKeys("*")
		browse(gariahat, "&category=sea")
		browse(gariahat, "&category=sea&limit=1")
		if keys := a.cacheKeys("*"); len(keys) != len(everything) {
			t.Fatalf("cache keys after browsing a category = %v, want the same as before: %v", keys, everything)
		}
	})

	t.Run("nothing private is published", func(t *testing.T) {
		res := a.call(http.MethodGet, "/v1/search?"+at(gariahat), "", nil)
		for _, secret := range []string{"sku", "wholesale", "phone", "email", "commission", "owner", "stock_grams", "vendor_id"} {
			if strings.Contains(string(res.raw), secret) {
				t.Errorf("browse results contain %q:\n%s", secret, res.raw)
			}
		}
	})

	// Last, because it changes the catalogue for anything that follows.
	t.Run("a fish the catalogue has retired is not listed", func(t *testing.T) {
		if _, err := a.pool.Exec(context.Background(), "UPDATE fish SET is_active = false WHERE slug = 'rohu'"); err != nil {
			t.Fatal(err)
		}
		a.clearStorefrontCache()
		if got := offers(browse(gariahat, "&category=freshwater").Items); got != "ilish@Alpha, ilish@Beta, ilish@Delta" {
			t.Fatalf("offers = %q, want no rohu", got)
		}
	})
}

// A customer narrows and reorders what is on sale: by water, cut, price and
// the store's rating, cheapest or dearest first.
func TestArrangingWhatIsOnSale(t *testing.T) {
	a := newApp(t)
	a.now = tuesdayMorning
	at := at(gariahat)

	priced := func(slug string, paise int) map[string]any {
		return with(a.listing(slug), map[string]any{"price_per_kg_paise": paise})
	}
	alpha, _ := a.openShop("Alpha", gariahat, 3000)
	a.addItem(alpha, priced("rohu", 32000))
	a.addItem(alpha, priced("ilish", 180000))
	a.addItem(alpha, with(priced("tiger-prawn", 95000), map[string]any{"cuts": []map[string]any{{"code": "cleaned"}}}))
	a.addItem(alpha, priced("koi", 55000))
	beta, _ := a.openShop("Beta", north(1000), 3000)
	a.addItem(beta, priced("ilish", 170000))
	a.addItem(beta, priced("bhetki", 85000))
	// Only Beta has been reviewed.
	if _, err := a.pool.Exec(context.Background(), `UPDATE vendors SET rating_avg = 4.6, rating_count = 12 WHERE slug = 'beta'`); err != nil {
		t.Fatal(err)
	}
	a.clearStorefrontCache()

	list := func(extra string) httpx.Page[storefront.OfferResponse] {
		t.Helper()
		res := a.call(http.MethodGet, "/v1/search?"+at+extra, "", nil)
		if res.status != http.StatusOK {
			t.Fatalf("%q: %d %s", extra, res.status, res.raw)
		}
		var page httpx.Page[storefront.OfferResponse]
		res.into(t, &page)
		return page
	}

	t.Run("in the order asked for", func(t *testing.T) {
		for sort, want := range map[string]string{
			"":           "bhetki@Beta, ilish@Alpha, ilish@Beta, koi@Alpha, rohu@Alpha, tiger-prawn@Alpha",
			"relevance":  "bhetki@Beta, ilish@Alpha, ilish@Beta, koi@Alpha, rohu@Alpha, tiger-prawn@Alpha",
			"price_asc":  "rohu@Alpha, koi@Alpha, bhetki@Beta, tiger-prawn@Alpha, ilish@Beta, ilish@Alpha",
			"price_desc": "ilish@Alpha, ilish@Beta, tiger-prawn@Alpha, bhetki@Beta, koi@Alpha, rohu@Alpha",
			// Beta's, the only rated store's, then the rest in the usual order.
			"rating": "bhetki@Beta, ilish@Beta, ilish@Alpha, koi@Alpha, rohu@Alpha, tiger-prawn@Alpha",
			// Alpha is on the spot, Beta a kilometre off.
			"distance": "ilish@Alpha, koi@Alpha, rohu@Alpha, tiger-prawn@Alpha, bhetki@Beta, ilish@Beta",
		} {
			if got := offers(list("&sort=" + sort).Items); got != want {
				t.Errorf("sort=%s:\n   got %q\n  want %q", sort, got, want)
			}
		}
	})

	t.Run("narrowed", func(t *testing.T) {
		for extra, want := range map[string]string{
			"&habitat=pond":    "koi@Alpha, rohu@Alpha",
			"&habitat=river":   "ilish@Alpha, ilish@Beta",
			"&habitat=estuary": "bhetki@Beta, tiger-prawn@Alpha",
			"&habitat=sea":     "",
			"&min_price_paise=85000&max_price_paise=95000":      "bhetki@Beta, tiger-prawn@Alpha",
			"&max_price_paise=55000":                            "koi@Alpha, rohu@Alpha",
			"&min_price_paise=170001":                           "ilish@Alpha",
			"&cut=cleaned":                                      "tiger-prawn@Alpha",
			"&cut=bengali_cut&habitat=river":                    "ilish@Alpha, ilish@Beta",
			"&cut=fillet":                                       "",
			"&min_rating=4.5":                                   "bhetki@Beta, ilish@Beta",
			"&min_rating=4.7":                                   "",
			"&category=freshwater&habitat=river&sort=price_asc": "ilish@Beta, ilish@Alpha",
			"&q=ilish&sort=price_desc&min_rating=4":             "ilish@Beta",
		} {
			if got := offers(list(extra).Items); got != want {
				t.Errorf("%s:\n   got %q\n  want %q", extra, got, want)
			}
		}
	})

	t.Run("every fish says which water it is from", func(t *testing.T) {
		for _, o := range list("&habitat=estuary").Items {
			if o.Item.Fish.Habitat != "estuary" {
				t.Errorf("%s: habitat %q", o.Item.Fish.Slug, o.Item.Fish.Habitat)
			}
		}
	})

	t.Run("an arrangement pages in its own order", func(t *testing.T) {
		var seen []string
		cursor := ""
		for range 6 {
			page := list("&sort=price_desc&limit=2" + cursor)
			seen = append(seen, offers(page.Items))
			if page.NextCursor == nil {
				break
			}
			cursor = "&cursor=" + *page.NextCursor
		}
		if got := strings.Join(seen, " | "); got != "ilish@Alpha, ilish@Beta | tiger-prawn@Alpha, bhetki@Beta | koi@Alpha, rohu@Alpha" {
			t.Fatalf("pages = %q", got)
		}
	})

	t.Run("a cursor is only good for the order it came from", func(t *testing.T) {
		cursor := *list("&sort=price_asc&limit=2").NextCursor
		for _, other := range []string{"", "&sort=price_desc", "&sort=rating"} {
			res := a.call(http.MethodGet, "/v1/search?"+at+other+"&limit=2&cursor="+cursor, "", nil)
			if res.status != http.StatusBadRequest || res.errorBody(t).Code != "invalid_page" {
				t.Errorf("%q with a price_asc cursor: %d %s", other, res.status, res.raw)
			}
		}
		plain := *list("&limit=2").NextCursor
		res := a.call(http.MethodGet, "/v1/search?"+at+"&sort=price_asc&limit=2&cursor="+plain, "", nil)
		if res.status != http.StatusBadRequest || res.errorBody(t).Code != "invalid_page" {
			t.Errorf("price_asc with a plain cursor: %d %s", res.status, res.raw)
		}
	})

	t.Run("what is not a narrowing is refused", func(t *testing.T) {
		for extra, code := range map[string]string{
			"&habitat=lake":         "invalid_habitat",
			"&cut=diced":            "invalid_cut",
			"&min_price_paise=-1":   "invalid_price",
			"&max_price_paise=12.5": "invalid_price",
			"&min_price_paise=90000&max_price_paise=100": "invalid_price",
			"&max_price_paise=99999999999":               "invalid_price",
			"&min_rating=0":                              "invalid_rating",
			"&min_rating=6":                              "invalid_rating",
			"&min_rating=NaN":                            "invalid_rating",
			"&sort=cheapest":                             "invalid_sort",
		} {
			res := a.call(http.MethodGet, "/v1/search?"+at+extra, "", nil)
			if res.status != http.StatusBadRequest || res.errorBody(t).Code != code {
				t.Errorf("%s: %d %s, want 400 %s", extra, res.status, res.raw, code)
			}
		}
	})

	t.Run("narrowing shares the cache with the plain list", func(t *testing.T) {
		a.clearStorefrontCache()
		list("")
		plain := a.cacheKeys("*")
		list("&sort=price_asc&habitat=river&min_rating=4")
		list("&cut=whole&max_price_paise=90000")
		if keys := a.cacheKeys("*"); len(keys) != len(plain) {
			t.Fatalf("cache keys after narrowing = %v, want the plain list's: %v", keys, plain)
		}
	})
}

// Search results are cached for a whole cell too, and must be narrowed to the
// stores that deliver to the exact point just as the store list is.
func TestSearchIsExactWithinOneCacheCell(t *testing.T) {
	a := newApp(t)
	a.now = tuesdayMorning
	stall, _ := a.openShop("Corner Stall", gariahat, 500)
	a.addItem(stall, a.listing("ilish"))
	// A second seller that does reach the far corner, so that there the answer
	// is "one of the two", not simply "nothing".
	wide, _ := a.openShop("Wide", north(100), 3000)
	a.addItem(wide, a.listing("ilish"))
	far := farCornerOfCell(t, gariahat, 500)

	if got := offers(a.search("ilish", gariahat, "").Items); got != "ilish@Corner Stall, ilish@Wide" {
		t.Fatalf("at the stall's door: %q", got)
	}
	// Same cell, same cached stores and lists, but the stall does not deliver this far.
	if got := offers(a.search("ilish", far, "").Items); got != "ilish@Wide" {
		t.Fatalf("%.0f m from a stall that delivers 500 m: got %q, want only Wide", geo.DistanceMeters(gariahat, far), got)
	}
	if keys := a.cacheKeys("*cell:*"); len(keys) != 1 {
		t.Fatalf("cell keys = %v, want the two requests to have shared the cell's one entry", keys)
	}
	if keys := a.cacheKeys("*onsale:*"); len(keys) != 2 {
		t.Fatalf("on-sale keys = %v, want one list for each of the two stores", keys)
	}
}

// A distance the API reports must be the distance the database measures.
func TestReportedDistanceMatchesPostGIS(t *testing.T) {
	a := newApp(t)
	a.now = tuesdayMorning
	_, store := a.openShop("Measured", gariahat, 15000)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, p := range []geo.Point{north(1), north(499.6), {Lat: 22.5701, Lng: 88.4012}, saltLake} {
		var want float64
		if err := a.pool.QueryRow(ctx, `SELECT ST_Distance(location, $1::geography, false) FROM vendors WHERE id = $2`, p, store.ID).Scan(&want); err != nil {
			t.Fatal(err)
		}
		page := a.nearby(p, "")
		if len(page.Items) != 1 || *page.Items[0].DistanceM != int(math.Round(want)) {
			t.Errorf("at %+v: API says %v m, PostGIS says %.3f m", p, page.Items[0].DistanceM, want)
		}
	}
}
