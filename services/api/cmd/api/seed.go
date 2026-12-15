package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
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

// demoListing is one line of a demo store's inventory.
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

// demoShop is one store of the demo neighbourhood.
type demoShop struct {
	name, description    string
	line1, city, pincode string
	at                   geo.Point
	radiusM              int32
	opens, closes        vendors.Clock
	closedOn             []time.Weekday
	onHoliday            bool
	// fish names the demoListings this store carries; empty means all of them.
	fish []string
	// pricePercent scales the demo prices, so the same fish costs a little
	// more in Salt Lake than at the wholesale market in Howrah.
	pricePercent int32
}

func clock(hour, minute int) vendors.Clock { return vendors.Clock(hour*60 + minute) }

// demoShops is enough of a city to exercise the storefront: stores whose
// circles overlap and stores that are alone in their area, a morning-only
// market, one closed on Sundays and one on holiday. The first is the store the
// developer signs in to; the rest are its neighbours.
var demoShops = []demoShop{
	{
		name: "Gariahat Fish Centre", description: "Fresh river and sea fish every morning, cut the way you ask.",
		line1: "Stall 14, Gariahat Market", city: "Kolkata", pincode: "700019",
		at: geo.Point{Lat: 22.5177, Lng: 88.3653}, radiusM: vendors.DefaultDeliveryRadiusM,
		opens: clock(6, 0), closes: clock(21, 0), pricePercent: 100,
	},
	{
		name: "Lake Market Machher Dokan", description: "A morning market stall. Come early for the best ilish.",
		line1: "Lake Market, Rashbehari Avenue", city: "Kolkata", pincode: "700029",
		at: geo.Point{Lat: 22.5167, Lng: 88.3476}, radiusM: 3000,
		opens: clock(6, 0), closes: clock(13, 0), pricePercent: 95,
		fish: []string{"rohu", "katla", "ilish", "pabda", "tangra", "parshe", "koi"},
	},
	{
		name: "Maniktala Fish Stall", description: "River fish from the Maniktala wholesale market.",
		line1: "Maniktala Market, APC Road", city: "Kolkata", pincode: "700006",
		at: geo.Point{Lat: 22.5850, Lng: 88.3755}, radiusM: 4000,
		opens: clock(6, 0), closes: clock(20, 0), pricePercent: 92,
		fish: []string{"rohu", "katla", "ilish", "bhetki", "golda-chingri", "tiger-prawn"},
	},
	{
		name: "CK Market Fresh Fish", description: "Sea fish, prawns and crab, cleaned and packed.",
		line1: "CK Market, Sector II", city: "Salt Lake", pincode: "700091",
		at: geo.Point{Lat: 22.5846, Lng: 88.4086}, radiusM: 4000,
		opens: clock(7, 0), closes: clock(21, 0), pricePercent: 108,
		fish: []string{"ilish", "bhetki", "pomfret", "tiger-prawn", "golda-chingri", "crab"},
	},
	{
		name: "Howrah Machher Aarat", description: "Wholesale prices on the everyday carps. Closed on Sundays.",
		line1: "Howrah Fish Market, Grand Foreshore Road", city: "Howrah", pincode: "711101",
		at: geo.Point{Lat: 22.5839, Lng: 88.3370}, radiusM: 6000,
		opens: clock(5, 0), closes: clock(12, 0), closedOn: []time.Weekday{time.Sunday}, pricePercent: 85,
		fish: []string{"rohu", "katla", "pabda", "tangra", "koi"},
	},
	{
		name: "New Town Fish Point", description: "Delivering across Action Area I, II and III.",
		line1: "DLF Galleria Market, Action Area I", city: "New Town", pincode: "700156",
		at: geo.Point{Lat: 22.5822, Lng: 88.4612}, radiusM: 5000,
		opens: clock(7, 0), closes: clock(21, 0), onHoliday: true, pricePercent: 110,
		fish: []string{"rohu", "katla", "ilish", "bhetki", "pomfret"},
	},
}

// seedDemo gives a development database something to look at: a handful of
// approved, stocked stores across the launch area. The first is in Gariahat
// Market and its owner signs in with the phone number given; the others
// belong to the numbers that follow it (…02 gives …03, …04 and so on).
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
	phones, err := consecutivePhones(args[0], len(demoShops))
	if err != nil {
		return err
	}

	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	for i, shop := range demoShops {
		store, err := demoStore(ctx, pool, phones[i], shop)
		if err != nil {
			return err
		}
		listed, err := stockDemoStore(ctx, pool, store, shop)
		if err != nil {
			return err
		}
		log.Info("demo store ready",
			zap.String("vendor_id", store.ID.String()),
			zap.String("slug", store.Slug),
			zap.Int("listings_added", listed),
		)
	}
	return nil
}

// consecutivePhones returns first and the n-1 mobile numbers after it.
func consecutivePhones(first string, n int) ([]string, error) {
	national, err := strconv.ParseInt(strings.TrimPrefix(first, "+91"), 10, 64)
	if err != nil {
		return nil, fmt.Errorf("seed-demo: %q is not a phone number", first)
	}
	phones := make([]string, n)
	for i := range phones {
		phones[i] = fmt.Sprintf("+91%010d", national+int64(i))
		if !adminPhone.MatchString(phones[i]) {
			return nil, fmt.Errorf("seed-demo: the %d demo stores need %d numbers in a row starting at %s; pick a lower one", n, n, first)
		}
	}
	return phones, nil
}

// demoStore returns one store of the demo neighbourhood: registered,
// approved, with its hours set and taking orders.
func demoStore(ctx context.Context, pool *pgxpool.Pool, ownerPhone string, shop demoShop) (dbgen.Vendor, error) {
	queries := dbgen.New(pool)
	svc := vendors.NewService(pool)

	owner, err := queries.UpsertUserByPhone(ctx, dbgen.UpsertUserByPhoneParams{Phone: &ownerPhone, Role: auth.RoleVendor})
	if err != nil {
		return dbgen.Vendor{}, fmt.Errorf("seed-demo: owner: %w", err)
	}
	if owner.Role != auth.RoleVendor {
		return dbgen.Vendor{}, fmt.Errorf("seed-demo: %s belongs to a %s account; pick a number that is free or already a vendor", ownerPhone, owner.Role)
	}

	store, err := svc.Register(ctx, owner.ID, vendors.Registration{
		Name:            shop.name,
		Description:     &shop.description,
		Phone:           ownerPhone,
		Line1:           shop.line1,
		City:            shop.city,
		Pincode:         shop.pincode,
		Location:        shop.at,
		DeliveryRadiusM: shop.radiusM,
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

	week := make([]vendors.Day, 0, 7)
	for d := time.Sunday; d <= time.Saturday; d++ {
		week = append(week, vendors.Day{Weekday: d, Opens: &shop.opens, Closes: &shop.closes, Closed: slices.Contains(shop.closedOn, d)})
	}
	accepting := true
	store, _, err = svc.UpdateSettings(ctx, store.ID, vendors.Settings{
		AcceptingOrders: &accepting, VacationMode: &shop.onHoliday, Hours: week,
	})
	if err != nil {
		return dbgen.Vendor{}, fmt.Errorf("seed-demo: hours: %w", err)
	}
	return store, nil
}

// stockDemoStore adds the listings the store should carry and does not have
// yet, and reports how many it added.
func stockDemoStore(ctx context.Context, pool *pgxpool.Pool, store dbgen.Vendor, shop demoShop) (int, error) {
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
		if len(shop.fish) > 0 && !slices.Contains(shop.fish, l.fish) {
			continue
		}
		f, ok := bySlug[l.fish]
		if !ok {
			return added, fmt.Errorf("seed-demo: %q is not in the catalogue; has it been retired?", l.fish)
		}
		_, err := inv.Create(ctx, store.ID, inventory.NewItem{
			FishID:          f.ID,
			PricePerKgPaise: l.rupeesPerKg * shop.pricePercent, // rupees x percent = paise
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
