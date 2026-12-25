package orders

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"golang.org/x/sync/singleflight"

	"maach/services/api/internal/dbgen"
)

// glanceFor is how long a look at a cart's listings is good for.
//
// It is the price of the shortcut in Service.soldOut, paid in one direction
// only. A cart that looks buyable is checked again under lock, so a stale
// "there is some" costs nothing. A stale "there is none" turns a customer
// away from fish that came back within the last quarter of a second, because
// an order for it was cancelled; they are no worse off than if they had
// pressed the button that much earlier.
const glanceFor = 250 * time.Millisecond

// glances remembers, for a moment, what a store's listings looked like
// without a lock on them.
//
// When a fish runs out with a crowd asking for it, every one of them is
// asking the same question about the same row. Asked of the database each
// time, that is thousands of identical reads queueing for a handful of
// connections to learn one fact. Here the first to ask reads it, everyone who
// asks while it is being read waits for that read, and everyone in the next
// quarter of a second is told what it found.
//
// A look is forgotten early when this process itself changes the listing's
// stock, by placing an order or by giving one's fish back, so a pod never
// answers from a look it knows to be out of date. What another pod did is
// learned when the look runs out.
type glances struct {
	reads singleflight.Group
	mu    sync.Mutex
	seen  map[glanceKey]glance
}

// glanceKey is a listing as a cart names it: an item, at the store the cart
// says it is from. A cart that names another store's item must not be
// answered from that store's look at it.
type glanceKey struct {
	store, item uuid.UUID
}

type glance struct {
	listing *listing
	at      time.Time
}

func newGlances() *glances {
	return &glances{seen: make(map[glanceKey]glance)}
}

// rememberedGlances is past how many remembered looks the dead ones are swept
// out. A look is one listing and is dead after glanceFor, so this only
// matters to a process asked about thousands of different listings a second.
const rememberedGlances = 4096

// at returns the listings cart names as they stood within the last glanceFor.
// A listing that is not there, or is another store's, is absent from the
// result. What is returned is shared: callers must not modify it.
func (g *glances) at(ctx context.Context, q *dbgen.Queries, cart Cart) (map[uuid.UUID]*listing, error) {
	listings := make(map[uuid.UUID]*listing, len(cart.Lines))
	unseen := Cart{VendorID: cart.VendorID}
	now := time.Now()
	g.mu.Lock()
	for _, line := range cart.Lines {
		if _, have := listings[line.VendorItemID]; have {
			continue
		}
		if seen, ok := g.seen[glanceKey{cart.VendorID, line.VendorItemID}]; ok && now.Sub(seen.at) < glanceFor {
			listings[line.VendorItemID] = seen.listing
		} else if !slices.ContainsFunc(unseen.Lines, func(l CartLine) bool { return l.VendorItemID == line.VendorItemID }) {
			unseen.Lines = append(unseen.Lines, line)
		}
	}
	g.mu.Unlock()
	if len(unseen.Lines) == 0 {
		return listings, nil
	}

	ids := make([]string, len(unseen.Lines))
	for i, l := range unseen.Lines {
		ids[i] = l.VendorItemID.String()
	}
	slices.Sort(ids)
	v, err, _ := g.reads.Do(cart.VendorID.String()+"/"+strings.Join(ids, ","), func() (any, error) {
		// The read serves everyone waiting on it, so it does not end because
		// the customer whose request started it hung up.
		readCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		read, err := loadItems(readCtx, q, unseen, false)
		if err != nil {
			return nil, err
		}
		now := time.Now()
		g.mu.Lock()
		defer g.mu.Unlock()
		if len(g.seen) >= rememberedGlances {
			for k, old := range g.seen {
				if now.Sub(old.at) >= glanceFor {
					delete(g.seen, k)
				}
			}
		}
		for id, l := range read {
			g.seen[glanceKey{cart.VendorID, id}] = glance{listing: l, at: now}
		}
		return read, nil
	})
	if err != nil {
		return nil, err
	}
	for id, l := range v.(map[uuid.UUID]*listing) {
		listings[id] = l
	}
	return listings, nil
}

// forget drops the looks at some of a store's listings: their stock has just
// been changed by this process, and the next customer should be told so.
func (g *glances) forget(store uuid.UUID, items []uuid.UUID) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, item := range items {
		delete(g.seen, glanceKey{store, item})
	}
}
