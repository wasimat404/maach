package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"

	"maach/services/api/internal/auth"
	"maach/services/api/internal/catalog"
	"maach/services/api/internal/dbgen"
	"maach/services/api/internal/geo"
	"maach/services/api/internal/inventory"
	"maach/services/api/internal/platform/config"
	"maach/services/api/internal/platform/db"
	"maach/services/api/internal/vendors"
)

// demoListing is one line of the demo store's inventory.
type demoListing struct {
	fish        string // catalogue slug
	rupeesPerKg int32
	stockKg     int32
	cuts        []inventory.Cut
}

func cut(code string, surchargeRupees int32) inventory.Cut {
	return inventory.Cut{Code: code, SurchargePerKgPaise: surchargeRupees * 100}
}

// demoListings is a believable morning at a Gariahat stall: the everyday
// carps cheap and plentiful, ilish and the prawns dear and scarce.
var demoListings = []demoListing{
	{"rohu", 320, 25, []inventory.Cut{cut(catalog.CutWhole, 0), cut(catalog.CutBengali, 20), cut(catalog.CutCurry, 20)}},
	{"katla", 380, 20, []inventory.Cut{cut(catalog.CutWhole, 0), cut(catalog.CutBengali, 20), cut(catalog.CutCurry, 20)}},
	{"ilish", 1800, 6, []inventory.Cut{cut(catalog.CutWhole, 0), cut(catalog.CutBengali, 50)}},
	{"pabda", 650, 8, []inventory.Cut{cut(catalog.CutWhole, 0), cut(catalog.CutCleaned, 30)}},
	{"tangra", 700, 5, []inventory.Cut{cut(catalog.CutWhole, 0), cut(catalog.CutCleaned, 30)}},
	{"parshe", 480, 7, []inventory.Cut{cut(catalog.CutWhole, 0), cut(catalog.CutCleaned, 30)}},
	{"koi", 550, 4, []inventory.Cut{cut(catalog.CutWhole, 0), cut(catalog.CutCleaned, 30)}},
	{"bhetki", 850, 12, []inventory.Cut{cut(catalog.CutWhole, 0), cut(catalog.CutSteaks, 60), cut(catalog.CutFillet, 150)}},
	{"pomfret", 900, 6, []inventory.Cut{cut(catalog.CutWhole, 0), cut(catalog.CutCleaned, 40)}},
	{"tiger-prawn", 950, 5, []inventory.Cut{cut(catalog.CutWhole, 0), cut(catalog.CutCleaned, 80)}},
	{"golda-chingri", 1200, 4, []inventory.Cut{cut(catalog.CutWhole, 0), cut(catalog.CutCleaned, 80)}},
	{"crab", 600, 6, []inventory.Cut{cut(catalog.CutWhole, 0), cut(catalog.CutCleaned, 40)}},
}

// seedDemo gives a development database something to look at: one approved
// store in Gariahat Market, open every day, with a dozen fish on sale. Its
// owner signs in with the phone number given.
//
// It goes through the same services the API uses, so the demo data obeys every
// rule real data does, and each step tolerates having been done already: the
// command can be run again after a failure, or after `make up`, without harm.
func seedDemo(ctx context.Context, cfg config.Config, log *zap.Logger, args []string) error {
	if cfg.Env == config.EnvProduction {
		return errors.New("seed-demo creates a demonstration store and does not run in production")
	}
	if len(args) != 1 || !adminPhone.MatchString(args[0]) {
		return errors.New("usage: api seed-demo +91XXXXXXXXXX (the demo store owner's phone)")
	}
	phone := args[0]

	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	store, err := demoStore(ctx, pool, phone)
	if err != nil {
		return err
	}

	listed, err := stockDemoStore(ctx, pool, store)
	if err != nil {
		return err
	}
	log.Info("demo store ready",
		zap.String("vendor_id", store.ID.String()),
		zap.String("slug", store.Slug),
		zap.Int("listings_added", listed),
	)
	return nil
}

// demoStore returns the demo store, registered, approved, open all week and
// accepting orders.
func demoStore(ctx context.Context, pool *pgxpool.Pool, ownerPhone string) (dbgen.Vendor, error) {
	queries := dbgen.New(pool)
	svc := vendors.NewService(pool)

	owner, err := queries.UpsertUserByPhone(ctx, dbgen.UpsertUserByPhoneParams{Phone: &ownerPhone, Role: auth.RoleVendor})
	if err != nil {
		return dbgen.Vendor{}, fmt.Errorf("seed-demo: owner: %w", err)
	}
	if owner.Role != auth.RoleVendor {
		return dbgen.Vendor{}, fmt.Errorf("seed-demo: %s belongs to a %s account; pick a number that is free or already a vendor", ownerPhone, owner.Role)
	}

	description := "Fresh river and sea fish every morning, cut the way you ask."
	store, err := svc.Register(ctx, owner.ID, vendors.Registration{
		Name:            "Gariahat Fish Centre",
		Description:     &description,
		Phone:           ownerPhone,
		Line1:           "Stall 14, Gariahat Market",
		City:            "Kolkata",
		Pincode:         "700019",
		Location:        geo.Point{Lat: 22.5177, Lng: 88.3653},
		DeliveryRadiusM: vendors.DefaultDeliveryRadiusM,
	})
	if errors.Is(err, vendors.ErrAlreadyRegistered) {
		store, err = svc.ByOwner(ctx, owner.ID)
	}
	if err != nil {
		return dbgen.Vendor{}, fmt.Errorf("seed-demo: store: %w", err)
	}

	if store.Status == vendors.StatusPendingReview {
		store, err = queries.SetVendorStatus(ctx, dbgen.SetVendorStatusParams{
			ID: store.ID, NewStatus: vendors.StatusApproved, AllowedFrom: []string{vendors.StatusPendingReview},
		})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return dbgen.Vendor{}, fmt.Errorf("seed-demo: approve: %w", err)
		}
	}
	if store.Status != vendors.StatusApproved {
		return dbgen.Vendor{}, fmt.Errorf("seed-demo: the store owned by %s is %s; it has to be approved by hand", ownerPhone, store.Status)
	}

	opens, closes := vendors.Clock(6*60), vendors.Clock(21*60)
	week := make([]vendors.Day, 0, 7)
	for d := time.Sunday; d <= time.Saturday; d++ {
		week = append(week, vendors.Day{Weekday: d, Opens: &opens, Closes: &closes})
	}
	accepting := true
	store, _, err = svc.UpdateSettings(ctx, store.ID, vendors.Settings{AcceptingOrders: &accepting, Hours: week})
	if err != nil {
		return dbgen.Vendor{}, fmt.Errorf("seed-demo: hours: %w", err)
	}
	return store, nil
}

// stockDemoStore adds the demo listings the store does not have yet and
// reports how many it added.
func stockDemoStore(ctx context.Context, pool *pgxpool.Pool, store dbgen.Vendor) (int, error) {
	cat := catalog.NewService(pool)
	inv := inventory.NewService(pool, cat)

	// The catalogue is small; one page holds all of it.
	fish, err := cat.Fish(ctx, catalog.FishFilter{Limit: 100})
	if err != nil {
		return 0, fmt.Errorf("seed-demo: %w", err)
	}
	bySlug := make(map[string]dbgen.Fish, len(fish))
	for _, f := range fish {
		bySlug[f.Slug] = f
	}

	added := 0
	for _, l := range demoListings {
		f, ok := bySlug[l.fish]
		if !ok {
			return added, fmt.Errorf("seed-demo: %q is not in the catalogue; has it been retired?", l.fish)
		}
		_, err := inv.Create(ctx, store.ID, inventory.NewItem{
			FishID:          f.ID,
			PricePerKgPaise: l.rupeesPerKg * 100,
			StockGrams:      l.stockKg * 1000,
			MinOrderGrams:   500,
			StepGrams:       250,
			Cuts:            l.cuts,
		})
		switch {
		case errors.Is(err, inventory.ErrAlreadyListed):
			continue
		case err != nil:
			return added, fmt.Errorf("seed-demo: list %s: %w", l.fish, err)
		}
		added++
	}
	return added, nil
}
