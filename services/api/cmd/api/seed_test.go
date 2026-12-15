package main

import (
	"context"
	"net/http"
	"slices"
	"testing"
	"time"

	"go.uber.org/zap"

	"maach/services/api/internal/geo"
	"maach/services/api/internal/platform/config"
	"maach/services/api/internal/platform/dbtest"
	"maach/services/api/internal/storefront"
	"maach/services/api/internal/vendors"
)

func TestSeedDemoCommand(t *testing.T) {
	a := newApp(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cfg := config.Config{Env: config.EnvDevelopment, DatabaseURL: a.pool.Config().ConnString()}
	phone := dbtest.RandomPhone(t)

	// The last is a valid number, but the neighbours' numbers would run past
	// the end of the range.
	for _, args := range [][]string{nil, {"9830012345"}, {phone, "extra"}, {"+919999999998"}} {
		if err := seedDemo(ctx, cfg, zap.NewNop(), args); err == nil {
			t.Errorf("seed-demo %v: expected a usage error", args)
		}
	}

	production := cfg
	production.Env = config.EnvProduction
	if err := seedDemo(ctx, production, zap.NewNop(), []string{phone}); err == nil {
		t.Fatal("seed-demo ran in production")
	}
	var stores int
	if err := a.pool.QueryRow(ctx, `SELECT count(*) FROM vendors`).Scan(&stores); err != nil || stores != 0 {
		t.Fatalf("refused runs left %d stores behind (%v)", stores, err)
	}

	// Twice: the second run must find everything in place and add nothing.
	for run := 1; run <= 2; run++ {
		if err := seedDemo(ctx, cfg, zap.NewNop(), []string{phone}); err != nil {
			t.Fatalf("run %d: %v", run, err)
		}
	}

	// The owner signs in like any vendor and sees a store that is ready to sell.
	token := a.signIn(phone, "vendor")
	store := a.profile(token)
	if store.Status != "approved" || !store.AcceptingOrders || store.Slug != "gariahat-fish-centre" {
		t.Fatalf("demo store = %+v", store.Response)
	}
	for _, d := range store.Hours {
		if d.Closed || *d.Opens != "06:00" || *d.Closes != "21:00" {
			t.Errorf("weekday %d = %+v, want open 06:00 to 21:00", d.Weekday, d)
		}
	}

	items := a.items(token, "limit=100").Items
	if len(items) != len(demoListings) {
		t.Fatalf("%d listings after two runs, want %d", len(items), len(demoListings))
	}
	for _, it := range items {
		if it.Status != "in_stock" || it.StockGrams < it.MinOrderGrams || len(it.Cuts) < 2 || it.Cuts[0].Code != "whole" {
			t.Errorf("%s: %+v", it.Fish.Slug, it)
		}
	}

	t.Run("the neighbourhood is on the storefront", func(t *testing.T) {
		var approved int
		if err := a.pool.QueryRow(ctx, `SELECT count(*) FROM vendors WHERE status = 'approved'`).Scan(&approved); err != nil || approved != len(demoShops) {
			t.Fatalf("%d approved stores after two runs (%v), want %d", approved, err, len(demoShops))
		}

		a.now = tuesdayMorning
		if got := shopNames(a.nearby(gariahat, "").Items); got != "Gariahat Fish Centre, Lake Market Machher Dokan" {
			t.Fatalf("stores delivering to Gariahat = %q", got)
		}

		// The morning market is shut by the afternoon.
		a.now = time.Date(2026, time.December, 15, 15, 0, 0, 0, vendors.IST)
		afternoon := a.nearby(gariahat, "").Items
		if len(afternoon) != 2 || !afternoon[0].OpenNow || afternoon[1].Name != "Lake Market Machher Dokan" || afternoon[1].OpenNow {
			t.Fatalf("Tuesday 15:00 at Gariahat: %+v", afternoon)
		}

		// New Town's only store is on holiday; Howrah's is closed on Sundays
		// and says when it is back.
		newTown := a.nearby(geo.Point{Lat: 22.5822, Lng: 88.4612}, "").Items
		if len(newTown) != 1 || newTown[0].OpenNow || newTown[0].NextOpenAt != nil {
			t.Fatalf("New Town: %+v", newTown)
		}
		a.now = time.Date(2026, time.December, 13, 10, 0, 0, 0, vendors.IST) // a Sunday
		monday := time.Date(2026, time.December, 14, 5, 0, 0, 0, vendors.IST)
		howrah := a.nearby(geo.Point{Lat: 22.5839, Lng: 88.3370}, "&limit=100").Items
		i := slices.IndexFunc(howrah, func(s storefront.ShopResponse) bool { return s.Slug == "howrah-machher-aarat" })
		if i < 0 || howrah[i].OpenNow || howrah[i].NextOpenAt == nil || !howrah[i].NextOpenAt.Equal(monday) {
			t.Fatalf("Howrah on a Sunday: %+v", howrah)
		}

		// A neighbour carries its own selection at its own prices: rohu is
		// Rs 320 on the list and 85% of that at the wholesale market.
		page, res := a.shopPage("howrah-machher-aarat", "")
		if res.status != http.StatusOK || len(page.Items) != 5 {
			t.Fatalf("Howrah's page: %d with %d items", res.status, len(page.Items))
		}
		for _, item := range page.Items {
			if item.Fish.Slug == "rohu" && item.PricePerKgPaise != 27200 {
				t.Errorf("Howrah's rohu = %d paise, want 27200", item.PricePerKgPaise)
			}
		}
	})

	t.Run("a partly seeded store is completed, not duplicated", func(t *testing.T) {
		if res := a.call(http.MethodDelete, "/v1/vendor/items/"+items[0].ID.String(), token, nil); res.status != http.StatusNoContent {
			t.Fatalf("remove one listing: %d", res.status)
		}
		if err := seedDemo(ctx, cfg, zap.NewNop(), []string{phone}); err != nil {
			t.Fatal(err)
		}
		if n := len(a.items(token, "limit=100").Items); n != len(demoListings) {
			t.Fatalf("%d listings after topping up, want %d", n, len(demoListings))
		}
	})

	t.Run("it will not take over somebody else's account", func(t *testing.T) {
		customer := dbtest.RandomPhone(t)
		a.signIn(customer, "customer")
		if _, err := a.pool.Exec(ctx, `UPDATE users SET role = 'admin' WHERE phone = $1`, customer); err != nil {
			t.Fatal(err)
		}
		if err := seedDemo(ctx, cfg, zap.NewNop(), []string{customer}); err == nil {
			t.Fatal("seed-demo attached a store to an admin account")
		}
	})
}
