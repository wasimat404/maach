package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"
	"golang.org/x/sync/errgroup"

	"maach/services/api/internal/addresses"
	"maach/services/api/internal/auth"
	"maach/services/api/internal/catalog"
	"maach/services/api/internal/dbgen"
	"maach/services/api/internal/geo"
	"maach/services/api/internal/inventory"
	"maach/services/api/internal/platform/config"
	"maach/services/api/internal/platform/db"
	"maach/services/api/internal/vendors"
)

// The load fixture is a city made up for the load tests in /load: shops spread
// over central Kolkata, each with a stall's worth of fish, and customers who
// live within reach of one of them. It is written through the services the
// API itself uses, so a shop made here is approved, open and stocked by the
// same rules as a real one, and what the tests measure is the real read and
// order paths over a realistic amount of data.
//
// Everything about it is fixed by its two sizes: the same sizes give the same
// shops in the same places with the same fish. Running it again adds what is
// missing and leaves the rest alone.
const (
	// The fixture's phone numbers. Shop owners count up from the first and
	// customers from the second; both runs are far from the demo seed's
	// numbers and from each other.
	loadFirstOwner    = 6100000000
	loadFirstCustomer = 7100000000

	// Shops stand inside this box: the built-up middle of the launch area,
	// about 15 km by 14 km. A point anywhere in it is well inside geo.LaunchArea
	// even after a customer is placed a kilometre or two from their shop.
	loadMinLat, loadMaxLat = 22.48, 22.62
	loadMinLng, loadMaxLng = 88.30, 88.44

	// How many of the catalogue's fish one stall carries, and how much of each.
	// The stock is far more than a browsing test sells; the tests that are
	// about running out set a listing's stock themselves.
	loadListingsPerShop = 12
	loadStockGrams      = 500_000

	// How far from their shop a customer lives at most. Every shop delivers
	// at least twice as far.
	loadCustomerReachM = 1500

	// loadSeedWorkers is how many shops or customers are written at once.
	// It stays under the pool's size so the fixture cannot starve itself.
	loadSeedWorkers = 8
)

// loadFixture is what the command writes for the load tests to read: who can
// sign in as what, and what there is to buy.
type loadFixture struct {
	Customers []loadCustomer `json:"customers"`
	Shops     []loadShop     `json:"shops"`
}

type loadCustomer struct {
	Token     string    `json:"token"`
	AddressID uuid.UUID `json:"address_id"`
	Lat       float64   `json:"lat"`
	Lng       float64   `json:"lng"`
	// Shop is the index, in Shops, of the shop this customer lives near.
	Shop int `json:"shop"`
}

type loadShop struct {
	ID         uuid.UUID `json:"id"`
	Slug       string    `json:"slug"`
	OwnerToken string    `json:"owner_token"`
	Lat        float64   `json:"lat"`
	Lng        float64   `json:"lng"`
	// RadiusM is how far the shop delivers, in metres.
	RadiusM int32      `json:"radius_m"`
	Items   []loadItem `json:"items"`
}

type loadItem struct {
	ID   uuid.UUID `json:"id"`
	Fish string    `json:"fish"`
	Cuts []string  `json:"cuts"`
}

// seedLoad writes the load fixture into the database it is pointed at and the
// access tokens for it into a file.
//
// The tokens are signed with this process's AUTH_SECRET and outlive a normal
// one (twelve hours unless told otherwise), so a test can run for hours
// without ten thousand simulated phones each reading a code from a mail
// catcher first. That is also why the command does not run in production: a
// file of half-day tokens is a test's convenience and nothing else.
func seedLoad(ctx context.Context, cfg config.Config, log *zap.Logger, args []string) error {
	if cfg.Env == config.EnvProduction {
		return errors.New("seed-load fills a database with made-up shops and customers and does not run in production")
	}
	flags := flag.NewFlagSet("seed-load", flag.ContinueOnError)
	shops := flags.Int("shops", 300, "how many shops to make")
	customers := flags.Int("customers", 5000, "how many customers to make")
	ttl := flags.Duration("token-ttl", 12*time.Hour, "how long the access tokens in the file stay valid")
	out := flags.String("out", "", "the file to write the fixture to (required)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *out == "" || *shops < 1 || *customers < 1 || *ttl <= 0 {
		return errors.New("usage: api seed-load -out FILE [-shops N] [-customers N] [-token-ttl 12h]")
	}
	if cfg.AuthSecret == "" {
		return errors.New("seed-load signs access tokens: AUTH_SECRET must be the one the API under test runs with")
	}

	// A connection for each of the seed's workers, or they queue for four.
	seeding := toolPool(cfg)
	seeding.MaxConns = loadSeedWorkers
	pool, err := db.OpenWith(ctx, seeding)
	if err != nil {
		return err
	}
	defer pool.Close()

	tokens := auth.NewTokens(auth.DeriveKey(cfg.AuthSecret, "access-token"), *ttl)
	fixture := loadFixture{Customers: make([]loadCustomer, *customers), Shops: make([]loadShop, *shops)}

	fish, err := catalog.NewService(pool).Fish(ctx, catalog.FishFilter{Limit: 100})
	if err != nil {
		return fmt.Errorf("seed-load: %w", err)
	}
	if len(fish) < loadListingsPerShop {
		return fmt.Errorf("seed-load: the catalogue has %d fish and a stall carries %d; run the migrations first", len(fish), loadListingsPerShop)
	}

	started := time.Now()
	work, workCtx := errgroup.WithContext(ctx)
	work.SetLimit(loadSeedWorkers)
	for i := range fixture.Shops {
		work.Go(func() error {
			shop, err := loadStall(workCtx, pool, tokens, fish, i)
			fixture.Shops[i] = shop
			return err
		})
	}
	if err := work.Wait(); err != nil {
		return err
	}
	log.Info("load shops ready", zap.Int("shops", *shops), zap.Duration("took", time.Since(started)))

	started = time.Now()
	work, workCtx = errgroup.WithContext(ctx)
	work.SetLimit(loadSeedWorkers)
	for i := range fixture.Customers {
		work.Go(func() error {
			near := i % len(fixture.Shops)
			customer, err := loadResident(workCtx, pool, tokens, fixture.Shops[near], i)
			customer.Shop = near
			fixture.Customers[i] = customer
			return err
		})
	}
	if err := work.Wait(); err != nil {
		return err
	}
	log.Info("load customers ready", zap.Int("customers", *customers), zap.Duration("took", time.Since(started)))

	body, err := json.Marshal(fixture)
	if err != nil {
		return fmt.Errorf("seed-load: %w", err)
	}
	// The file holds bearer tokens; nobody but its owner needs to read it.
	if err := os.WriteFile(*out, body, 0o600); err != nil {
		return fmt.Errorf("seed-load: %w", err)
	}
	return nil
}

// loadDice returns the dice for the nth thing of a kind, so that the nth shop
// is the same shop on every run whatever order the workers get to it in.
func loadDice(kind, n int) *rand.Rand {
	return rand.New(rand.NewPCG(uint64(kind), uint64(n))) //nolint:gosec // a fixture's layout, not a secret
}

// loadStall makes the nth shop: registered, approved, open all day every day,
// and carrying a dozen fish.
func loadStall(ctx context.Context, pool *pgxpool.Pool, tokens *auth.Tokens, fish []dbgen.Fish, n int) (loadShop, error) {
	dice := loadDice(1, n)
	queries := dbgen.New(pool)
	svc := vendors.NewService(pool)

	phone := fmt.Sprintf("+91%010d", loadFirstOwner+n)
	owner, err := queries.UpsertUserByPhone(ctx, dbgen.UpsertUserByPhoneParams{Phone: &phone, Role: auth.RoleVendor})
	if err != nil {
		return loadShop{}, fmt.Errorf("seed-load: shop %d owner: %w", n, err)
	}

	at := geo.Point{
		Lat: loadMinLat + dice.Float64()*(loadMaxLat-loadMinLat),
		Lng: loadMinLng + dice.Float64()*(loadMaxLng-loadMinLng),
	}
	store, err := svc.Register(ctx, owner.ID, vendors.Registration{
		Name:            fmt.Sprintf("Load Test Stall %05d", n),
		Phone:           phone,
		Line1:           fmt.Sprintf("Stall %d, Load Test Market", n),
		City:            "Kolkata",
		Pincode:         "700019",
		Location:        at,
		DeliveryRadiusM: int32(3000 + dice.IntN(3)*1000), //nolint:gosec // 3, 4 or 5 km
	})
	if errors.Is(err, vendors.ErrAlreadyRegistered) {
		store, err = svc.ByOwner(ctx, owner.ID)
	}
	if err != nil {
		return loadShop{}, fmt.Errorf("seed-load: shop %d: %w", n, err)
	}
	if store.Status == vendors.StatusPendingReview {
		if _, err := queries.SetVendorStatus(ctx, dbgen.SetVendorStatusParams{
			ID: store.ID, NewStatus: vendors.StatusApproved, AllowedFrom: []string{vendors.StatusPendingReview},
		}); err != nil {
			return loadShop{}, fmt.Errorf("seed-load: approve shop %d: %w", n, err)
		}
	}

	// Open from midnight to a minute before it, every day: a load test should
	// measure the same thing at three in the morning as at six in the evening.
	opens, closes := vendors.Clock(0), vendors.Clock(24*60-1)
	week := make([]vendors.Day, 0, 7)
	for d := time.Sunday; d <= time.Saturday; d++ {
		week = append(week, vendors.Day{Weekday: d, Opens: &opens, Closes: &closes})
	}
	accepting, onHoliday := true, false
	if _, _, err := svc.UpdateSettings(ctx, store.ID, vendors.Settings{AcceptingOrders: &accepting, VacationMode: &onHoliday, Hours: week}); err != nil {
		return loadShop{}, fmt.Errorf("seed-load: shop %d hours: %w", n, err)
	}

	inv := inventory.NewService(pool, catalog.NewService(pool), time.Now)
	for _, pick := range dice.Perm(len(fish))[:loadListingsPerShop] {
		_, err := inv.Create(ctx, store.ID, inventory.NewItem{
			FishID:          fish[pick].ID,
			PricePerKgPaise: int32(200+dice.IntN(1400)) * 100, //nolint:gosec // Rs 200 to Rs 1,600 a kilogram
			StockGrams:      loadStockGrams,
			MinOrderGrams:   500,
			StepGrams:       250,
			Cuts: []inventory.Cut{
				{Code: catalog.CutWhole},
				{Code: catalog.CutCurry, SurchargePerKgPaise: 2000, AfterCutPercent: &inventory.Span{Min: 70, Max: 75}},
			},
		})
		if err != nil && !errors.Is(err, inventory.ErrAlreadyListed) {
			return loadShop{}, fmt.Errorf("seed-load: shop %d listing: %w", n, err)
		}
	}
	listed, err := inv.List(ctx, store.ID, inventory.ListFilter{Limit: 100})
	if err != nil {
		return loadShop{}, fmt.Errorf("seed-load: shop %d: %w", n, err)
	}

	token, _, err := tokens.IssueAccess(owner.ID, auth.RoleVendor, uuid.New())
	if err != nil {
		return loadShop{}, err
	}
	shop := loadShop{ID: store.ID, Slug: store.Slug, OwnerToken: token, Lat: store.Location.Lat, Lng: store.Location.Lng, RadiusM: store.DeliveryRadiusM}
	for _, item := range listed {
		cuts := make([]string, len(item.Cuts))
		for i, c := range item.Cuts {
			cuts[i] = c.Code
		}
		shop.Items = append(shop.Items, loadItem{ID: item.ID, Fish: item.Fish.Slug, Cuts: cuts})
	}
	return shop, nil
}

// loadResident makes the nth customer, with one address a walk from the shop
// they are given.
func loadResident(ctx context.Context, pool *pgxpool.Pool, tokens *auth.Tokens, shop loadShop, n int) (loadCustomer, error) {
	dice := loadDice(2, n)
	phone := fmt.Sprintf("+91%010d", loadFirstCustomer+n)
	user, err := dbgen.New(pool).UpsertUserByPhone(ctx, dbgen.UpsertUserByPhoneParams{Phone: &phone, Role: auth.RoleCustomer})
	if err != nil {
		return loadCustomer{}, fmt.Errorf("seed-load: customer %d: %w", n, err)
	}

	// A point up to loadCustomerReachM from the shop, in a random direction.
	// A degree of latitude is about 111 km; one of longitude is that times
	// the cosine of the latitude.
	metres, bearing := dice.Float64()*loadCustomerReachM, dice.Float64()*2*math.Pi
	home := geo.Point{
		Lat: shop.Lat + metres*math.Cos(bearing)/111_000,
		Lng: shop.Lng + metres*math.Sin(bearing)/(111_000*math.Cos(shop.Lat*math.Pi/180)),
	}

	svc := addresses.NewService(pool)
	saved, err := svc.List(ctx, user.ID)
	if err != nil {
		return loadCustomer{}, fmt.Errorf("seed-load: customer %d: %w", n, err)
	}
	var address dbgen.Address
	if len(saved) > 0 {
		address = saved[0]
	} else {
		address, err = svc.Create(ctx, user.ID, addresses.NewAddress{
			Label: "Home", Line1: fmt.Sprintf("%d Load Test Road", n+1), City: "Kolkata", Pincode: "700019", Location: home,
		})
		if err != nil {
			return loadCustomer{}, fmt.Errorf("seed-load: customer %d address: %w", n, err)
		}
	}

	token, _, err := tokens.IssueAccess(user.ID, auth.RoleCustomer, uuid.New())
	if err != nil {
		return loadCustomer{}, err
	}
	return loadCustomer{Token: token, AddressID: address.ID, Lat: address.Location.Lat, Lng: address.Location.Lng}, nil
}
