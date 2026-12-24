package orders

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"maach/services/api/internal/catalog"
	"maach/services/api/internal/dbgen"
	"maach/services/api/internal/i18n"
	"maach/services/api/internal/inventory"
	"maach/services/api/internal/vendors"
)

// Errors a cart can run into. Each maps to one API error code in handler.go.
var (
	ErrStoreNotFound       = errors.New("orders: no approved store with that id")
	ErrAddressNotFound     = errors.New("orders: the customer has no such address")
	ErrOutsideDeliveryArea = errors.New("orders: the store does not deliver to that address")
	ErrOrderTooLarge       = errors.New("orders: the cart is worth more than a single order may be")
	ErrOwnStore            = errors.New("orders: a store's owner cannot order from their own store")
)

// CartError says what is wrong with individual lines of a cart: sold out, too
// little left, a weight the item is not sold in. Lines maps a line's position
// in the request to a sentence fragment that follows the fish's name.
type CartError struct {
	Lines map[int]string
}

func (e *CartError) Error() string {
	return fmt.Sprintf("orders: %d cart lines cannot be ordered", len(e.Lines))
}

// CartLine is what a customer asks for: a weight of one listing in one cut.
// It carries no price; prices come from the store's listing.
type CartLine struct {
	VendorItemID  uuid.UUID
	CutCode       string
	QuantityGrams int32
}

// Cart is one store's worth of lines and the address to send them to.
type Cart struct {
	VendorID  uuid.UUID
	AddressID uuid.UUID
	Lines     []CartLine
}

// Quote is a cart priced by the server.
type Quote struct {
	Store   dbgen.Vendor
	Address dbgen.Address
	Lines   []Line
	Totals  Totals
	// StoreOpen says whether the store would take this order right now, and
	// NextOpenAt when it next will if it would not.
	StoreOpen  bool
	NextOpenAt *time.Time
	// MeetsMinimum is false when the goods fall short of the store's minimum.
	MeetsMinimum bool
	// UsualDeliveryMinutes is how long the store usually takes to deliver,
	// nil if that cannot be said.
	UsualDeliveryMinutes *int16
}

// itemRow is a listing with the catalogue's entry for its fish, as both item
// queries return it.
type itemRow struct {
	dbgen.VendorItem
	Fish dbgen.Fish
}

// quote prices a cart from the rows the queries read. With lock set, the
// listings stay locked until the surrounding transaction ends, so the prices
// and stock it saw are the ones the order is written with.
func quote(ctx context.Context, q *dbgen.Queries, customerID uuid.UUID, cart Cart, now time.Time, lock bool) (Quote, error) {
	address, err := q.GetAddress(ctx, dbgen.GetAddressParams{ID: cart.AddressID, UserID: customerID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Quote{}, ErrAddressNotFound
	}
	if err != nil {
		return Quote{}, fmt.Errorf("orders: load address: %w", err)
	}

	store, err := q.GetStoreForCheckout(ctx, dbgen.GetStoreForCheckoutParams{ID: cart.VendorID, DeliverTo: address.Location})
	if errors.Is(err, pgx.ErrNoRows) {
		return Quote{}, ErrStoreNotFound
	}
	if err != nil {
		return Quote{}, fmt.Errorf("orders: load store: %w", err)
	}
	// An owner who could buy from their own counter could also deliver the
	// order to themselves and review it: as many five-star reviews as they
	// cared to write, with no fish and no money changing hands.
	if store.Vendor.OwnerUserID == customerID {
		return Quote{}, ErrOwnStore
	}
	if !store.Delivers {
		return Quote{}, ErrOutsideDeliveryArea
	}

	// Everything that does not need the listings is read before them: once
	// they are locked, every further query is time another customer waits.
	hours, err := q.ListVendorHours(ctx, store.Vendor.ID)
	if err != nil {
		return Quote{}, fmt.Errorf("orders: load hours: %w", err)
	}

	items, err := loadItems(ctx, q, cart, lock)
	if err != nil {
		return Quote{}, err
	}
	lines, err := priceCart(cart, items, now)
	if err != nil {
		return Quote{}, err
	}
	totals := total(lines, DeliveryTerms{FeePaise: store.Vendor.DeliveryFeePaise, FreeAbovePaise: store.Vendor.FreeDeliveryAbovePaise})
	if totals.TotalPaise > MaxTotalPaise {
		return Quote{}, ErrOrderTooLarge
	}
	out := Quote{
		Store: store.Vendor, Address: address, Lines: lines, Totals: totals,
		MeetsMinimum: totals.GoodsPaise() >= int64(store.Vendor.MinOrderPaise),
	}
	taking := store.Vendor.AcceptingOrders && !store.Vendor.VacationMode
	week := vendors.WeekFrom(hours)
	out.StoreOpen = taking && week.OpenAt(now)
	out.UsualDeliveryMinutes = vendors.UsualDeliveryMinutes(out.Store.TypicalDeliveryMinutes, out.Store.TypicalDeliveryAsOf, now)
	if taking && !out.StoreOpen {
		if next, ok := week.NextOpening(now); ok {
			out.NextOpenAt = &next
		}
	}
	return out, nil
}

// listing is what the pricing needs to know about one item of the store.
type listing struct {
	item itemRow
	// The cuts the store offers on this item, by code.
	cuts map[string]offeredCut
}

type offeredCut struct {
	names               i18n.Names
	surchargePerKgPaise int32
	// What the store says this cut leaves and makes, if it says.
	afterCutPercent, piecesPerKg *inventory.Span
}

func loadItems(ctx context.Context, q *dbgen.Queries, cart Cart, lock bool) (map[uuid.UUID]*listing, error) {
	ids := make([]uuid.UUID, 0, len(cart.Lines))
	for _, l := range cart.Lines {
		ids = append(ids, l.VendorItemID)
	}

	listings := make(map[uuid.UUID]*listing, len(ids))
	if lock {
		rows, err := q.LockItemsForOrder(ctx, dbgen.LockItemsForOrderParams{Ids: ids, VendorID: cart.VendorID})
		if err != nil {
			return nil, fmt.Errorf("orders: lock items: %w", err)
		}
		for _, r := range rows {
			listings[r.VendorItem.ID] = &listing{item: itemRow{r.VendorItem, r.Fish}, cuts: map[string]offeredCut{}}
		}
	} else {
		rows, err := q.ListItemsForQuote(ctx, dbgen.ListItemsForQuoteParams{Ids: ids, VendorID: cart.VendorID})
		if err != nil {
			return nil, fmt.Errorf("orders: load items: %w", err)
		}
		for _, r := range rows {
			listings[r.VendorItem.ID] = &listing{item: itemRow{r.VendorItem, r.Fish}, cuts: map[string]offeredCut{}}
		}
	}

	cuts, err := q.ListCutsForItems(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("orders: load cuts: %w", err)
	}
	for _, c := range cuts {
		if l, ok := listings[c.VendorItemID]; ok {
			l.cuts[c.CutCode] = offeredCut{
				names: c.CutNames, surchargePerKgPaise: c.SurchargePerKgPaise,
				afterCutPercent: inventory.SpanFrom(c.AfterCutMinPercent, c.AfterCutMaxPercent),
				piecesPerKg:     inventory.SpanFrom(c.PiecesPerKgMin, c.PiecesPerKgMax),
			}
		}
	}
	return listings, nil
}

// priceCart checks every line against its listing and prices it as of now: a
// listing on a deal that is still running costs the deal's price, and its own
// the moment the deal has ended. All the problems are collected, not just the
// first, so a customer with two sold-out fish hears about both at once.
func priceCart(cart Cart, listings map[uuid.UUID]*listing, now time.Time) ([]Line, error) {
	problems := map[int]string{}
	lines := make([]Line, 0, len(cart.Lines))
	// An item may appear on several lines, one per cut. Its stock has to cover
	// all of them together.
	wanted := map[uuid.UUID]int64{}
	type lineKey struct {
		item uuid.UUID
		cut  string
	}
	seen := map[lineKey]bool{}

	for i, cl := range cart.Lines {
		l, ok := listings[cl.VendorItemID]
		if !ok || l.item.Status != "in_stock" {
			problems[i] = "is no longer on sale"
			continue
		}
		key := lineKey{cl.VendorItemID, cl.CutCode}
		if seen[key] {
			problems[i] = "is in the cart twice in the same cut"
			continue
		}
		seen[key] = true
		cut, offered := l.cuts[cl.CutCode]
		if !offered {
			problems[i] = "is not offered in that cut"
			continue
		}
		if !validQuantity(cl.QuantityGrams, l.item.MinOrderGrams, l.item.StepGrams) {
			problems[i] = fmt.Sprintf("is sold from %s in steps of %s", grams(l.item.MinOrderGrams), grams(l.item.StepGrams))
			continue
		}
		wanted[cl.VendorItemID] += int64(cl.QuantityGrams)

		names := l.item.Fish.Names
		if len(l.item.NamesOverride) > 0 {
			names = l.item.NamesOverride
		}
		lines = append(lines, priceLine(Line{
			VendorItemID: cl.VendorItemID, Fish: catalog.NewFishResponse(l.item.Fish),
			Names: names, CutCode: cl.CutCode, CutNames: cut.names,
			QuantityGrams: cl.QuantityGrams, PricePerKgPaise: inventory.PayPerKgPaise(l.item.VendorItem, now),
			CutSurchargePerKgPaise: cut.surchargePerKgPaise,
			AfterCutPercent:        cut.afterCutPercent, PiecesPerKg: cut.piecesPerKg,
		}))
	}

	for i, cl := range cart.Lines {
		if _, bad := problems[i]; bad {
			continue
		}
		if left := listings[cl.VendorItemID].item.StockGrams; wanted[cl.VendorItemID] > int64(left) {
			problems[i] = fmt.Sprintf("has only %s left", grams(left))
		}
	}
	if len(problems) > 0 {
		return nil, &CartError{Lines: problems}
	}
	return lines, nil
}

// grams writes a weight for a person: "750 g", "1.5 kg".
func grams(g int32) string {
	if g < 1000 {
		return fmt.Sprintf("%d g", g)
	}
	if g%1000 == 0 {
		return fmt.Sprintf("%d kg", g/1000)
	}
	return fmt.Sprintf("%g kg", float64(g)/1000)
}
