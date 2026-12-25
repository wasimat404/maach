package orders

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"

	"maach/services/api/internal/dbgen"
	"maach/services/api/internal/vendors"
)

// Errors placing or changing an order can end in.
var (
	ErrNotFound                 = errors.New("orders: no such order")
	ErrStoreClosed              = errors.New("orders: the store is not taking orders right now")
	ErrBelowMinimum             = errors.New("orders: the cart is below the store's minimum order")
	ErrPaymentMethodUnavailable = errors.New("orders: that payment method cannot be used for this order")
	ErrKeyReused                = errors.New("orders: the idempotency key was already used for a different order")
	ErrInvalidTransition        = errors.New("orders: the order cannot move to that status from where it is")
	ErrTooManyOpenOrders        = errors.New("orders: the customer already has as many unfinished orders as one person may")
	ErrOrderingPaused           = errors.New("orders: too many of the customer's recent orders came to nothing")
)

// An order placed for cash costs the customer nothing until the fish is at
// the door, yet from the moment it is placed it holds the fish: nobody else
// can buy it, and an item it empties leaves the shop's page. These limits are
// what keep that from being a way to shut a shop for the day. They are set
// where no real customer meets them.
const (
	// MaxOpenOrders is how many unfinished orders one customer may have.
	MaxOpenOrders = 3
	// MaxFellThroughPerDay is how many of a customer's orders may be cancelled
	// or declined within a day before they are asked to wait. A store that
	// never answers counts too: without that, placing an order every ten
	// minutes at a shop that is not looking would hold its stock all day.
	MaxFellThroughPerDay = 5
	fellThroughWindow    = 24 * time.Hour
)

// PriceChangedError means the order would have cost something other than
// what the customer was shown, so it was not placed.
type PriceChangedError struct {
	ExpectedPaise, NowPaise int64
}

func (e *PriceChangedError) Error() string {
	return fmt.Sprintf("orders: the total is %d paise, not the %d the customer agreed to", e.NowPaise, e.ExpectedPaise)
}

// errPlacedAlready is how Place's transaction says that the order it was
// about to make exists: a copy of the same request got there first.
var errPlacedAlready = errors.New("orders: this request has already made its order")

// VendorTimeout is how long a store has to answer a new order before the
// platform declines it on the store's behalf, and ReasonVendorTimeout is the
// reason recorded when it does.
const (
	VendorTimeout       = 10 * time.Minute
	ReasonVendorTimeout = "vendor_timeout"
)

// Announcer is told about every order event once it is committed, so that
// whoever is watching the order hears of it. Announcing is best effort: the
// event is already in order_events, which is where watchers read it from.
type Announcer interface {
	Announce(ctx context.Context, orderID uuid.UUID)
}

// Service places orders and moves them through the machine.
type Service struct {
	pool *pgxpool.Pool
	q    *dbgen.Queries
	feed Announcer
	// pageChanged is called with a store's id after something customers see on
	// its public page has changed: an order put an item on or off sale, or a
	// review moved its rating.
	pageChanged func(ctx context.Context, vendorID uuid.UUID)
	// notified is called with the ids of the notifications a step wrote, after
	// the step has committed, so that they can be sent on to people's devices.
	// The inbox already has them; this is only the nudge.
	notified func(ctx context.Context, notificationIDs []uuid.UUID)
	// photos keeps the photographs of reviews.
	photos *Photos
	// counters keeps a rush on one store from filling the pool, and glances
	// keeps it from asking the database the same thing a thousand times.
	counters *counters
	glances  *glances
	log      *zap.Logger
	now      func() time.Time
}

// NewService returns a Service. now is the clock that decides whether a store
// is open; tests set it.
func NewService(
	pool *pgxpool.Pool, feed Announcer,
	pageChanged func(context.Context, uuid.UUID), notified func(context.Context, []uuid.UUID),
	photos *Photos, log *zap.Logger, now func() time.Time,
) *Service {
	return &Service{
		pool: pool, q: dbgen.New(pool), feed: feed, pageChanged: pageChanged, notified: notified,
		photos: photos, counters: newCounters(), glances: newGlances(), log: log, now: now,
	}
}

// Quote prices a cart without ordering anything.
func (s *Service) Quote(ctx context.Context, customerID uuid.UUID, cart Cart) (Quote, error) {
	return quote(ctx, s.q, customerID, cart, s.now(), false)
}

// NewOrder is a cart together with how it will be paid for.
type NewOrder struct {
	Cart          Cart
	PaymentMethod string
	Note          *string
	// IdempotencyKey is the client's name for this attempt. Sending the same
	// order twice under one key creates it once.
	IdempotencyKey string
	// ExpectedTotalPaise is the total the customer was shown when they
	// confirmed. When it is set and the cart now comes to something else,
	// because the store changed a price in between, the order is refused
	// instead of being placed at a total nobody agreed to.
	ExpectedTotalPaise *int64
}

// fingerprint is a hash of everything the customer asked for, in a canonical
// order, so that a retry can be told from a different order sent under the
// same key.
func (o NewOrder) fingerprint() []byte {
	lines := append([]CartLine(nil), o.Cart.Lines...)
	sort.Slice(lines, func(i, j int) bool {
		if c := bytes.Compare(lines[i].VendorItemID[:], lines[j].VendorItemID[:]); c != 0 {
			return c < 0
		}
		return lines[i].CutCode < lines[j].CutCode
	})
	canonical, err := json.Marshal(struct {
		Vendor, Address uuid.UUID
		Lines           []CartLine
		Payment         string
		Note            *string
	}{o.Cart.VendorID, o.Cart.AddressID, lines, o.PaymentMethod, o.Note})
	if err != nil {
		// Unreachable: the struct holds only ids, strings and integers.
		panic(fmt.Sprintf("orders: fingerprint: %v", err))
	}
	sum := sha256.Sum256(canonical)
	return sum[:]
}

// Place creates an order. The second result is false when the order already
// existed, because this is a retry of a request that had succeeded.
//
// Everything happens in one transaction: the listings are locked, priced and
// checked, the stock is taken, and the order, its lines and its first event
// are written. Either all of it happens or none of it does, so a failed order
// never holds stock and two customers can never both buy the last fish.
//
// The transaction begins by locking the customer's own row. One customer's
// orders are thereby placed one at a time, which is what makes the count of
// their unfinished orders, taken next, a number that cannot be raced past.
//
// Before any of that, a cart that plainly cannot be bought is turned away
// without a lock being taken (soldOut): once on arrival, and once more when
// the order's turn comes at the store's counter (counters), since what it
// came for may have gone while it waited.
func (s *Service) Place(ctx context.Context, customerID uuid.UUID, in NewOrder) (Detail, bool, error) {
	hash := in.fingerprint()
	if existing, found, err := s.replay(ctx, customerID, in.IdempotencyKey, hash); err != nil || found {
		return existing, false, err
	}
	if err := s.soldOut(ctx, in.Cart); err != nil {
		return Detail{}, false, err
	}
	leave, err := s.counters.step(ctx, in.Cart.VendorID)
	if err != nil {
		return Detail{}, false, fmt.Errorf("orders: place: %w", err)
	}
	if err := s.soldOut(ctx, in.Cart); err != nil {
		leave()
		return Detail{}, false, err
	}

	var (
		order   dbgen.Order
		soldOut bool
		told    []uuid.UUID
	)
	// Whatever this order does to the stock of what it names, the looks this
	// process has taken at those listings are out of date once it has run.
	named := make([]uuid.UUID, len(in.Cart.Lines))
	for i, line := range in.Cart.Lines {
		named[i] = line.VendorItemID
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		now := s.now()

		if _, err := q.LockUser(ctx, customerID); err != nil {
			return fmt.Errorf("orders: lock customer: %w", err)
		}
		// A copy of this request may have held the lock just now and made the
		// order. That has to be noticed before the limits are applied, or the
		// retry would be refused on account of the very order it is asking for.
		switch _, err := q.GetOrderByIdempotencyKey(ctx, dbgen.GetOrderByIdempotencyKeyParams{
			CustomerID: customerID, IdempotencyKey: in.IdempotencyKey,
		}); {
		case err == nil:
			return errPlacedAlready
		case !errors.Is(err, pgx.ErrNoRows):
			return fmt.Errorf("orders: look up idempotency key: %w", err)
		}
		inHand, err := q.CountOrdersInHand(ctx, dbgen.CountOrdersInHandParams{
			CustomerID: customerID, Since: now.Add(-fellThroughWindow),
		})
		if err != nil {
			return fmt.Errorf("orders: count orders in hand: %w", err)
		}
		switch {
		case inHand.FellThrough >= MaxFellThroughPerDay:
			return ErrOrderingPaused
		case inHand.Unfinished >= MaxOpenOrders:
			return ErrTooManyOpenOrders
		}

		quoted, err := quote(ctx, q, customerID, in.Cart, now, true)
		if err != nil {
			return err
		}
		if want := in.ExpectedTotalPaise; want != nil && *want != quoted.Totals.TotalPaise {
			return &PriceChangedError{ExpectedPaise: *want, NowPaise: quoted.Totals.TotalPaise}
		}
		switch {
		case in.PaymentMethod != PaymentCOD || !quoted.Store.CodEnabled:
			// Cash on delivery is the only way to pay until online payment is
			// switched on, and only at stores that take cash.
			return ErrPaymentMethodUnavailable
		case !quoted.StoreOpen:
			return ErrStoreClosed
		case !quoted.MeetsMinimum:
			return ErrBelowMinimum
		}

		soldOut, err = takeStock(ctx, q, quoted.Lines)
		if err != nil {
			return err
		}

		snapshot, err := json.Marshal(snapshotOf(quoted.Address))
		if err != nil {
			return fmt.Errorf("orders: encode address: %w", err)
		}
		order, err = q.CreateOrder(ctx, dbgen.CreateOrderParams{
			CustomerID: customerID, VendorID: quoted.Store.ID,
			AddressID: quoted.Address.ID, AddressSnapshot: snapshot, DeliveryLocation: quoted.Address.Location,
			// A cash order needs no payment step: it is placed the moment it exists.
			Status: StatusPlaced, PaymentMethod: PaymentCOD, PaymentStatus: PaymentCODDue,
			SubtotalPaise:    int32(quoted.Totals.SubtotalPaise),    //nolint:gosec // bounded by MaxTotalPaise
			CuttingPaise:     int32(quoted.Totals.CuttingPaise),     //nolint:gosec // bounded by MaxTotalPaise
			DeliveryFeePaise: int32(quoted.Totals.DeliveryFeePaise), //nolint:gosec // an int32 column to begin with
			TotalPaise:       int32(quoted.Totals.TotalPaise),       //nolint:gosec // bounded by MaxTotalPaise
			// The rate as it stands today. The order keeps it whatever the
			// shop's rate becomes.
			CommissionBps: quoted.Store.CommissionBps,
			CustomerNote:  in.Note, PlacedAt: &now,
			IdempotencyKey: in.IdempotencyKey, RequestHash: hash,
		})
		if err != nil {
			return err
		}
		if err := writeLines(ctx, q, order.ID, quoted.Lines); err != nil {
			return err
		}
		if _, err := q.CreateOrderEvent(ctx, dbgen.CreateOrderEventParams{
			OrderID: order.ID, ToStatus: StatusPlaced,
			ActorUserID: uuid.NullUUID{UUID: customerID, Valid: true}, ActorRole: RoleCustomer,
		}); err != nil {
			return err
		}
		told, err = notify(ctx, q, notices(order, quoted.Store, StatusPlaced, AsCustomer(customerID), nil))
		return err
	})
	s.glances.forget(in.Cart.VendorID, named)
	// The place at the counter is for the transaction. Telling people about
	// the order, and reading it back for the answer, need no turn.
	leave()
	// Whatever is done from here on is about an order that may exist.
	ctx, done := settled(ctx)
	defer done()

	var pgErr *pgconn.PgError
	if errors.Is(err, errPlacedAlready) || (errors.As(err, &pgErr) && pgErr.ConstraintName == "orders_idempotency_key_per_customer") {
		// The same request arrived twice at once and the other copy won. Its
		// order is the answer to this one too; nothing of ours was kept.
		existing, found, err := s.replay(ctx, customerID, in.IdempotencyKey, hash)
		if err == nil && !found {
			err = errors.New("orders: idempotency key conflict but no order found")
		}
		return existing, false, err
	}
	if err != nil {
		if isOurs(err) {
			return Detail{}, false, err
		}
		return Detail{}, false, fmt.Errorf("orders: place: %w", err)
	}

	s.feed.Announce(ctx, order.ID)
	s.notified(ctx, told)
	if soldOut {
		s.pageChanged(ctx, order.VendorID)
	}
	detail, err := s.Get(ctx, order.ID)
	return detail, true, err
}

// soldOut refuses a cart that cannot be bought as its listings stand, before
// the order's transaction begins. It returns nil for a cart that looks
// buyable, which decides nothing: the transaction looks again, under lock.
//
// It exists for the moment a fish runs out with a crowd still asking for it.
// Inside the transaction every one of them queues for the listing's row lock
// to be told, one at a time, that there is none left: five thousand customers
// after forty kilograms waited up to twenty seconds for that answer. Here the
// listings are read as they are, without a lock and at most a quarter of a
// second ago (glances), and whoever is too late hears so at once and holds
// nobody up.
//
// Reading without the lock can only be wrong in the customer's favour or by a
// moment: stock that is gone by the time the lock is held is caught there,
// and stock a cancelled order has just given back is missed for as long as a
// glance lasts. Fish is never sold on this read.
//
// It speaks up only about listings that are this store's and are there. A
// cart naming anything else has a different thing wrong with it (no such
// store, somebody else's listing), which is for the full check to say.
func (s *Service) soldOut(ctx context.Context, cart Cart) error {
	listings, err := s.glances.at(ctx, s.q, cart)
	if err != nil {
		return err
	}
	for _, line := range cart.Lines {
		if _, listed := listings[line.VendorItemID]; !listed {
			return nil
		}
	}
	var problem *CartError
	if _, err := priceCart(cart, listings, s.now()); errors.As(err, &problem) {
		return problem
	}
	return nil
}

// settledFor bounds what is done about a step after it has committed.
const settledFor = 5 * time.Second

// settled returns the context for what follows a commit: announcing the
// step, and reading the order back for the answer.
//
// It no longer ends when the request does. Once the transaction has
// committed the order is placed, or moved, whatever happens next; a caller
// who ran out of time or hung up in that instant must not be answered as
// though it had failed, when the only thing that failed was reading back
// what succeeded. The reading still has a bound of its own.
func settled(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), settledFor)
}

// replay looks for an order already created under this key. A match with the
// same fingerprint is the order to return; a match with a different one means
// the client reused a key.
func (s *Service) replay(ctx context.Context, customerID uuid.UUID, key string, hash []byte) (Detail, bool, error) {
	existing, err := s.q.GetOrderByIdempotencyKey(ctx, dbgen.GetOrderByIdempotencyKeyParams{CustomerID: customerID, IdempotencyKey: key})
	if errors.Is(err, pgx.ErrNoRows) {
		return Detail{}, false, nil
	}
	if err != nil {
		return Detail{}, false, fmt.Errorf("orders: look up idempotency key: %w", err)
	}
	if !bytes.Equal(existing.RequestHash, hash) {
		return Detail{}, false, ErrKeyReused
	}
	detail, err := s.Get(ctx, existing.ID)
	return detail, true, err
}

// isOurs reports whether err is one of this package's own outcomes, which
// callers match on, as opposed to something that went wrong underneath.
func isOurs(err error) bool {
	var (
		cart  *CartError
		price *PriceChangedError
	)
	if errors.As(err, &cart) || errors.As(err, &price) {
		return true
	}
	for _, known := range []error{
		ErrTooManyOpenOrders, ErrOrderingPaused, ErrOwnStore,
		ErrStoreNotFound, ErrAddressNotFound, ErrOutsideDeliveryArea, ErrOrderTooLarge,
		ErrStoreClosed, ErrBelowMinimum, ErrPaymentMethodUnavailable, ErrKeyReused,
		ErrNotFound, ErrInvalidTransition, ErrNotDelivered, ErrAlreadyReviewed,
		ErrPhotoMissing, ErrPhotoInvalid, ErrTooManyPhotos,
		ErrIssueNotDelivered, ErrIssueTooLate, ErrAlreadyReported, ErrIssueNeedsPhoto, ErrIssueNeedsNote,
		ErrNoIssue, ErrIssueResolved,
		ErrNotCashOrder, ErrCashBeforeDelivery, ErrCashAlreadyRecorded, ErrCashMoreThanDue, ErrCashShortNeedsNote,
	} {
		if errors.Is(err, known) {
			return true
		}
	}
	return false
}

// perItem adds up the grams wanted of each listing across lines (the same fish
// in two cuts is two lines) and returns the listings in id order, which is the
// order every writer locks them in.
func perItem[T any](rows []T, item func(T) uuid.UUID, weight func(T) int32) ([]uuid.UUID, map[uuid.UUID]int32) {
	total := map[uuid.UUID]int32{}
	var ids []uuid.UUID
	for _, r := range rows {
		id := item(r)
		if _, seen := total[id]; !seen {
			ids = append(ids, id)
		}
		total[id] += weight(r)
	}
	sort.Slice(ids, func(i, j int) bool { return bytes.Compare(ids[i][:], ids[j][:]) < 0 })
	return ids, total
}

// takeStock takes the cart's grams out of the store's stock. It reports
// whether any item went off sale as a result.
func takeStock(ctx context.Context, q *dbgen.Queries, lines []Line) (soldOut bool, err error) {
	ids, wanted := perItem(lines, func(l Line) uuid.UUID { return l.VendorItemID }, func(l Line) int32 { return l.QuantityGrams })
	takes := make([]dbgen.TakeStockParams, len(ids))
	for i, id := range ids {
		takes[i] = dbgen.TakeStockParams{ID: id, Grams: wanted[id]}
	}
	// One round trip for all of them. The callback runs once per listing, in
	// order; the first failure is the one reported.
	q.TakeStock(ctx, takes).QueryRow(func(i int, status string, takeErr error) {
		switch {
		case err != nil:
		case errors.Is(takeErr, pgx.ErrNoRows):
			// The listings are locked and were just checked, so this cannot
			// happen; the statement's own guard is what makes that a promise
			// rather than a hope. If it ever fires, fail the order.
			err = fmt.Errorf("orders: stock of item %s ran out under a lock", ids[i])
		case takeErr != nil:
			err = fmt.Errorf("orders: take stock: %w", takeErr)
		default:
			soldOut = soldOut || status != "in_stock"
		}
	})
	return soldOut, err
}

// writeLines stores an order's lines, numbered in the sequence of the cart,
// in one round trip.
func writeLines(ctx context.Context, q *dbgen.Queries, orderID uuid.UUID, lines []Line) error {
	rows := make([]dbgen.CreateOrderItemsParams, len(lines))
	for i, l := range lines {
		rows[i] = dbgen.CreateOrderItemsParams{
			OrderID: orderID, LineNumber: int16(i + 1), //nolint:gosec // a cart has at most MaxLines lines
			VendorItemID: l.VendorItemID, FishNameSnapshot: l.Names, CutCode: l.CutCode,
			QuantityGrams: l.QuantityGrams, PricePerKgPaise: l.PricePerKgPaise,
			CutSurchargePerKgPaise: l.CutSurchargePerKgPaise,
			LineTotalPaise:         int32(l.LineTotalPaise), //nolint:gosec // bounded by MaxTotalPaise
		}
		// What the customer was told the cut leaves and makes goes on the
		// order with the price, so the order keeps saying it.
		rows[i].AfterCutMinPercent, rows[i].AfterCutMaxPercent = l.AfterCutPercent.Ends()
		rows[i].PiecesPerKgMin, rows[i].PiecesPerKgMax = l.PiecesPerKg.Ends()
	}
	var err error
	q.CreateOrderItems(ctx, rows).Exec(func(_ int, lineErr error) {
		if err == nil && lineErr != nil {
			err = fmt.Errorf("orders: write line: %w", lineErr)
		}
	})
	return err
}

// Transition moves an order to a new status. It is the only code that changes
// orders.status after an order exists.
//
// The order row is locked first, so when two people act on one order at the
// same moment (the store accepts as the customer cancels) one of them goes
// first and the other is judged against the result. The move must be an arrow
// of the machine that this actor may follow, and a customer or a store may
// only touch an order that is theirs. Stock an order was holding goes back
// when it is declined or cancelled, and the step is recorded in order_events,
// all in the one transaction.
func (s *Service) Transition(ctx context.Context, orderID uuid.UUID, to string, actor Actor, note *string) (Detail, error) {
	var (
		order    dbgen.Order
		returned bool
		// givenBack is the listings whose fish went back, when any did.
		givenBack []uuid.UUID
		told      []uuid.UUID
	)
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)

		current, err := q.LockOrder(ctx, orderID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		// Someone else's order does not exist as far as this actor can tell.
		if !actor.mayRead(current) {
			return ErrNotFound
		}
		if !mayMove(current.Status, to, actor.Role) {
			return ErrInvalidTransition
		}

		params := dbgen.SetOrderStatusParams{ID: orderID, Status: to, PaymentStatus: paymentAfter(current, to), At: s.now()}
		if to == StatusDeclined {
			params.DeclineReason = note
		}
		order, err = q.SetOrderStatus(ctx, params)
		if err != nil {
			return err
		}

		if givesStockBack(to) {
			items, err := q.ListOrderItems(ctx, []uuid.UUID{orderID})
			if err != nil {
				return err
			}
			ids, grams := perItem(items,
				func(i dbgen.ListOrderItemsRow) uuid.UUID { return i.OrderItem.VendorItemID },
				func(i dbgen.ListOrderItemsRow) int32 { return i.OrderItem.QuantityGrams })
			for _, id := range ids {
				if err := q.ReturnStock(ctx, dbgen.ReturnStockParams{ID: id, Grams: grams[id]}); err != nil {
					return err
				}
			}
			returned, givenBack = true, ids
		}

		// A delivery is one more to work out the store's usual time from.
		if to == StatusDelivered {
			if err := refreshDeliveryTime(ctx, q, order.VendorID, params.At); err != nil {
				return err
			}
		}

		if _, err := q.CreateOrderEvent(ctx, dbgen.CreateOrderEventParams{
			OrderID: orderID, FromStatus: &current.Status, ToStatus: to,
			ActorUserID: uuid.NullUUID{UUID: actor.UserID, Valid: actor.Role != RoleSystem},
			ActorRole:   actor.Role, Note: note,
		}); err != nil {
			return err
		}
		store, err := q.GetVendorByID(ctx, order.VendorID)
		if err != nil {
			return fmt.Errorf("load store for notices: %w", err)
		}
		told, err = notify(ctx, q, notices(order, store, to, actor, note))
		return err
	})
	if err != nil {
		if isOurs(err) {
			return Detail{}, err
		}
		return Detail{}, fmt.Errorf("orders: move %s to %s: %w", orderID, to, err)
	}

	ctx, done := settled(ctx)
	defer done()
	s.feed.Announce(ctx, orderID)
	s.notified(ctx, told)
	if returned {
		s.glances.forget(order.VendorID, givenBack)
		s.pageChanged(ctx, order.VendorID)
	}
	return s.Get(ctx, orderID)
}

// refreshDeliveryTime works out a store's usual delivery time again, inside
// the transaction that has just delivered one more of its orders. The store's
// row is locked first, for the reason it is before its rating is worked out:
// of two deliveries at once, the second must count the first.
func refreshDeliveryTime(ctx context.Context, q *dbgen.Queries, vendorID uuid.UUID, now time.Time) error {
	if err := q.LockVendorFigures(ctx, vendorID); err != nil {
		return err
	}
	return q.RefreshVendorDeliveryTime(ctx, dbgen.RefreshVendorDeliveryTimeParams{
		VendorID: vendorID, AsOf: now, Since: now.Add(-vendors.DeliveryTimeWindow),
		Recent: vendors.DeliveryTimeOrders, Enough: vendors.DeliveryTimeEnough,
	})
}

// paymentAfter is the payment status an order has once it reaches a status.
//
// A cash order that ends before delivery owes nothing. One that is delivered
// still owes its cash: delivering is the shop's word that the fish arrived,
// not that it was paid for, and the two are recorded separately (RecordCash).
func paymentAfter(o dbgen.Order, to string) string {
	if o.PaymentMethod == PaymentCOD && givesStockBack(to) {
		return PaymentVoid
	}
	return o.PaymentStatus
}

// DeclineUnanswered declines orders that a store has not answered within
// VendorTimeout, up to batch of them, and returns how many it declined. It is
// safe to run from several workers at once: each order is decided under its
// own lock, and one that was answered in the meantime is skipped.
//
// An order that cannot be declined does not stop the ones after it. Orders
// come oldest first, so if the first failure ended the sweep, one order that
// keeps failing would head every sweep from then on and nothing on the
// platform would time out again. The first failure is returned once the rest
// have had their turn.
func (s *Service) DeclineUnanswered(ctx context.Context, batch int32) (int, error) {
	ids, err := s.q.ListOrdersAwaitingVendor(ctx, dbgen.ListOrdersAwaitingVendorParams{
		Cutoff: timePtr(s.now().Add(-VendorTimeout)), Batch: batch,
	})
	if err != nil {
		return 0, fmt.Errorf("orders: list unanswered: %w", err)
	}
	reason := ReasonVendorTimeout
	var (
		declined int
		failed   error
	)
	for _, id := range ids {
		_, err := s.Transition(ctx, id, StatusDeclined, System, &reason)
		switch {
		case err == nil:
			declined++
		case errors.Is(err, ErrInvalidTransition):
			// Answered or cancelled between the list and the lock. Nothing to do.
		case ctx.Err() != nil:
			return declined, err
		default:
			s.log.Error("could not decline an unanswered order", zap.String("order_id", id.String()), zap.Error(err))
			if failed == nil {
				failed = err
			}
		}
	}
	return declined, failed
}

func timePtr(t time.Time) *time.Time { return &t }

// Get returns an order with its lines, parties and history. It does not check
// who is asking; GetFor does.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (Detail, error) {
	order, err := s.q.GetOrder(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Detail{}, ErrNotFound
	}
	if err != nil {
		return Detail{}, fmt.Errorf("orders: get: %w", err)
	}
	summaries, err := s.summarise(ctx, []dbgen.Order{order})
	if err != nil {
		return Detail{}, err
	}
	events, err := s.Events(ctx, id, 0)
	if err != nil {
		return Detail{}, err
	}
	return Detail{Summary: summaries[0], Events: events}, nil
}

// GetFor returns an order to someone entitled to see it: the customer who
// placed it, the store it was placed with, or an admin. To anyone else the
// order does not exist.
func (s *Service) GetFor(ctx context.Context, id uuid.UUID, actor Actor) (Detail, error) {
	d, err := s.Get(ctx, id)
	if err != nil {
		return Detail{}, err
	}
	if !actor.mayRead(d.Order) {
		return Detail{}, ErrNotFound
	}
	return d, nil
}

// summarise attaches lines and parties to a page of orders in two queries,
// however many orders there are.
func (s *Service) summarise(ctx context.Context, orders []dbgen.Order) ([]Summary, error) {
	ids := make([]uuid.UUID, len(orders))
	for i, o := range orders {
		ids[i] = o.ID
	}
	items, err := s.q.ListOrderItems(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("orders: list lines: %w", err)
	}
	parties, err := s.q.ListPartiesForOrders(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("orders: list parties: %w", err)
	}

	position := make(map[uuid.UUID]int, len(orders))
	out := make([]Summary, len(orders))
	for i, o := range orders {
		position[o.ID] = i
		out[i] = Summary{Order: o, Items: []dbgen.ListOrderItemsRow{}}
	}
	for _, it := range items {
		at := position[it.OrderItem.OrderID]
		out[at].Items = append(out[at].Items, it)
	}
	now := s.now()
	for _, p := range parties {
		at := position[p.OrderID]
		out[at].Parties = p
		out[at].UsualDeliveryMinutes = vendors.UsualDeliveryMinutes(p.TypicalDeliveryMinutes, p.TypicalDeliveryAsOf, now)
	}
	rows, err := s.q.ListReviewsForOrders(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("orders: list reviews: %w", err)
	}
	reviews, err := s.withPhotos(ctx, rows)
	if err != nil {
		return nil, err
	}
	for i := range reviews {
		out[position[reviews[i].OrderID]].Review = &reviews[i]
	}
	reported, err := s.q.ListIssuesForOrders(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("orders: list reports: %w", err)
	}
	issues, err := s.withIssuePhotos(ctx, reported)
	if err != nil {
		return nil, err
	}
	for i := range issues {
		out[position[issues[i].OrderID]].Issue = &issues[i]
	}
	collections, err := s.q.ListCashCollectionsForOrders(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("orders: list cash collections: %w", err)
	}
	for _, row := range collections {
		cash := cashOf(row)
		out[position[row.OrderID]].Cash = &cash
	}
	return out, nil
}

// MaxBoughtBefore is how many fish "Buy again" may be built from. A screen
// shows a row of them, not a history.
const MaxBoughtBefore = 20

// BoughtBefore returns what a customer has had delivered before, one entry
// per fish, the most recently bought first.
func (s *Service) BoughtBefore(ctx context.Context, customerID uuid.UUID) ([]BoughtBefore, error) {
	rows, err := s.q.ListBoughtBefore(ctx, dbgen.ListBoughtBeforeParams{CustomerID: customerID, MaxFish: MaxBoughtBefore})
	if err != nil {
		return nil, fmt.Errorf("orders: list bought before: %w", err)
	}
	bought := make([]BoughtBefore, len(rows))
	for i, row := range rows {
		bought[i] = BoughtBefore{
			FishID: row.FishID, VendorID: row.VendorID, VendorItemID: row.VendorItemID,
			CutCode: row.CutCode, QuantityGrams: row.QuantityGrams,
		}
		// A delivered order always has the moment it was delivered.
		if row.DeliveredAt != nil {
			bought[i].DeliveredAt = *row.DeliveredAt
		}
	}
	return bought, nil
}

// Events returns an order's history after the event with the given id, oldest
// first. Zero returns all of it.
func (s *Service) Events(ctx context.Context, orderID uuid.UUID, afterID int64) ([]dbgen.OrderEvent, error) {
	events, err := s.q.ListOrderEvents(ctx, dbgen.ListOrderEventsParams{OrderID: orderID, AfterID: afterID})
	if err != nil {
		return nil, fmt.Errorf("orders: list events: %w", err)
	}
	return events, nil
}

// Page is where a list of orders starts and how long it is: newest first,
// from just after the order at Before.
type Page struct {
	Limit  int32
	Before *Position
}

// Position is the place of one order in a newest-first list.
type Position struct {
	CreatedAt time.Time
	ID        uuid.UUID
}

// Filter narrows a list of orders. The zero Filter keeps them all.
type Filter struct {
	// Statuses, when not empty, keeps the orders that are in one of them.
	Statuses []string
	// From and Before bound when the order was made: on or after From, and
	// earlier than Before.
	From, Before *time.Time
	// Search, when not empty, keeps the orders whose number or one of whose
	// fish contains it, whatever the case. Only the customer's list offers it.
	Search string
	// Issue, when not empty, keeps the orders with a problem reported that is
	// in that state: IssueOpen or IssueResolved.
	Issue string
	// Payment, when not empty, keeps the orders in that payment status. The
	// store's and the admin's lists offer it: "delivered, cash not yet
	// recorded" is a list a store works through.
	Payment string
}

// issueStatus is f.Issue as the queries take it: nil for no narrowing.
func (f Filter) issueStatus() *string {
	if f.Issue == "" {
		return nil
	}
	return &f.Issue
}

// paymentStatus is f.Payment as the queries take it: nil for no narrowing.
func (f Filter) paymentStatus() *string {
	if f.Payment == "" {
		return nil
	}
	return &f.Payment
}

// likeEscaper makes text match itself inside a LIKE pattern.
var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// searchPattern is the LIKE pattern for "contains f.Search", or nil for no search.
func (f Filter) searchPattern() *string {
	if f.Search == "" {
		return nil
	}
	pattern := "%" + likeEscaper.Replace(f.Search) + "%"
	return &pattern
}

func (p Page) before() (*time.Time, uuid.NullUUID) {
	if p.Before == nil {
		return nil, uuid.NullUUID{}
	}
	return &p.Before.CreatedAt, uuid.NullUUID{UUID: p.Before.ID, Valid: true}
}

// ListForCustomer returns the orders a customer has placed.
func (s *Service) ListForCustomer(ctx context.Context, customerID uuid.UUID, f Filter, p Page) ([]Summary, error) {
	at, id := p.before()
	rows, err := s.q.ListOrdersForCustomer(ctx, dbgen.ListOrdersForCustomerParams{
		CustomerID: customerID, Statuses: f.Statuses, SearchPattern: f.searchPattern(),
		MadeFrom: f.From, MadeBefore: f.Before, IssueStatus: f.issueStatus(),
		BeforeCreatedAt: at, BeforeID: id, PageLimit: p.Limit,
	})
	if err != nil {
		return nil, fmt.Errorf("orders: list for customer: %w", err)
	}
	return s.summarise(ctx, rows)
}

// ListForVendor returns a store's orders.
func (s *Service) ListForVendor(ctx context.Context, vendorID uuid.UUID, f Filter, p Page) ([]Summary, error) {
	at, id := p.before()
	rows, err := s.q.ListOrdersForVendor(ctx, dbgen.ListOrdersForVendorParams{
		VendorID: vendorID, Statuses: f.Statuses, MadeFrom: f.From, MadeBefore: f.Before,
		IssueStatus: f.issueStatus(), PaymentStatus: f.paymentStatus(),
		BeforeCreatedAt: at, BeforeID: id, PageLimit: p.Limit,
	})
	if err != nil {
		return nil, fmt.Errorf("orders: list for vendor: %w", err)
	}
	return s.summarise(ctx, rows)
}

// ListForAdmin returns orders across the platform, or one store's.
func (s *Service) ListForAdmin(ctx context.Context, vendorID uuid.NullUUID, f Filter, p Page) ([]Summary, error) {
	at, id := p.before()
	var (
		rows []dbgen.Order
		err  error
	)
	if issue := f.issueStatus(); issue != nil {
		// The queue of reported problems starts from the reports, not from
		// every order there has ever been.
		rows, err = s.q.ListOrdersWithIssueForAdmin(ctx, dbgen.ListOrdersWithIssueForAdminParams{
			IssueStatus: *issue, PaymentStatus: f.paymentStatus(),
			VendorID: vendorID, Statuses: f.Statuses, MadeFrom: f.From, MadeBefore: f.Before,
			BeforeCreatedAt: at, BeforeID: id, PageLimit: p.Limit,
		})
	} else {
		rows, err = s.q.ListOrdersForAdmin(ctx, dbgen.ListOrdersForAdminParams{
			VendorID: vendorID, Statuses: f.Statuses, MadeFrom: f.From, MadeBefore: f.Before,
			PaymentStatus:   f.paymentStatus(),
			BeforeCreatedAt: at, BeforeID: id, PageLimit: p.Limit,
		})
	}
	if err != nil {
		return nil, fmt.Errorf("orders: list for admin: %w", err)
	}
	return s.summarise(ctx, rows)
}
