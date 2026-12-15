package main

import (
	"context"
	"net/http"
	"testing"
	"time"

	"go.uber.org/zap"

	"maach/services/api/internal/platform/config"
	"maach/services/api/internal/platform/dbtest"
)

func TestSeedDemoCommand(t *testing.T) {
	a := newApp(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cfg := config.Config{Env: config.EnvDevelopment, DatabaseURL: a.pool.Config().ConnString()}
	phone := dbtest.RandomPhone(t)

	for _, args := range [][]string{nil, {"9830012345"}, {phone, "extra"}} {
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
