package storefront

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"

	"maach/services/api/internal/catalog"
	"maach/services/api/internal/dbgen"
	"maach/services/api/internal/geo"
	"maach/services/api/internal/i18n"
	"maach/services/api/internal/inventory"
	"maach/services/api/internal/platform/redis"
)

const (
	// cacheTTL is how stale a storefront answer may be (handoff section 6: the
	// nearby list is cached for 30 seconds). A price or stock change, a store
	// closing early or being suspended all show up within this long. Nothing
	// here is trusted when an order is placed; that reads the database.
	cacheTTL = 30 * time.Second

	// keyPrefix versions every cache key. Bump it when the shape of a cached
	// document changes, so that during a rolling deploy the old and the new
	// code do not read each other's entries.
	keyPrefix = "sf4:"

	// rememberedCells and rememberedShops are how many documents of each
	// kind one process keeps decoded (see redis.Local). The launch area is
	// about 1,650 cells, and a cell's document is its stores' public details:
	// some tens of kilobytes. A store's on-sale list is a kilobyte or so per
	// listing. Both ceilings are several times what the launch area can fill,
	// so in practice nothing is evicted; they are there so that memory has a
	// ceiling at all.
	rememberedCells = 4096
	rememberedShops = 20000

	// searchFishLimit is how many catalogue matches a search follows up on.
	// "chingri" matches half a dozen prawns; nothing sensible matches more.
	searchFishLimit = 10

	// rememberedQueries is how many searches' meanings one process keeps. A
	// few hundred cover what people actually type, prefixes included; the
	// rest is room, and at about half a kilobyte each it is a megabyte.
	rememberedQueries = 2048

	// maxSlugLength is a little over the longest slug a store name can make.
	maxSlugLength = 100
)

// ErrShopNotFound means no approved store has the given slug.
var ErrShopNotFound = errors.New("storefront: store not found")

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// Service answers the storefront's questions.
type Service struct {
	queries *dbgen.Queries
	catalog *catalog.Service
	cache   *redis.Cache
	// cells and onSale are this process's own copies of the two documents
	// nearly every request reads: the stores near a cell, and what one store
	// has on sale.
	cells  *redis.Local[[]Shop]
	onSale *redis.Local[[]Item]
	// meanings remembers which fish recent searches turned out to mean.
	meanings *meanings
	// photos makes the links to the photographs of reviews.
	photos PhotoLinker
	log    *zap.Logger
}

// NewService returns the storefront service. browse is the read-only pool, and
// cat must be a catalogue service on that same pool.
func NewService(browse *pgxpool.Pool, cat *catalog.Service, cache *redis.Cache, photos PhotoLinker, log *zap.Logger) *Service {
	return &Service{
		queries: dbgen.New(browse), catalog: cat, cache: cache,
		cells: redis.NewLocal[[]Shop](rememberedCells), onSale: redis.NewLocal[[]Item](rememberedShops),
		meanings: newMeanings(rememberedQueries, cacheTTL, time.Now), photos: photos, log: log,
	}
}

// NearbyShop is a store that delivers to the point asked about.
type NearbyShop struct {
	Shop
	DistanceM float64
	Open      bool
}

// Nearby returns the stores whose delivery circle covers at: the ones open at
// now first, and nearest first within that.
func (s *Service) Nearby(ctx context.Context, at geo.Point, now time.Time) ([]NearbyShop, error) {
	candidates, err := s.shopsNearCell(ctx, geo.CellAt(at))
	if err != nil {
		return nil, err
	}
	shops := covering(candidates, at, now)
	slices.SortFunc(shops, func(a, b NearbyShop) int { return a.key().compare(b.key()) })
	return shops, nil
}

// covering keeps the stores that deliver to at, with their distance from it.
func covering(candidates []Shop, at geo.Point, now time.Time) []NearbyShop {
	shops := make([]NearbyShop, 0, len(candidates))
	for _, shop := range candidates {
		if distance := shop.DistanceTo(at); distance <= float64(shop.DeliveryRadiusM) {
			shops = append(shops, NearbyShop{Shop: shop, DistanceM: distance, Open: shop.OpenAt(now)})
		}
	}
	return shops
}

// shopsNearCell returns every store that delivers to at least part of the
// cell. It is a superset of the stores delivering to any one point in it:
// callers still have to check the exact point, with covering.
//
// Caching the superset per cell, rather than the exact answer per point, is
// what makes the cache both shareable and correct. An exact answer is only
// right for one point; this is right for the whole cell.
//
// The result is shared between requests. Callers must not modify it.
func (s *Service) shopsNearCell(ctx context.Context, cell geo.Cell) ([]Shop, error) {
	return redis.FetchLocal(ctx, s.cache, s.cells, keyPrefix+"cell:"+cell.Hash, cacheTTL, func(ctx context.Context) ([]Shop, error) {
		rows, err := s.queries.ListShopsNearCell(ctx, dbgen.ListShopsNearCellParams{
			Centre: cell.Centre(),
			ReachM: cell.ReachMeters(),
		})
		if err != nil {
			return nil, fmt.Errorf("storefront: list stores near cell %s: %w", cell.Hash, err)
		}
		ids := make([]uuid.UUID, len(rows))
		for i, v := range rows {
			ids[i] = v.ID
		}
		hours, err := s.hoursByVendor(ctx, ids)
		if err != nil {
			return nil, err
		}
		shops := make([]Shop, len(rows))
		for i, v := range rows {
			shops[i] = newShop(v, hours[v.ID])
		}
		return shops, nil
	})
}

func (s *Service) hoursByVendor(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID][]dbgen.VendorHour, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := s.queries.ListHoursForVendors(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("storefront: list hours: %w", err)
	}
	byVendor := make(map[uuid.UUID][]dbgen.VendorHour, len(ids))
	for _, h := range rows {
		byVendor[h.VendorID] = append(byVendor[h.VendorID], h)
	}
	return byVendor, nil
}

// shopPage is the cached form of a store's page. Found is false for a slug
// that names no store; such a page is never stored, because there is no end to
// the slugs that name no store and each would be an entry of somebody else's
// choosing. Asking for one costs a single lookup on an index.
type shopPage struct {
	Found bool   `json:"found"`
	Shop  Shop   `json:"shop"`
	Items []Item `json:"items"`
}

// Shop returns an approved store and what it lists as it stands at now, items
// on sale first and alphabetical within that.
func (s *Service) Shop(ctx context.Context, slug string, now time.Time) (Shop, []Item, error) {
	// A string that cannot be a slug cannot name a store; do not spend a cache
	// entry or a query on it.
	if len(slug) > maxSlugLength || !slugPattern.MatchString(slug) {
		return Shop{}, nil, ErrShopNotFound
	}

	page, err := redis.FetchIf(ctx, s.cache, shopKey(slug), cacheTTL, func(ctx context.Context) (shopPage, error) {
		vendor, err := s.queries.GetApprovedShopBySlug(ctx, slug)
		if errors.Is(err, pgx.ErrNoRows) {
			return shopPage{}, nil
		}
		if err != nil {
			return shopPage{}, fmt.Errorf("storefront: get store %s: %w", slug, err)
		}
		hours, err := s.hoursByVendor(ctx, []uuid.UUID{vendor.ID})
		if err != nil {
			return shopPage{}, err
		}
		rows, err := s.queries.ListShopItems(ctx, vendor.ID)
		if err != nil {
			return shopPage{}, fmt.Errorf("storefront: list items of %s: %w", slug, err)
		}
		listed := make([]listedItem, len(rows))
		for i, row := range rows {
			listed[i] = listedItem{item: row.VendorItem, fish: row.Fish}
		}
		items, err := s.withCuts(ctx, listed)
		if err != nil {
			return shopPage{}, err
		}
		slices.SortFunc(items, func(a, b Item) int { return a.key().compare(b.key()) })
		return shopPage{Found: true, Shop: newShop(vendor, hours[vendor.ID]), Items: items}, nil
	}, func(page shopPage) bool { return page.Found })
	if err != nil {
		return Shop{}, nil, err
	}
	if !page.Found {
		return Shop{}, nil, ErrShopNotFound
	}
	items := make([]Item, len(page.Items))
	for i, item := range page.Items {
		items[i] = item.At(now)
	}
	return page.Shop, items, nil
}

func shopKey(slug string) string { return keyPrefix + "shop:" + slug }

// Forget drops a store's cached page, its first page of reviews and the list
// of what it has on sale, so that a change its owner or an admin just made,
// or a review just written, is visible on the next request instead of in half
// a minute. That holds for the store's own page everywhere, and for search
// and browsing on the pod that handled the change; the other pods' own copies
// of the on-sale list, and the nearby list, which is keyed by place, catch up
// when they expire.
//
// A failure is logged and otherwise ignored: the entries expire by themselves.
func (s *Service) Forget(ctx context.Context, slug string) {
	s.onSale.Drop(onSaleKey(slug))
	for _, key := range []string{shopKey(slug), reviewsKey(slug), onSaleKey(slug)} {
		if err := s.cache.Delete(ctx, key); err != nil {
			s.log.Warn("could not drop a store's cached page", zap.String("slug", slug), zap.Error(err))
		}
	}
}

// ForgetEverything drops this process's own copies of every document, so that
// the next request reads Redis again. Nothing in the running API needs it: a
// test that changes the database behind the API's back does, having emptied
// Redis the same way.
func (s *Service) ForgetEverything() {
	s.cells.Clear()
	s.onSale.Clear()
}

type listedItem struct {
	item dbgen.VendorItem
	fish dbgen.Fish
}

// withCuts turns listings into public items, fetching all their cuts at once.
func (s *Service) withCuts(ctx context.Context, listed []listedItem) ([]Item, error) {
	if len(listed) == 0 {
		return []Item{}, nil
	}
	ids := make([]uuid.UUID, len(listed))
	for i, l := range listed {
		ids[i] = l.item.ID
	}
	rows, err := s.queries.ListCutsWithNames(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("storefront: list cuts: %w", err)
	}
	cuts := make(map[uuid.UUID][]Cut, len(listed))
	for _, c := range rows {
		cuts[c.VendorItemID] = append(cuts[c.VendorItemID], Cut{
			Code: c.CutCode, Names: c.Names, SurchargePerKgPaise: c.SurchargePerKgPaise,
			AfterCutPercent: inventory.SpanFrom(c.AfterCutMinPercent, c.AfterCutMaxPercent),
			PiecesPerKg:     inventory.SpanFrom(c.PiecesPerKgMin, c.PiecesPerKgMax),
		})
	}
	items := make([]Item, len(listed))
	for i, l := range listed {
		items[i] = newItem(l.item, l.fish, cuts[l.item.ID])
	}
	return items, nil
}

// Offer is one result of searching or browsing: an item on sale, and the
// store selling it.
type Offer struct {
	Item Item
	Shop NearbyShop
	// Rank puts the fish in order: how well it matched the query when
	// searching, its place in the alphabet when browsing. 0 comes first.
	Rank int
	// order and lead are set by Arrange when the customer asked for an
	// arrangement of their own: which one, and the number it sorts by first.
	order Order
	lead  float64
}

// Order is how a customer asked for offers to be arranged.
type Order string

const (
	// OrderRelevance is the arrangement Search and Browse return: the best
	// match (or the alphabet), then open stores and nearer ones.
	OrderRelevance Order = ""
	OrderPriceLow  Order = "price_asc"
	OrderPriceHigh Order = "price_desc"
	// OrderRating puts the best-rated stores' fish first; a store nobody has
	// reviewed comes after every store somebody has.
	OrderRating  Order = "rating"
	OrderNearest Order = "distance"
	// OrderDiscount puts the deepest deals first, by how far below the usual
	// price they are; what is not on a deal comes after everything that is.
	OrderDiscount Order = "discount"
	// OrderNewest puts the listings most recently added first.
	OrderNewest Order = "newest"
)

// ParseOrder reads the ?sort parameter. "relevance" and nothing at all are
// the same.
func ParseOrder(raw string) (Order, bool) {
	switch order := Order(raw); order {
	case OrderRelevance, OrderPriceLow, OrderPriceHigh, OrderRating, OrderNearest, OrderDiscount, OrderNewest:
		return order, true
	}
	if raw == "relevance" {
		return OrderRelevance, true
	}
	return "", false
}

// Narrowing is what a customer asked to be shown only. A zero field narrows
// nothing.
type Narrowing struct {
	// Habitat keeps the fish of one water: pond, river, estuary or sea.
	Habitat string
	// Cut keeps the items a store will prepare in this cut.
	Cut string
	// MinPricePaise and MaxPricePaise bound what a kilogram costs today, deal
	// included, both ends included. A zero maximum is no maximum.
	MinPricePaise, MaxPricePaise int32
	// MinRating keeps the items of stores rated at least this; a store with no
	// reviews has no rating and is left out.
	MinRating float64
	// OnDeal keeps what is on a deal right now, FreshToday what its store
	// stocked today, New what was listed in the last NewFor.
	OnDeal, FreshToday, New bool
}

func (n Narrowing) keeps(o Offer) bool {
	if n.Habitat != "" && o.Item.Fish.Habitat != n.Habitat {
		return false
	}
	if n.Cut != "" && !slices.ContainsFunc(o.Item.Cuts, func(c Cut) bool { return c.Code == n.Cut }) {
		return false
	}
	if pay := o.Item.PayPerKgPaise(); pay < n.MinPricePaise || (n.MaxPricePaise > 0 && pay > n.MaxPricePaise) {
		return false
	}
	if (n.OnDeal && o.Item.Deal == nil) || (n.FreshToday && !o.Item.FreshToday) || (n.New && !o.Item.New) {
		return false
	}
	return n.MinRating == 0 || (o.Shop.RatingAvg != nil && *o.Shop.RatingAvg >= n.MinRating)
}

// Arrange narrows offers and puts them in the order asked for. Offers that
// tie on what an order sorts by fall back to the order Search and Browse gave
// them, so every arrangement is total and can be paged.
func Arrange(offers []Offer, n Narrowing, order Order) []Offer {
	kept := make([]Offer, 0, len(offers))
	for _, o := range offers {
		if !n.keeps(o) {
			continue
		}
		o.order = order
		switch order {
		case OrderPriceLow:
			o.lead = float64(o.Item.PayPerKgPaise())
		case OrderPriceHigh:
			o.lead = -float64(o.Item.PayPerKgPaise())
		case OrderDiscount:
			o.lead = -o.Item.PercentOff()
		case OrderNewest:
			o.lead = -float64(o.Item.ListedAt.Unix())
		case OrderRating:
			// Ratings run from 1 to 5, so 1 sorts after the worst of them.
			o.lead = 1
			if o.Shop.RatingAvg != nil {
				o.lead = -*o.Shop.RatingAvg
			}
		case OrderNearest:
			o.lead = o.Shop.DistanceM
		}
		kept = append(kept, o)
	}
	inOrder(kept)
	return kept
}

// match is one item on sale at a store that delivers to the point asked
// about, and where it stands among the answers: for a search, how well its
// fish matched; for browsing, where its fish falls in the alphabet.
type match struct {
	VendorID uuid.UUID
	Rank     int
	Item     Item
}

// Search finds fish matching query on sale at stores that deliver to at, of
// one category when category is not empty. The best-matching fish come first;
// for the same fish, open stores come before closed ones and nearer before
// farther.
//
// It returns catalog.ErrQueryTooShort for a query under two characters.
func (s *Service) Search(ctx context.Context, query, category string, at geo.Point, now time.Time) ([]Offer, error) {
	query, err := catalog.NormaliseQuery(query)
	if err != nil {
		return nil, err
	}
	cell := geo.CellAt(at)
	candidates, err := s.shopsNearCell(ctx, cell)
	if err != nil {
		return nil, err
	}
	shops := covering(candidates, at, now)
	if len(shops) == 0 {
		return []Offer{}, nil
	}

	// A search is answered from two things, neither of which is keyed by
	// what was typed and where together. Which fish the words mean is the
	// same everywhere, and is remembered in this process, in a memory of
	// fixed size. What is on sale near here is the entry browsing already
	// keeps per cell. Keying a shared cache on the typed text instead would
	// let anybody add an entry to it for every string they could think of.
	fish, err := s.fishMeant(ctx, query)
	if err != nil {
		return nil, err
	}
	if len(fish) == 0 {
		return []Offer{}, nil
	}
	onSale, err := s.onSaleNear(ctx, cell, candidates)
	if err != nil {
		return nil, err
	}

	rank := make(map[uuid.UUID]int, len(fish))
	for i, id := range fish {
		rank[id] = i
	}
	var matches []match
	for _, shop := range shops {
		for _, item := range onSale[shop.ID] {
			if r, wanted := rank[item.Fish.ID]; wanted && (category == "" || item.Fish.Category == category) {
				matches = append(matches, match{VendorID: shop.ID, Rank: r, Item: item})
			}
		}
	}
	return offersFrom(matches, shops, now), nil
}

// fishMeant returns the catalogue's best matches for a normalised query, best
// first, as ids.
func (s *Service) fishMeant(ctx context.Context, query string) ([]uuid.UUID, error) {
	if ids, known := s.meanings.get(query); known {
		return ids, nil
	}
	found, err := s.catalog.Fish(ctx, catalog.FishFilter{Query: query, Limit: searchFishLimit})
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, len(found))
	for i, f := range found {
		ids[i] = f.ID
	}
	s.meanings.put(query, ids)
	return ids, nil
}

// Browse lists everything on sale at stores that deliver to at, of one
// category when category is not empty. Fish come in alphabetical order; for
// the same fish, open stores come before closed ones and nearer before
// farther, as in a search.
func (s *Service) Browse(ctx context.Context, category string, at geo.Point, now time.Time) ([]Offer, error) {
	cell := geo.CellAt(at)
	candidates, err := s.shopsNearCell(ctx, cell)
	if err != nil {
		return nil, err
	}
	shops := covering(candidates, at, now)
	if len(shops) == 0 {
		return []Offer{}, nil
	}

	onSale, err := s.onSaleNear(ctx, cell, candidates)
	if err != nil {
		return nil, err
	}
	var matches []match
	for _, shop := range shops {
		for _, item := range onSale[shop.ID] {
			if category == "" || item.Fish.Category == category {
				matches = append(matches, match{VendorID: shop.ID, Item: item})
			}
		}
	}

	// A fish's rank is its place among the fish found, by English name and
	// then by slug, which no two fish share.
	fish := make(map[uuid.UUID]catalog.FishResponse)
	for _, m := range matches {
		fish[m.Item.Fish.ID] = m.Item.Fish
	}
	inOrder := slices.SortedFunc(maps.Values(fish), func(a, b catalog.FishResponse) int {
		return cmp.Or(
			cmp.Compare(strings.ToLower(a.Names[i18n.English]), strings.ToLower(b.Names[i18n.English])),
			cmp.Compare(a.Slug, b.Slug),
		)
	})
	rank := make(map[uuid.UUID]int, len(inOrder))
	for i, f := range inOrder {
		rank[f.ID] = i
	}
	for i := range matches {
		matches[i].Rank = rank[matches[i].Item.Fish.ID]
	}
	return offersFrom(matches, shops, now), nil
}

func onSaleKey(slug string) string { return keyPrefix + "onsale:" + slug }

// onSaleNear returns what each of the stores near a cell has on sale, by
// store id.
//
// It is kept per store, not per place. A store's list is the same wherever
// the customer stands, and a store reaches a hundred cells; kept per cell,
// every one of its listings was stored a hundred times over and fetched whole
// by every request in each of them. Kept per store it is stored once, and a
// pod that has read it holds it decoded (redis.Local) until it runs out.
//
// Stores whose lists nobody holds are read from the database together, in one
// query. Requests in the same cell ask for the same stores, so they wait on
// one another's read instead of repeating it.
//
// The lists are shared between requests. Callers must not modify them.
func (s *Service) onSaleNear(ctx context.Context, cell geo.Cell, candidates []Shop) (map[uuid.UUID][]Item, error) {
	keys := make([]string, len(candidates))
	for i, shop := range candidates {
		keys[i] = onSaleKey(shop.Slug)
	}
	byKey, err := redis.FetchMany(ctx, s.cache, s.onSale, "onsale:"+cell.Hash, keys, cacheTTL, func(ctx context.Context, missing []string) (map[string][]Item, error) {
		wanted := make(map[string]struct{}, len(missing))
		for _, key := range missing {
			wanted[key] = struct{}{}
		}
		var unread []Shop
		for i, shop := range candidates {
			if _, ok := wanted[keys[i]]; ok {
				unread = append(unread, shop)
			}
		}
		return s.readOnSale(ctx, unread)
	})
	if err != nil {
		return nil, err
	}
	onSale := make(map[uuid.UUID][]Item, len(candidates))
	for i, shop := range candidates {
		onSale[shop.ID] = byKey[keys[i]]
	}
	return onSale, nil
}

// inOrder sorts offers by their keys, in place.
//
// An offer is a listing and a store, several hundred bytes of names, cuts
// and opening hours, and browsing a busy neighbourhood sorts over a thousand
// of them for every request. Sorted directly, each of the ten thousand or so
// swaps moved three whole offers, and that copying, with the garbage
// collector's bookkeeping for every pointer moved, was over a quarter of the
// time the API spent on the home screen's request. So what is sorted is a
// list of small keys, each remembering which offer it belongs to, and every
// offer is then moved once, to its place.
func inOrder(offers []Offer) {
	type placed struct {
		key  offerPosition
		from int
	}
	order := make([]placed, len(offers))
	for i := range offers {
		order[i] = placed{key: offers[i].key(), from: i}
	}
	slices.SortFunc(order, func(a, b placed) int { return a.key.compare(b.key) })
	sorted := make([]Offer, len(offers))
	for i, p := range order {
		sorted[i] = offers[p.from]
	}
	copy(offers, sorted)
}

// offersFrom keeps the matches sold by one of shops, the stores that deliver
// to the point asked about, each item as it stands at now, and puts them in
// the order they are served in.
func offersFrom(matches []match, shops []NearbyShop, now time.Time) []Offer {
	delivering := make(map[uuid.UUID]NearbyShop, len(shops))
	for _, shop := range shops {
		delivering[shop.ID] = shop
	}
	offers := make([]Offer, 0, len(matches))
	for _, m := range matches {
		if shop, ok := delivering[m.VendorID]; ok {
			offers = append(offers, Offer{Item: m.Item.At(now), Shop: shop, Rank: m.Rank})
		}
	}
	inOrder(offers)
	return offers
}

// readOnSale reads from the database everything shops have on sale, as one
// list per store under its cache key. A store with nothing on sale gets an
// empty list, which is as much worth remembering as a full one.
func (s *Service) readOnSale(ctx context.Context, shops []Shop) (map[string][]Item, error) {
	lists := make(map[string][]Item, len(shops))
	keyOf := make(map[uuid.UUID]string, len(shops))
	ids := make([]uuid.UUID, len(shops))
	for i, shop := range shops {
		ids[i] = shop.ID
		keyOf[shop.ID] = onSaleKey(shop.Slug)
		lists[keyOf[shop.ID]] = []Item{}
	}
	rows, err := s.queries.ListEverythingOnSale(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("storefront: list everything on sale: %w", err)
	}
	listed := make([]listedItem, len(rows))
	for i, row := range rows {
		listed[i] = listedItem{item: row.VendorItem, fish: row.Fish}
	}
	items, err := s.withCuts(ctx, listed)
	if err != nil {
		return nil, err
	}
	for i, item := range items {
		key := keyOf[rows[i].VendorItem.VendorID]
		lists[key] = append(lists[key], item)
	}
	return lists, nil
}

// The three lists this package returns are each sorted by a key, and paged by
// the same key: the cursor a client sends back is the key of the last row it
// was given.

// shopPosition orders the nearby list: open stores, then by distance.
type shopPosition struct {
	Closed    bool      `json:"c"`
	DistanceM float64   `json:"d"`
	ID        uuid.UUID `json:"i"`
}

func (s NearbyShop) key() shopPosition {
	return shopPosition{Closed: !s.Open, DistanceM: s.DistanceM, ID: s.ID}
}

func (a shopPosition) compare(b shopPosition) int {
	return cmp.Or(compareBool(a.Closed, b.Closed), cmp.Compare(a.DistanceM, b.DistanceM), compareID(a.ID, b.ID))
}

// itemPosition orders a store's page: what can be bought first, then by name.
type itemPosition struct {
	Unavailable bool      `json:"u"`
	Name        string    `json:"n"`
	ID          uuid.UUID `json:"i"`
}

func (i Item) key() itemPosition {
	return itemPosition{Unavailable: !i.Available, Name: strings.ToLower(i.Names[i18n.English]), ID: i.ID}
}

func (a itemPosition) compare(b itemPosition) int {
	return cmp.Or(compareBool(a.Unavailable, b.Unavailable), cmp.Compare(a.Name, b.Name), compareID(a.ID, b.ID))
}

// offerPosition orders offers. With no arrangement asked for: best match, then
// as the nearby list. With one: by its lead number first (see Arrange), then
// the same. Order rides along so that a cursor is only honoured for the
// arrangement it was handed out in.
type offerPosition struct {
	Order  Order        `json:"o,omitempty"`
	Lead   float64      `json:"l,omitempty"`
	Rank   int          `json:"r"`
	Shop   shopPosition `json:"s"`
	ItemID uuid.UUID    `json:"i"`
}

func (o Offer) key() offerPosition {
	return offerPosition{Order: o.order, Lead: o.lead, Rank: o.Rank, Shop: o.Shop.key(), ItemID: o.Item.ID}
}

func (a offerPosition) compare(b offerPosition) int {
	return cmp.Or(
		cmp.Compare(a.Lead, b.Lead),
		cmp.Compare(a.Rank, b.Rank),
		a.Shop.compare(b.Shop),
		compareID(a.ItemID, b.ItemID),
	)
}

func compareBool(a, b bool) int {
	switch {
	case a == b:
		return 0
	case b:
		return -1 // false sorts first
	default:
		return 1
	}
}

func compareID(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) }
