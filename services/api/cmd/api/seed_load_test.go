package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"go.uber.org/zap"

	"maach/services/api/internal/platform/config"
	"maach/services/api/internal/platform/dbtest"
)

// The load fixture is only worth having if the API under test takes it for
// the real thing: its tokens open the doors they say they do, its customers
// can be delivered to by their shop, and what its shops list can be bought.
func TestSeedLoadCommand(t *testing.T) {
	a := newApp(t)
	// The clock the stores open by is the test's; the fixture's shops are
	// open all day, so any time will do.
	a.now = tuesdayMorning
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cfg := config.Config{
		Env: config.EnvDevelopment, DatabaseURL: a.pool.Config().ConnString(), DatabasePooling: dbtest.Pooling(),
		AuthSecret: testSecret,
	}
	out := filepath.Join(t.TempDir(), "fixture.json")
	args := []string{"-shops", "3", "-customers", "7", "-out", out}

	production := cfg
	production.Env = config.EnvProduction
	if err := seedLoad(ctx, production, zap.NewNop(), args); err == nil {
		t.Fatal("seed-load ran in production")
	}
	unsigned := cfg
	unsigned.AuthSecret = ""
	for name, run := range map[string]func() error{
		"no file to write to":  func() error { return seedLoad(ctx, cfg, zap.NewNop(), []string{"-shops", "3"}) },
		"no shops":             func() error { return seedLoad(ctx, cfg, zap.NewNop(), []string{"-shops", "0", "-out", out}) },
		"nothing to sign with": func() error { return seedLoad(ctx, unsigned, zap.NewNop(), args) },
	} {
		if err := run(); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
	var stores int
	if err := a.pool.QueryRow(ctx, `SELECT count(*) FROM vendors`).Scan(&stores); err != nil || stores != 0 {
		t.Fatalf("refused runs left %d stores behind (%v)", stores, err)
	}

	read := func() loadFixture {
		t.Helper()
		raw, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		var f loadFixture
		if err := json.Unmarshal(raw, &f); err != nil {
			t.Fatal(err)
		}
		return f
	}

	// Twice: the second run finds every shop and customer and adds nothing,
	// and describes the same city.
	if err := seedLoad(ctx, cfg, zap.NewNop(), args); err != nil {
		t.Fatal(err)
	}
	first := read()
	if err := seedLoad(ctx, cfg, zap.NewNop(), args); err != nil {
		t.Fatalf("second run: %v", err)
	}
	fixture := read()
	var users, addresses, listings int
	if err := a.pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM vendors), (SELECT count(*) FROM users), (SELECT count(*) FROM addresses), (SELECT count(*) FROM vendor_items)`).
		Scan(&stores, &users, &addresses, &listings); err != nil {
		t.Fatal(err)
	}
	if stores != 3 || users != 3+7 || addresses != 7 || listings != 3*loadListingsPerShop {
		t.Fatalf("after two runs: %d stores, %d users, %d addresses, %d listings", stores, users, addresses, listings)
	}
	if len(fixture.Shops) != 3 || len(fixture.Customers) != 7 {
		t.Fatalf("fixture has %d shops and %d customers", len(fixture.Shops), len(fixture.Customers))
	}
	for i, shop := range fixture.Shops {
		if shop.ID != first.Shops[i].ID || shop.Lat != first.Shops[i].Lat || len(shop.Items) != loadListingsPerShop {
			t.Fatalf("shop %d changed between runs, or lists %d fish: %+v", i, len(shop.Items), shop)
		}
	}
	for i, customer := range fixture.Customers {
		if customer.AddressID != first.Customers[i].AddressID {
			t.Fatalf("customer %d was given a second address", i)
		}
	}

	// A token for a shop's owner opens that shop and no other.
	for i, shop := range fixture.Shops {
		store := a.profile(shop.OwnerToken)
		if store.ID != shop.ID || store.Status != "approved" || !store.AcceptingOrders {
			t.Fatalf("shop %d's owner sees %+v", i, store.Response)
		}
	}

	// Every customer is within reach of their shop, and can buy from it.
	for i, customer := range fixture.Customers {
		shop := fixture.Shops[customer.Shop]
		near := a.call(http.MethodGet, fmt.Sprintf("/v1/vendors?lat=%f&lng=%f&limit=50", customer.Lat, customer.Lng), "", nil)
		if near.status != http.StatusOK {
			t.Fatalf("customer %d, nearby: %d %s", i, near.status, near.raw)
		}
		var listed struct {
			Items []struct {
				Slug    string `json:"slug"`
				OpenNow bool   `json:"open_now"`
			} `json:"items"`
		}
		if err := json.Unmarshal(near.raw, &listed); err != nil {
			t.Fatal(err)
		}
		reached := false
		for _, s := range listed.Items {
			reached = reached || (s.Slug == shop.Slug && s.OpenNow)
		}
		if !reached {
			t.Fatalf("customer %d is not offered their own shop %s, open: %s", i, shop.Slug, near.raw)
		}

		item := shop.Items[i%len(shop.Items)]
		order := a.callWith(http.MethodPost, "/v1/orders", customer.Token, map[string]any{
			"vendor_id": shop.ID, "address_id": customer.AddressID, "payment_method": "cod",
			"items": []map[string]any{{"vendor_item_id": item.ID, "cut_code": item.Cuts[len(item.Cuts)-1], "quantity_grams": 1000}},
		}, map[string]string{"Idempotency-Key": fmt.Sprintf("seed-load-test-%d", i)})
		if order.status != http.StatusCreated {
			t.Fatalf("customer %d could not order %s from %s: %d %s", i, item.Fish, shop.Slug, order.status, order.raw)
		}
	}

	t.Run("the file can be read by its owner alone", func(t *testing.T) {
		info, err := os.Stat(out)
		if err != nil {
			t.Fatal(err)
		}
		if mode := info.Mode().Perm(); mode != 0o600 {
			t.Fatalf("fixture file mode = %o, want 600: it holds bearer tokens", mode)
		}
	})
}
