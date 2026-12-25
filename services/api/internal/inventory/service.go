package inventory

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"maach/services/api/internal/catalog"
	"maach/services/api/internal/dbgen"
	"maach/services/api/internal/i18n"
	"maach/services/api/internal/platform/httpx"
)

var (
	// ErrItemNotFound means the store has no live listing with the given id.
	// A listing that belongs to another store is reported the same way.
	ErrItemNotFound = errors.New("inventory: item not found")
	// ErrUnknownFish means the fish is not in the catalogue or has been retired.
	ErrUnknownFish = errors.New("inventory: fish is not in the catalogue")
	// ErrAlreadyListed means the store already has a listing for the fish.
	ErrAlreadyListed = errors.New("inventory: fish is already listed")
	// ErrSkuTaken means another of the store's listings uses the SKU.
	ErrSkuTaken = errors.New("inventory: sku is already in use")
	// ErrNeedsStock means in_stock was asked for without enough stock to fill
	// one minimum order.
	ErrNeedsStock = errors.New("inventory: in_stock needs at least one minimum order of stock")
	// ErrDealNotBelowPrice means a deal would not be cheaper than the listing's
	// own price, whether because of the deal asked for or the price asked for.
	ErrDealNotBelowPrice = errors.New("inventory: a deal must be below the listing's price")
	// ErrDealEnd means a deal's end is not in the future, or is further off
	// than MaxDealLength.
	ErrDealEnd = errors.New("inventory: a deal must end in the future, within the longest a deal may run")
)

// Service manages a store's listings. Every method takes the store's id and
// touches nothing outside that store.
type Service struct {
	pool    *pgxpool.Pool
	queries *dbgen.Queries
	catalog *catalog.Service
	// now is the clock deals start and end by, the same one orders are priced
	// by; time.Now outside tests.
	now func() time.Time
}

// NewService returns the inventory service.
func NewService(pool *pgxpool.Pool, cat *catalog.Service, now func() time.Time) *Service {
	return &Service{pool: pool, queries: dbgen.New(pool), catalog: cat, now: now}
}

// NewItem is a listing to add.
type NewItem struct {
	FishID          uuid.UUID
	Sku             *string
	NamesOverride   i18n.Names
	PricePerKgPaise int32
	StockGrams      int32
	MinOrderGrams   int32
	StepGrams       int32
	Grade           *string
	Tags            []string
	// Status is optional. Left nil, the listing goes on sale if it has stock.
	Status *string
	Cuts   []Cut
	// Deal is optional: a listing can start out on a deal.
	Deal *Deal
}

// Create lists a catalogue fish in the store.
func (s *Service) Create(ctx context.Context, vendorID uuid.UUID, in NewItem) (Item, error) {
	if _, err := s.catalog.ActiveFish(ctx, in.FishID); err != nil {
		if errors.Is(err, catalog.ErrFishNotFound) {
			return Item{}, ErrUnknownFish
		}
		return Item{}, err
	}
	names, err := normaliseOverride(in.NamesOverride)
	if err != nil {
		return Item{}, err
	}
	now := s.now()
	params := dbgen.CreateVendorItemParams{
		VendorID:        vendorID,
		FishID:          in.FishID,
		Sku:             in.Sku,
		NamesOverride:   names,
		PricePerKgPaise: in.PricePerKgPaise,
		StockGrams:      in.StockGrams,
		MinOrderGrams:   in.MinOrderGrams,
		StepGrams:       in.StepGrams,
		Grade:           in.Grade,
		Tags:            normaliseTags(in.Tags),
		Status:          in.Status,
		Now:             now,
	}
	if in.Deal != nil {
		if !endsWithinADeal(in.Deal.EndsAt, now) {
			return Item{}, ErrDealEnd
		}
		params.DealPricePerKgPaise, params.DealEndsAt = &in.Deal.PricePerKgPaise, &in.Deal.EndsAt
	}

	var id uuid.UUID
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		row, err := q.CreateVendorItem(ctx, params)
		if err != nil {
			return err
		}
		id = row.ID
		return replaceCuts(ctx, q, id, in.Cuts)
	})
	if err != nil {
		return Item{}, translate("create item", err)
	}
	return s.Get(ctx, vendorID, id)
}

// Patch changes a listing. Nil fields are left as they are.
type Patch struct {
	PricePerKgPaise *int32
	StockGrams      *int32
	// StockSeenGrams is the stock the store was looking at when it typed
	// StockGrams. See Update for what it is for.
	StockSeenGrams *int32
	MinOrderGrams  *int32
	StepGrams      *int32
	// Tags, when not nil, replaces the tags; an empty slice clears them.
	Tags          *[]string
	Sku           httpx.Nullable[string]
	NamesOverride httpx.Nullable[i18n.Names]
	Grade         httpx.Nullable[string]
	Status        *string
	// Cuts, when not nil, becomes the listing's complete set of cuts.
	Cuts []Cut
	// Deal, when set, puts the listing on that deal; set to nothing, it ends
	// the deal the listing is on.
	Deal httpx.Nullable[Deal]
}

// StockMovedError is returned when a store sets a listing's stock from a
// figure that is no longer true: fish was ordered, or given back, while the
// store was typing.
type StockMovedError struct {
	// NowGrams is what the listing really holds.
	NowGrams int32
}

func (e *StockMovedError) Error() string {
	return fmt.Sprintf("inventory: stock has moved to %d g since the store read it", e.NowGrams)
}

// Update applies a patch to one of the store's listings.
//
// Stock is the one figure a store and its customers both change. A store
// sets it as a total ("I have 3 kg"), and a total is only right against what
// the store was looking at: if 1.5 kg of the 2 kg on its screen was ordered
// while it typed "3" for a delivery of one more, the truth is 1.5 kg, and
// writing 3 puts a kilogram and a half on sale that is not on the slab.
//
// So a patch may say what the store saw (StockSeenGrams), and then:
//
//   - if that is still what the listing holds, the new figure is written;
//   - if it is not, and the store did not change the figure at all (its form
//     sends every field, and it was the price it came to change), the stock
//     is left as it truly is and the rest of the patch is applied;
//   - if it is not, and the store did change the figure, nothing is applied
//     and the store is told what the listing holds now (StockMovedError).
//
// A patch that does not say what the store saw sets the stock as given, as
// before.
func (s *Service) Update(ctx context.Context, vendorID, id uuid.UUID, p Patch) (Item, error) {
	params := dbgen.UpdateVendorItemParams{
		ID:               id,
		VendorID:         vendorID,
		PricePerKgPaise:  p.PricePerKgPaise,
		StockGrams:       p.StockGrams,
		MinOrderGrams:    p.MinOrderGrams,
		StepGrams:        p.StepGrams,
		Status:           p.Status,
		SetSku:           p.Sku.Set,
		Sku:              p.Sku.Value,
		SetGrade:         p.Grade.Set,
		Grade:            p.Grade.Value,
		SetNamesOverride: p.NamesOverride.Set,
		SetDeal:          p.Deal.Set,
		Now:              s.now(),
	}
	if deal := p.Deal.Value; deal != nil {
		if !endsWithinADeal(deal.EndsAt, params.Now) {
			return Item{}, ErrDealEnd
		}
		params.DealPricePerKgPaise, params.DealEndsAt = &deal.PricePerKgPaise, &deal.EndsAt
	}
	if p.Tags != nil {
		params.Tags = normaliseTags(*p.Tags)
	}
	if p.NamesOverride.Value != nil {
		names, err := normaliseOverride(*p.NamesOverride.Value)
		if err != nil {
			return Item{}, err
		}
		params.NamesOverride = names
	}

	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		// The lock doubles as the ownership check, and holds the row steady
		// while its cuts are rewritten.
		held, err := q.LockVendorItem(ctx, dbgen.LockVendorItemParams{ID: id, VendorID: vendorID})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrItemNotFound
			}
			return err
		}
		if p.StockGrams != nil && p.StockSeenGrams != nil && *p.StockSeenGrams != held.StockGrams {
			if *p.StockGrams != *p.StockSeenGrams {
				return &StockMovedError{NowGrams: held.StockGrams}
			}
			// The store did not touch the stock; leave it as it truly is.
			params.StockGrams = nil
		}
		if err := q.UpdateVendorItem(ctx, params); err != nil {
			return err
		}
		if p.Cuts != nil {
			return replaceCuts(ctx, q, id, p.Cuts)
		}
		return nil
	})
	if err != nil {
		return Item{}, translate("update item", err)
	}
	return s.Get(ctx, vendorID, id)
}

// Get returns one of the store's listings.
func (s *Service) Get(ctx context.Context, vendorID, id uuid.UUID) (Item, error) {
	row, err := s.queries.GetVendorItem(ctx, dbgen.GetVendorItemParams{ID: id, VendorID: vendorID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Item{}, ErrItemNotFound
	}
	if err != nil {
		return Item{}, fmt.Errorf("inventory: load item: %w", err)
	}
	items := []Item{{VendorItem: row.VendorItem, Fish: row.Fish}}
	if err := s.attachCuts(ctx, items); err != nil {
		return Item{}, err
	}
	return items[0], nil
}

// ListFilter selects a page of a store's listings.
type ListFilter struct {
	Status *string
	Before *httpx.Cursor
	Limit  int
}

// List returns the store's listings, newest first.
func (s *Service) List(ctx context.Context, vendorID uuid.UUID, f ListFilter) ([]Item, error) {
	params := dbgen.ListVendorItemsParams{
		VendorID:  vendorID,
		Status:    f.Status,
		PageLimit: int32(f.Limit), //nolint:gosec // bounded by httpx.MaxPageLimit
	}
	if f.Before != nil {
		params.BeforeCreatedAt = &f.Before.CreatedAt
		params.BeforeID = uuid.NullUUID{UUID: f.Before.ID, Valid: true}
	}
	rows, err := s.queries.ListVendorItems(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("inventory: list items: %w", err)
	}
	items := make([]Item, len(rows))
	for i, row := range rows {
		items[i] = Item{VendorItem: row.VendorItem, Fish: row.Fish}
	}
	if err := s.attachCuts(ctx, items); err != nil {
		return nil, err
	}
	return items, nil
}

// attachCuts loads the cuts for a page of items in one query and hands each
// item its own, in display order.
func (s *Service) attachCuts(ctx context.Context, items []Item) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, len(items))
	at := make(map[uuid.UUID]int, len(items))
	for i := range items {
		ids[i] = items[i].ID
		at[items[i].ID] = i
		items[i].Cuts = []Cut{}
	}
	rows, err := s.queries.ListCutsForItems(ctx, ids)
	if err != nil {
		return fmt.Errorf("inventory: list cuts: %w", err)
	}
	for _, row := range rows {
		i := at[row.VendorItemID]
		items[i].Cuts = append(items[i].Cuts, Cut{
			Code: row.CutCode, SurchargePerKgPaise: row.SurchargePerKgPaise,
			AfterCutPercent: spanFrom(row.AfterCutMinPercent, row.AfterCutMaxPercent),
			PiecesPerKg:     spanFrom(row.PiecesPerKgMin, row.PiecesPerKgMax),
		})
	}
	return nil
}

// Remove takes a listing out of the store. The row is kept for order history.
func (s *Service) Remove(ctx context.Context, vendorID, id uuid.UUID) error {
	n, err := s.queries.RemoveVendorItem(ctx, dbgen.RemoveVendorItemParams{ID: id, VendorID: vendorID})
	if err != nil {
		return fmt.Errorf("inventory: remove item: %w", err)
	}
	if n == 0 {
		return ErrItemNotFound
	}
	return nil
}

// BulkResult says what a "mark all" action did.
type BulkResult struct {
	// Updated is how many listings changed status.
	Updated int `json:"updated"`
	// Skipped is how many could not go on sale because they lack stock.
	Skipped int `json:"skipped"`
}

// MarkAll is the vendor's one-tap switch for the whole store: StatusInStock
// puts every listing that has stock back on sale, StatusOutOfStock takes
// everything off sale. Hidden listings are not touched either way.
func (s *Service) MarkAll(ctx context.Context, vendorID uuid.UUID, status string) (BulkResult, error) {
	switch status {
	case StatusInStock:
		row, err := s.queries.MarkItemsInStock(ctx, vendorID)
		if err != nil {
			return BulkResult{}, fmt.Errorf("inventory: mark all in stock: %w", err)
		}
		return BulkResult{Updated: int(row.Updated), Skipped: int(row.Skipped)}, nil
	case StatusOutOfStock:
		n, err := s.queries.MarkItemsOutOfStock(ctx, vendorID)
		if err != nil {
			return BulkResult{}, fmt.Errorf("inventory: mark all out of stock: %w", err)
		}
		return BulkResult{Updated: int(n)}, nil
	default:
		return BulkResult{}, fmt.Errorf("inventory: mark all: unsupported status %q", status)
	}
}

func replaceCuts(ctx context.Context, q *dbgen.Queries, itemID uuid.UUID, cuts []Cut) error {
	params := dbgen.ReplaceItemCutsParams{
		VendorItemID: itemID,
		Codes:        make([]string, len(cuts)),
		Surcharges:   make([]int32, len(cuts)),
		// A figure not given travels as 0; see the query.
		AfterCutMinPercents: make([]int16, len(cuts)),
		AfterCutMaxPercents: make([]int16, len(cuts)),
		PiecesPerKgMins:     make([]int16, len(cuts)),
		PiecesPerKgMaxes:    make([]int16, len(cuts)),
	}
	for i, c := range cuts {
		params.Codes[i], params.Surcharges[i] = c.Code, c.SurchargePerKgPaise
		if c.AfterCutPercent != nil {
			params.AfterCutMinPercents[i], params.AfterCutMaxPercents[i] = c.AfterCutPercent.Min, c.AfterCutPercent.Max
		}
		if c.PiecesPerKg != nil {
			params.PiecesPerKgMins[i], params.PiecesPerKgMaxes[i] = c.PiecesPerKg.Min, c.PiecesPerKg.Max
		}
	}
	return q.ReplaceItemCuts(ctx, params)
}

// translate turns the constraint a write tripped over into the error the
// caller should see. The constraints are the source of truth for these rules;
// checking them here first would only add a race.
func translate(op string, err error) error {
	var moved *StockMovedError
	if errors.Is(err, ErrItemNotFound) || errors.As(err, &moved) {
		return err
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.ConstraintName {
		case "vendor_items_one_listing_per_fish":
			return ErrAlreadyListed
		case "vendor_items_sku_per_vendor":
			return ErrSkuTaken
		case "vendor_items_in_stock_needs_stock":
			return ErrNeedsStock
		case "vendor_items_deal_is_below_price":
			return ErrDealNotBelowPrice
		}
	}
	return fmt.Errorf("inventory: %s: %w", op, err)
}

// endsWithinADeal reports whether a deal ending at endsAt may be set at now.
func endsWithinADeal(endsAt, now time.Time) bool {
	return endsAt.After(now) && !endsAt.After(now.Add(MaxDealLength))
}

func normaliseOverride(names i18n.Names) (i18n.Names, error) {
	if names == nil {
		return nil, nil
	}
	return names.Normalise()
}

// normaliseTags lower-cases, trims and de-duplicates tags, keeping their order.
// The result is never nil: no tags is stored as an empty array.
func normaliseTags(in []string) []string {
	out := make([]string, 0, len(in))
	seen := make(map[string]bool, len(in))
	for _, tag := range in {
		tag = strings.ToLower(strings.Join(strings.Fields(tag), " "))
		if tag == "" || seen[tag] {
			continue
		}
		seen[tag] = true
		out = append(out, tag)
	}
	return out
}
