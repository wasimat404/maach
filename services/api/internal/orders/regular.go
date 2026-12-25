package orders

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"go.uber.org/zap"

	"maach/services/api/internal/dbgen"
	"maach/services/api/internal/vendors"
)

// A regular order is an order the customer wants placed for them on chosen
// days of the week. This file is the customer's side of it (setting one up,
// changing it, ending it) and the worker's (placing the ones that are due).

// Limits on regular orders.
const (
	// MaxRegularOrders is how many one customer may have that are not ended.
	MaxRegularOrders = 5
	// RegularEarliestMinute and RegularLatestMinute bound the time of day one
	// may be placed at, in minutes after midnight in India: from six in the
	// morning to eight in the evening, on the half hour.
	RegularEarliestMinute = 6 * 60
	RegularLatestMinute   = 20 * 60
	RegularMinuteStep     = 30
	// RegularGrace is how long after its time a regular order may still be
	// placed. A shop that opens a little late still gets the order; fish
	// asked for at seven is not sent for at noon.
	RegularGrace = time.Hour
	// regularRunsShown is how many past days are returned with a regular order.
	regularRunsShown = 7
)

// Where a regular order stands.
const (
	RegularActive = "active"
	RegularPaused = "paused"
	RegularEnded  = "ended"
)

// What happened on a day a regular order came due.
const (
	RunPlaced  = "placed"
	RunSkipped = "skipped"
)

// Why a day was skipped.
const (
	SkipStoreClosed        = "store_closed"
	SkipUnavailable        = "unavailable"
	SkipPriceAboveLimit    = "price_above_limit"
	SkipBelowMinimum       = "below_minimum"
	SkipOutsideArea        = "outside_delivery_area"
	SkipAddressRemoved     = "address_removed"
	SkipPaymentUnavailable = "payment_unavailable"
	SkipTooManyOpenOrders  = "too_many_open_orders"
	SkipOrderingPaused     = "ordering_paused"
	// SkipMissed means nothing was wrong with the order: it was not placed at
	// its time because the worker was not running, and it is too late now.
	SkipMissed = "missed"
)

// Setting up or changing a regular order: why it can be refused.
var (
	ErrRegularNotFound = errors.New("orders: no such regular order")
	ErrTooManyRegular  = errors.New("orders: the customer has as many regular orders as one person may")
	ErrRegularEnded    = errors.New("orders: the regular order has been ended")
	// ErrRegularSchedule means the days or the time of day are not ones a
	// regular order can have.
	ErrRegularSchedule = errors.New("orders: not days and a time a regular order can be placed at")
)

// NewRegular is what a customer asks for when setting up a regular order.
type NewRegular struct {
	Cart Cart
	// Weekdays are the days it is placed on, 0 for Sunday to 6 for Saturday.
	Weekdays []int16
	// PlaceAtMinute is the time of day, in minutes after midnight in India.
	PlaceAtMinute int16
	// MaxTotalPaise, if set, is the most a day's order may cost.
	MaxTotalPaise *int32
}

// RegularChange is what a customer may change about a regular order. A nil
// field is left as it is.
type RegularChange struct {
	Weekdays      []int16
	PlaceAtMinute *int16
	// SetMaxTotal says MaxTotalPaise was sent, which is how nil clears it.
	SetMaxTotal   bool
	MaxTotalPaise *int32
	// Status is RegularActive or RegularPaused.
	Status *string
}

// Regular is a regular order with its lines, the two places it is between
// and its last few days.
type Regular struct {
	dbgen.RegularOrder
	Items   []dbgen.ListRegularOrderItemsRow
	Parties dbgen.ListRegularOrderPartiesRow
	Runs    []dbgen.ListRecentRegularOrderRunsRow
	// NextOn is the next day it will be placed on, nil unless it is active.
	NextOn *time.Time
}

// calendarDay is the day t falls on in India, as the midnight of that date in
// UTC: the form a date column is read and written in.
func calendarDay(t time.Time) time.Time {
	y, m, d := t.In(vendors.IST).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// minuteOfDay is how far into its day in India t is.
func minuteOfDay(t time.Time) int16 {
	local := t.In(vendors.IST)
	return int16(local.Hour()*60 + local.Minute()) //nolint:gosec // at most 1439
}

// firstDay is the first day a regular order placed at a given time of day can
// be placed on, as of now: today if that time has not yet come, otherwise
// tomorrow. It is worked out when one is set up, and again whenever its
// schedule changes or it is started again, so that neither ever makes an
// order appear at once for a time of day that has already gone by.
func firstDay(now time.Time, placeAtMinute int16) time.Time {
	today := calendarDay(now)
	if minuteOfDay(now) < placeAtMinute {
		return today
	}
	return today.AddDate(0, 0, 1)
}

// nextDay is the next day on or after from that is one of weekdays.
func nextDay(from time.Time, weekdays []int16) time.Time {
	for day := from; ; day = day.AddDate(0, 0, 1) {
		if slices.Contains(weekdays, int16(day.Weekday())) { //nolint:gosec // a weekday is 0 to 6
			return day
		}
	}
}

// schedule checks the days and the time of day and returns the days in order.
func schedule(weekdays []int16, placeAtMinute int16) ([]int16, error) {
	days := slices.Clone(weekdays)
	slices.Sort(days)
	if len(days) == 0 || len(slices.Compact(slices.Clone(days))) != len(days) || days[0] < 0 || days[len(days)-1] > 6 {
		return nil, ErrRegularSchedule
	}
	if placeAtMinute < RegularEarliestMinute || placeAtMinute > RegularLatestMinute || placeAtMinute%RegularMinuteStep != 0 {
		return nil, ErrRegularSchedule
	}
	return days, nil
}

// CreateRegular sets up a regular order from a cart. The cart is priced as it
// would be for an order today, and everything that would stop that order for
// good stops this: a shop that does not deliver to the address, a fish it
// does not sell, a cart under its minimum, no cash on delivery. That the shop
// is closed at this moment does not matter.
func (s *Service) CreateRegular(ctx context.Context, customerID uuid.UUID, in NewRegular) (Regular, error) {
	days, err := schedule(in.Weekdays, in.PlaceAtMinute)
	if err != nil {
		return Regular{}, err
	}
	quoted, err := s.Quote(ctx, customerID, in.Cart)
	if err != nil {
		return Regular{}, err
	}
	switch {
	case !quoted.MeetsMinimum:
		return Regular{}, ErrBelowMinimum
	case !quoted.Store.CodEnabled:
		return Regular{}, ErrPaymentMethodUnavailable
	}

	var created dbgen.RegularOrder
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		// The customer's row is locked as it is when they place an order, so
		// that the count below cannot be raced past by a second request.
		if _, err := q.LockUser(ctx, customerID); err != nil {
			return err
		}
		live, err := q.CountLiveRegularOrders(ctx, customerID)
		if err != nil {
			return err
		}
		if live >= MaxRegularOrders {
			return ErrTooManyRegular
		}
		created, err = q.CreateRegularOrder(ctx, dbgen.CreateRegularOrderParams{
			CustomerID: customerID, VendorID: in.Cart.VendorID, AddressID: in.Cart.AddressID,
			Weekdays: days, PlaceAtMinute: in.PlaceAtMinute, MaxTotalPaise: in.MaxTotalPaise,
			StartsOn: firstDay(s.now(), in.PlaceAtMinute),
		})
		if err != nil {
			return err
		}
		rows := make([]dbgen.AddRegularOrderItemsParams, len(in.Cart.Lines))
		for i, l := range in.Cart.Lines {
			rows[i] = dbgen.AddRegularOrderItemsParams{
				RegularOrderID: created.ID, LineNumber: int16(i + 1), //nolint:gosec // a cart has at most MaxLines lines
				VendorItemID: l.VendorItemID, CutCode: l.CutCode, QuantityGrams: l.QuantityGrams,
			}
		}
		var lineErr error
		q.AddRegularOrderItems(ctx, rows).Exec(func(_ int, err error) {
			if lineErr == nil && err != nil {
				lineErr = err
			}
		})
		return lineErr
	})
	if errors.Is(err, ErrTooManyRegular) {
		return Regular{}, err
	}
	if err != nil {
		return Regular{}, fmt.Errorf("orders: set up a regular order: %w", err)
	}
	return s.regular(ctx, created)
}

// ListRegular returns a customer's regular orders that are not ended, newest first.
func (s *Service) ListRegular(ctx context.Context, customerID uuid.UUID) ([]Regular, error) {
	rows, err := s.q.ListRegularOrders(ctx, customerID)
	if err != nil {
		return nil, fmt.Errorf("orders: list regular orders: %w", err)
	}
	return s.regulars(ctx, rows)
}

// GetRegular returns one of a customer's regular orders. Someone else's does
// not exist as far as they can tell.
func (s *Service) GetRegular(ctx context.Context, customerID, id uuid.UUID) (Regular, error) {
	row, err := s.q.GetRegularOrder(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && row.CustomerID != customerID) {
		return Regular{}, ErrRegularNotFound
	}
	if err != nil {
		return Regular{}, fmt.Errorf("orders: get regular order %s: %w", id, err)
	}
	return s.regular(ctx, row)
}

// ChangeRegular changes the days, the time of day, the price limit or whether
// a regular order is running. Whatever changes, the first day it can next be
// placed on is worked out afresh: starting one again at ten, or moving its
// time from seven to nine at half past nine, must not place an order then and
// there.
func (s *Service) ChangeRegular(ctx context.Context, customerID, id uuid.UUID, change RegularChange) (Regular, error) {
	var changed dbgen.RegularOrder
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		current, err := q.LockRegularOrder(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && current.CustomerID != customerID) {
			return ErrRegularNotFound
		}
		if err != nil {
			return err
		}
		if current.Status == RegularEnded {
			return ErrRegularEnded
		}

		weekdays, minute := current.Weekdays, current.PlaceAtMinute
		if change.Weekdays != nil {
			weekdays = change.Weekdays
		}
		if change.PlaceAtMinute != nil {
			minute = *change.PlaceAtMinute
		}
		days, err := schedule(weekdays, minute)
		if err != nil {
			return err
		}
		starts := firstDay(s.now(), minute)
		changed, err = q.UpdateRegularOrder(ctx, dbgen.UpdateRegularOrderParams{
			ID: id, Weekdays: days, PlaceAtMinute: &minute,
			SetMaxTotal: change.SetMaxTotal, MaxTotalPaise: change.MaxTotalPaise,
			Status: change.Status, StartsOn: &starts,
		})
		return err
	})
	switch {
	case errors.Is(err, ErrRegularNotFound), errors.Is(err, ErrRegularEnded), errors.Is(err, ErrRegularSchedule):
		return Regular{}, err
	case err != nil:
		return Regular{}, fmt.Errorf("orders: change regular order %s: %w", id, err)
	}
	return s.regular(ctx, changed)
}

// EndRegular ends a regular order for good. Its past days stay on record.
// Ending one that is ended already changes nothing.
func (s *Service) EndRegular(ctx context.Context, customerID, id uuid.UUID) error {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		current, err := q.LockRegularOrder(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && current.CustomerID != customerID) {
			return ErrRegularNotFound
		}
		if err != nil {
			return err
		}
		ended := RegularEnded
		_, err = q.UpdateRegularOrder(ctx, dbgen.UpdateRegularOrderParams{ID: id, Status: &ended})
		return err
	})
	if err != nil && !errors.Is(err, ErrRegularNotFound) {
		return fmt.Errorf("orders: end regular order %s: %w", id, err)
	}
	return err
}

func (s *Service) regular(ctx context.Context, row dbgen.RegularOrder) (Regular, error) {
	all, err := s.regulars(ctx, []dbgen.RegularOrder{row})
	if err != nil {
		return Regular{}, err
	}
	return all[0], nil
}

// regulars attaches lines, places and recent days to some regular orders in
// three queries, however many there are.
func (s *Service) regulars(ctx context.Context, rows []dbgen.RegularOrder) ([]Regular, error) {
	out := make([]Regular, len(rows))
	at := make(map[uuid.UUID]int, len(rows))
	ids := make([]uuid.UUID, len(rows))
	now := s.now()
	for i, row := range rows {
		out[i] = Regular{
			RegularOrder: row, Items: []dbgen.ListRegularOrderItemsRow{}, Runs: []dbgen.ListRecentRegularOrderRunsRow{},
		}
		if row.Status == RegularActive {
			// starts_on is never in the past for long: it is moved forward
			// whenever the order is changed. The later of it and today's
			// first possible day is where to count from.
			from := firstDay(now, row.PlaceAtMinute)
			if row.StartsOn.After(from) {
				from = row.StartsOn
			}
			next := nextDay(from, row.Weekdays)
			out[i].NextOn = &next
		}
		at[row.ID], ids[i] = i, row.ID
	}
	if len(rows) == 0 {
		return out, nil
	}
	items, err := s.q.ListRegularOrderItems(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("orders: list regular order lines: %w", err)
	}
	for _, it := range items {
		i := at[it.RegularOrderItem.RegularOrderID]
		out[i].Items = append(out[i].Items, it)
	}
	parties, err := s.q.ListRegularOrderParties(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("orders: list regular order places: %w", err)
	}
	for _, p := range parties {
		out[at[p.RegularOrderID]].Parties = p
	}
	runs, err := s.q.ListRecentRegularOrderRuns(ctx, dbgen.ListRecentRegularOrderRunsParams{RegularOrderIds: ids, Each: regularRunsShown})
	if err != nil {
		return nil, fmt.Errorf("orders: list regular order days: %w", err)
	}
	for _, run := range runs {
		i := at[run.RegularOrderID]
		out[i].Runs = append(out[i].Runs, run)
	}
	return out, nil
}

// regularKey is the idempotency key a regular order's order for a day is
// placed under. However many workers place it, and however many times, the
// day gets one order.
func regularKey(id uuid.UUID, day time.Time) string {
	return "regular-" + id.String() + "-" + day.Format("20060102")
}

// PlaceDueRegularOrders places every regular order whose time has come today
// and that has not been dealt with yet, a batch at a time. It is the worker's
// to call, about once a minute; any number of workers may call it at once.
//
// One order failing does not stop the rest: what went wrong is logged, and
// the order is tried again on the next call until its time is too long gone.
func (s *Service) PlaceDueRegularOrders(ctx context.Context, batch int32) error {
	now := s.now()
	today, minute := calendarDay(now), minuteOfDay(now)
	after := dbgen.ListDueRegularOrdersParams{
		MinuteNow: minute, Weekday: int16(today.Weekday()), Today: today, Batch: batch, //nolint:gosec // a weekday is 0 to 6
		// Before every time of day there is.
		AfterMinute: -1,
	}
	for ctx.Err() == nil {
		due, err := s.q.ListDueRegularOrders(ctx, after)
		if err != nil {
			return fmt.Errorf("orders: list due regular orders: %w", err)
		}
		for _, r := range due {
			if err := s.placeRegular(ctx, r, today, minute); err != nil {
				s.log.Error("could not deal with a regular order; it will be tried again",
					zap.String("regular_order_id", r.ID.String()), zap.Error(err))
			}
			after.AfterMinute, after.AfterID = r.PlaceAtMinute, r.ID
		}
		if len(due) < int(batch) {
			return nil
		}
	}
	return ctx.Err()
}

// placeRegular deals with one regular order on the day it is due: it places
// the order, or writes down why it did not, or leaves it for the next call
// because what is in the way may pass (the shop is not open yet).
func (s *Service) placeRegular(ctx context.Context, r dbgen.RegularOrder, today time.Time, minute int16) error {
	late := time.Duration(minute-r.PlaceAtMinute)*time.Minute > RegularGrace

	items, err := s.q.ListRegularOrderItems(ctx, []uuid.UUID{r.ID})
	if err != nil {
		return err
	}
	cart := Cart{VendorID: r.VendorID, AddressID: r.AddressID, Lines: make([]CartLine, len(items))}
	for i, it := range items {
		line := it.RegularOrderItem
		cart.Lines[i] = CartLine{VendorItemID: line.VendorItemID, CutCode: line.CutCode, QuantityGrams: line.QuantityGrams}
	}

	// The shop's name is read on its own, because the customer is told it
	// even when the cart can no longer be priced.
	parties, err := s.q.ListRegularOrderParties(ctx, []uuid.UUID{r.ID})
	if err != nil || len(parties) != 1 {
		return fmt.Errorf("load the shop of regular order %s: %w", r.ID, err)
	}
	shop := parties[0].VendorName

	// Today's order may exist already: this worker placed it and went down
	// before writing the day up, or another worker is a step ahead. Looking
	// first matters because the order itself changes what a fresh look at
	// the shop would say. It may have taken the last of the fish, and then
	// pricing the cart again says "sold out" of an order that was placed.
	switch placed, err := s.orderOfTheDay(ctx, s.q, r, today); {
	case err != nil:
		return err
	case placed != nil:
		return s.recordRun(ctx, r, today, run{order: placed, shop: shop})
	}

	quoted, err := s.Quote(ctx, r.CustomerID, cart)
	if reason := skipReason(err); reason != "" {
		return s.recordRun(ctx, r, today, run{reason: reason, shop: shop})
	}
	if err != nil {
		return err
	}
	switch {
	case late && quoted.StoreOpen:
		// Nothing was in the way but us.
		return s.recordRun(ctx, r, today, run{reason: SkipMissed, shop: shop})
	case late:
		return s.recordRun(ctx, r, today, run{reason: SkipStoreClosed, shop: shop})
	case !quoted.StoreOpen:
		return nil // It may open yet.
	case !quoted.MeetsMinimum:
		return s.recordRun(ctx, r, today, run{reason: SkipBelowMinimum, shop: shop})
	case !quoted.Store.CodEnabled:
		return s.recordRun(ctx, r, today, run{reason: SkipPaymentUnavailable, shop: shop})
	case r.MaxTotalPaise != nil && quoted.Totals.TotalPaise > int64(*r.MaxTotalPaise):
		return s.recordRun(ctx, r, today, run{
			reason: SkipPriceAboveLimit, shop: shop, totalPaise: quoted.Totals.TotalPaise, limitPaise: int64(*r.MaxTotalPaise),
		})
	}

	// The total just quoted is the one the limit was checked against, so it
	// is the one the order must be placed at.
	total := quoted.Totals.TotalPaise
	placed, _, err := s.Place(ctx, r.CustomerID, NewOrder{
		Cart: cart, PaymentMethod: PaymentCOD, IdempotencyKey: regularKey(r.ID, today), ExpectedTotalPaise: &total,
	})
	var priceMoved *PriceChangedError
	switch {
	case errors.As(err, &priceMoved), errors.Is(err, ErrStoreClosed), errors.Is(err, ErrKeyReused):
		// A price changed or the shop shut between the quote and the order,
		// or another worker placed today's at a different price a moment
		// ago. The next call sees how things stand.
		return nil
	case skipReason(err) != "":
		return s.recordRun(ctx, r, today, run{reason: skipReason(err), shop: shop})
	case err != nil:
		return err
	}
	return s.recordRun(ctx, r, today, run{order: &placed.Order, shop: shop})
}

// skipReason is why a day is skipped for good, given what pricing or placing
// its order said; empty if the error is not one of those.
func skipReason(err error) string {
	var cart *CartError
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ErrAddressNotFound):
		return SkipAddressRemoved
	case errors.Is(err, ErrOutsideDeliveryArea):
		return SkipOutsideArea
	case errors.Is(err, ErrStoreNotFound), errors.Is(err, ErrOrderTooLarge), errors.Is(err, ErrOwnStore), errors.As(err, &cart):
		return SkipUnavailable
	case errors.Is(err, ErrBelowMinimum):
		return SkipBelowMinimum
	case errors.Is(err, ErrPaymentMethodUnavailable):
		return SkipPaymentUnavailable
	case errors.Is(err, ErrTooManyOpenOrders):
		return SkipTooManyOpenOrders
	case errors.Is(err, ErrOrderingPaused):
		return SkipOrderingPaused
	}
	return ""
}

// run is what happened on a day: the order that was placed, or the reason
// none was, with what the customer is told about it.
type run struct {
	order  *dbgen.Order
	reason string
	// shop is the shop's name.
	shop string
	// totalPaise and limitPaise are set for SkipPriceAboveLimit.
	totalPaise, limitPaise int64
}

// orderOfTheDay returns the order a regular order has already placed for a
// day, or nil if it has not placed one.
func (s *Service) orderOfTheDay(ctx context.Context, q *dbgen.Queries, r dbgen.RegularOrder, day time.Time) (*dbgen.Order, error) {
	order, err := q.GetOrderByIdempotencyKey(ctx, dbgen.GetOrderByIdempotencyKeyParams{
		CustomerID: r.CustomerID, IdempotencyKey: regularKey(r.ID, day),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("orders: look for the day's order of regular order %s: %w", r.ID, err)
	}
	return &order, nil
}

// recordRun writes down what happened to a regular order on a day and tells
// the customer, in one transaction. If the day is on record already, another
// worker got there first and has told them; nothing is written or said.
//
// A day is never written up as skipped while its order exists. Two workers
// dealing with the same day do not see the same shop: the one that is a
// moment behind may find the fish gone because the other has just bought it,
// for this very order. So a skip looks for the day's order once more, inside
// its own transaction, and writes the day up as placed if it is there; and a
// day already on record as skipped is corrected by the worker that placed it
// (see RecordRegularOrderRun), who then tells the customer the truth.
//
// A regular order whose address has been removed cannot be placed again, so
// it is paused in the same transaction.
func (s *Service) recordRun(ctx context.Context, r dbgen.RegularOrder, day time.Time, what run) error {
	var told []uuid.UUID
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if what.order == nil {
			placed, err := s.orderOfTheDay(ctx, q, r, day)
			if err != nil {
				return err
			}
			if placed != nil {
				what = run{order: placed, shop: what.shop}
			}
		}
		params := dbgen.RecordRegularOrderRunParams{RegularOrderID: r.ID, RunOn: day, Outcome: RunPlaced}
		if what.order != nil {
			params.OrderID = uuid.NullUUID{UUID: what.order.ID, Valid: true}
		} else {
			params.Outcome, params.Reason = RunSkipped, &what.reason
		}
		if _, err := q.RecordRegularOrderRun(ctx, params); errors.Is(err, pgx.ErrNoRows) {
			return nil
		} else if err != nil {
			return err
		}
		if what.reason == SkipAddressRemoved {
			paused := RegularPaused
			if _, err := q.UpdateRegularOrder(ctx, dbgen.UpdateRegularOrderParams{ID: r.ID, Status: &paused}); err != nil {
				return err
			}
		}
		var err error
		told, err = notify(ctx, q, []dbgen.CreateNotificationsParams{regularNotice(r, what)})
		return err
	})
	if err != nil {
		return fmt.Errorf("orders: record the day of regular order %s: %w", r.ID, err)
	}
	s.notified(ctx, told)
	return nil
}
