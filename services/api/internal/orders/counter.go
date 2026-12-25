package orders

import (
	"context"
	"sync"

	"github.com/google/uuid"
)

// atOneCounter is how many orders for one store this process has inside the
// database at a time.
//
// It is small on purpose. Orders for different fish at one store do not wait
// on each other, and four at once is more than a stall's counter serves in
// any ordinary minute; orders for the same fish take turns at its row
// whatever this number is. What it bounds is the other kind of minute.
const atOneCounter = 4

// counters is the queue at each store's counter.
//
// Without it, a rush on one fish is a queue inside the database: every order
// holds a connection while it waits for the fish's row, the pool has fourteen
// connections, and once they are all waiting at one stall nobody can order
// from any other, read their orders or even be told the API is healthy.
//
// With it the queue is here, in memory, where waiting costs a goroutine and
// nothing else. And an order that reaches the front looks at the stall again
// before it goes in (Service.soldOut): if the fish went while it waited it
// leaves at once, having never touched the row that everyone ahead of it was
// queueing for.
//
// The limit is per process. A store's orders arriving at several pods are
// bounded by each, which is the bound that matters: it is each pod's own pool
// that a rush would otherwise fill.
type counters struct {
	mu     sync.Mutex
	queues map[uuid.UUID]*queue
}

type queue struct {
	places chan struct{}
	// waiting counts everyone at this counter or in line for it, so that the
	// counter can be put away when the last of them leaves.
	waiting int
}

func newCounters() *counters {
	return &counters{queues: make(map[uuid.UUID]*queue)}
}

// step waits for a place at the store's counter. The caller must call leave
// when it is done. It fails only if ctx ends first, with ctx's error.
func (c *counters) step(ctx context.Context, store uuid.UUID) (leave func(), err error) {
	c.mu.Lock()
	q, open := c.queues[store]
	if !open {
		q = &queue{places: make(chan struct{}, atOneCounter)}
		c.queues[store] = q
	}
	q.waiting++
	c.mu.Unlock()

	gone := func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		if q.waiting--; q.waiting == 0 {
			delete(c.queues, store)
		}
	}
	select {
	case q.places <- struct{}{}:
		return func() { <-q.places; gone() }, nil
	case <-ctx.Done():
		gone()
		return nil, ctx.Err()
	}
}
