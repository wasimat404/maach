package orders

import (
	"context"
	"sync"

	"github.com/google/uuid"
	goredis "github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

// Hub tells whoever is watching an order that it has something new. A watcher
// may be connected to any API process and the change may be made on any other,
// so the word travels through one Redis channel that every process listens to.
//
// The message is only a nudge: it carries the order's id and nothing else.
// A watcher that is nudged reads the new events from order_events, which
// remains the one record of what happened. A lost nudge therefore costs a
// short delay (watchers also look on a timer) and never a wrong answer.
type Hub struct {
	rdb     *goredis.Client
	channel string
	log     *zap.Logger

	mu       sync.Mutex
	watchers map[uuid.UUID]map[chan struct{}]struct{}
	perUser  map[uuid.UUID]int

	ready chan struct{}
	// closed is closed when Run returns, so that open streams end with it.
	closed chan struct{}
}

// MaxStreamsPerUser is how many orders one account may watch live at a time on
// one process. A person has a handful of tabs at most; anything beyond that is
// a script holding connections open.
const MaxStreamsPerUser = 5

// NewHub returns a Hub. namespace keeps processes that share a Redis but not a
// database (the tests) from hearing each other.
func NewHub(rdb *goredis.Client, namespace string, log *zap.Logger) *Hub {
	return &Hub{
		rdb:      rdb,
		channel:  namespace + "orders:changed",
		log:      log,
		watchers: map[uuid.UUID]map[chan struct{}]struct{}{},
		perUser:  map[uuid.UUID]int{},
		ready:    make(chan struct{}),
		closed:   make(chan struct{}),
	}
}

// Announce tells every process that an order has a new event.
func (h *Hub) Announce(ctx context.Context, orderID uuid.UUID) {
	// The change is committed whether or not the caller's request is still
	// alive, so the nudge goes out regardless of that request's fate.
	if err := h.rdb.Publish(context.WithoutCancel(ctx), h.channel, orderID.String()).Err(); err != nil {
		h.log.Warn("order announcement not sent; watchers will catch up on their timer",
			zap.String("order_id", orderID.String()), zap.Error(err))
	}
}

// Run relays announcements to this process's watchers until ctx is done. The
// Redis client reconnects and resubscribes by itself if the connection drops.
func (h *Hub) Run(ctx context.Context) {
	defer close(h.closed)
	sub := h.rdb.Subscribe(ctx, h.channel)
	defer func() { _ = sub.Close() }()

	// Subscribe returns before Redis has confirmed; Receive waits for that.
	if _, err := sub.Receive(ctx); err != nil {
		h.log.Warn("order hub could not subscribe yet; the client will keep trying", zap.Error(err))
	} else {
		close(h.ready)
	}
	messages := sub.Channel()
	for {
		select {
		case <-ctx.Done():
			return
		case msg, ok := <-messages:
			if !ok {
				return
			}
			if id, err := uuid.Parse(msg.Payload); err == nil {
				h.wake(id)
			}
		}
	}
}

// Ready is closed once the hub is subscribed, after which no announcement is
// missed. Tests wait for it; production does not need to, because watchers
// also look on a timer.
func (h *Hub) Ready() <-chan struct{} { return h.ready }

func (h *Hub) wake(orderID uuid.UUID) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.watchers[orderID] {
		// A watcher that has not yet acted on the last nudge does not need a
		// second one: it will read everything new when it looks.
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

// Watch registers a watcher of one order on behalf of a user. The channel
// receives a value whenever the order may have new events. stop must be called
// when the watcher leaves. ok is false if the user is already watching as many
// orders as one account may.
func (h *Hub) Watch(userID, orderID uuid.UUID) (nudges <-chan struct{}, stop func(), ok bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.perUser[userID] >= MaxStreamsPerUser {
		return nil, nil, false
	}
	h.perUser[userID]++

	ch := make(chan struct{}, 1)
	if h.watchers[orderID] == nil {
		h.watchers[orderID] = map[chan struct{}]struct{}{}
	}
	h.watchers[orderID][ch] = struct{}{}

	var once sync.Once
	stop = func() {
		once.Do(func() {
			h.mu.Lock()
			defer h.mu.Unlock()
			delete(h.watchers[orderID], ch)
			if len(h.watchers[orderID]) == 0 {
				delete(h.watchers, orderID)
			}
			if h.perUser[userID]--; h.perUser[userID] == 0 {
				delete(h.perUser, userID)
			}
		})
	}
	return ch, stop, true
}

// Closed is closed when the hub has stopped, which is when the process is
// shutting down.
func (h *Hub) Closed() <-chan struct{} { return h.closed }
