package orders

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"maach/services/api/internal/dbgen"
	"maach/services/api/internal/ledger"
)

// An order being delivered and its cash being collected are two facts.
//
// They used to be one: the statement that marked a cash order delivered also
// marked it paid. But the customer may have been out, may have paid less
// because the weight was short, or may have refused the fish at the door,
// and the platform's only record of money said "paid in full" every time.
// Commission cannot be worked out from an assumption, and a shop and a
// customer who disagree about what changed hands had nothing to point to.
//
// So a delivered cash order stays PaymentCODDue until whoever took the money
// says how much (RecordCash). That is written once, with who said it and
// when, and the customer is told the figure.

// NoticeCashRecorded tells the customer how much the shop says it was paid.
const NoticeCashRecorded = "cash_recorded"

// MaxCashNoteLength bounds what is written about a collection.
const MaxCashNoteLength = 300

// Errors recording cash can end in.
var (
	// ErrNotCashOrder means the order is paid for online: there is no cash.
	ErrNotCashOrder = errors.New("orders: the order is not paid for in cash")
	// ErrCashBeforeDelivery means the order has not been delivered yet.
	ErrCashBeforeDelivery = errors.New("orders: cash can be recorded once the order has been delivered")
	// ErrCashAlreadyRecorded means a different amount is on record for the
	// order. The first record stands; changing it is for an admin to settle.
	ErrCashAlreadyRecorded = errors.New("orders: a different amount of cash is already recorded for the order")
	// ErrCashMoreThanDue means more than the bill was entered.
	ErrCashMoreThanDue = errors.New("orders: more cash than the order came to")
	// ErrCashShortNeedsNote means less than the bill was entered without
	// saying why.
	ErrCashShortNeedsNote = errors.New("orders: less than the bill needs a note saying why")
)

// Cash is what was collected for an order, as the order's parties see it.
type Cash struct {
	DuePaise       int32
	CollectedPaise int32
	// Note is why less than the bill was taken. Nil when it was taken in full.
	Note        *string
	CollectedAt time.Time
}

// CashResponse is a collection as JSON.
type CashResponse struct {
	DuePaise       int32     `json:"due_paise"`
	CollectedPaise int32     `json:"collected_paise"`
	Note           *string   `json:"note"`
	CollectedAt    time.Time `json:"collected_at"`
}

func newCashResponse(c Cash) *CashResponse {
	return &CashResponse{DuePaise: c.DuePaise, CollectedPaise: c.CollectedPaise, Note: c.Note, CollectedAt: c.CollectedAt}
}

func cashOf(row dbgen.CashCollection) Cash {
	return Cash{DuePaise: row.DuePaise, CollectedPaise: row.CollectedPaise, Note: row.Note, CollectedAt: row.CollectedAt}
}

// commissionOnCash is the platform's commission on a cash collection.
//
// Commission is charged on the goods, the fish and its cutting, and not on
// the delivery fee, which pays for the shop's own delivery. When less than
// the bill was collected, the money that was handed over is taken to have
// paid for the goods first: a shop that was paid nothing owes nothing, and a
// shop that was paid for the fish but not the delivery owes commission on all
// of the fish.
func commissionOnCash(order dbgen.Order, collectedPaise int32) int64 {
	goods := int64(order.SubtotalPaise) + int64(order.CuttingPaise)
	return ledger.Commission(min(int64(collectedPaise), goods), order.CommissionBps)
}

// RecordCash writes down how much cash was taken for a delivered order. The
// shop that delivered it records its own; an admin may record it for them.
//
// It can be called again with the same amount, by a shop that tapped twice or
// an app that never saw the answer, and the first record is the answer both
// times. A different amount is refused: what was said first stands.
//
// The collection, the order's payment status and the commission the shop now
// owes are one transaction. There is never a paid order without the record
// of who was paid, nor a commission without the collection it is on.
func (s *Service) RecordCash(ctx context.Context, orderID uuid.UUID, actor Actor, collectedPaise int32, note *string) (Detail, error) {
	if actor.Role != RoleVendor && actor.Role != RoleAdmin {
		return Detail{}, ErrNotFound
	}
	note = tidyNote(note)

	var told []uuid.UUID
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)

		order, err := q.LockOrder(ctx, orderID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if !actor.mayRead(order) {
			return ErrNotFound
		}
		if order.PaymentMethod != PaymentCOD {
			return ErrNotCashOrder
		}
		switch recorded, err := q.GetCashCollectionForOrder(ctx, orderID); {
		case err == nil && recorded.CollectedPaise == collectedPaise:
			return nil
		case err == nil:
			return ErrCashAlreadyRecorded
		case !errors.Is(err, pgx.ErrNoRows):
			return err
		}
		switch {
		case order.Status != StatusDelivered:
			return ErrCashBeforeDelivery
		case collectedPaise > order.TotalPaise:
			return ErrCashMoreThanDue
		case collectedPaise < order.TotalPaise && note == nil:
			return ErrCashShortNeedsNote
		}

		commission := commissionOnCash(order, collectedPaise)
		collection, err := q.CreateCashCollection(ctx, dbgen.CreateCashCollectionParams{
			OrderID: orderID, VendorID: order.VendorID,
			DuePaise: order.TotalPaise, CollectedPaise: collectedPaise,
			CommissionPaise: int32(commission), //nolint:gosec // at most the order's total, an int32
			CollectorRole:   actor.Role,
			CollectedBy:     uuid.NullUUID{UUID: actor.UserID, Valid: true},
			Note:            note, CollectedAt: s.now(),
		})
		if err != nil {
			// The order's row is locked and had no collection a moment ago, so
			// the insert cannot have found one.
			return fmt.Errorf("write the collection: %w", err)
		}
		if commission > 0 {
			if _, _, err := ledger.Post(ctx, q, ledger.Transfer{
				Kind: ledger.KindCODCommission, Source: "cash_collection:" + collection.ID.String(),
				OrderID:  uuid.NullUUID{UUID: orderID, Valid: true},
				VendorID: uuid.NullUUID{UUID: order.VendorID, Valid: true},
				By:       uuid.NullUUID{UUID: actor.UserID, Valid: true},
				Entries: []ledger.Entry{
					// The shop holds the cash and owes the platform its share.
					ledger.Debit(ledger.VendorBalance, commission).Of(order.VendorID),
					ledger.Credit(ledger.CommissionIncome, commission),
				},
			}); err != nil {
				return err
			}
		}

		status := PaymentPaid
		if collectedPaise < order.TotalPaise {
			status = PaymentCODShort
		}
		if _, err := q.SetOrderPaymentStatus(ctx, dbgen.SetOrderPaymentStatusParams{ID: orderID, PaymentStatus: status}); err != nil {
			return err
		}
		store, err := q.GetVendorByID(ctx, order.VendorID)
		if err != nil {
			return fmt.Errorf("load store for the notice: %w", err)
		}
		told, err = notify(ctx, q, []dbgen.CreateNotificationsParams{cashRecordedNotice(order, store, collectedPaise)})
		return err
	})
	if err != nil {
		if isOurs(err) {
			return Detail{}, err
		}
		return Detail{}, fmt.Errorf("orders: record cash for %s: %w", orderID, err)
	}

	ctx, done := settled(ctx)
	defer done()
	s.notified(ctx, told)
	return s.Get(ctx, orderID)
}

// tidyNote trims a note and turns an empty one into none.
func tidyNote(note *string) *string {
	if note == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*note)
	if trimmed == "" {
		return nil
	}
	if utf8.RuneCountInString(trimmed) > MaxCashNoteLength {
		trimmed = string([]rune(trimmed)[:MaxCashNoteLength])
	}
	return &trimmed
}

// cashRecordedNotice tells the customer what the shop says it was paid. It is
// their receipt, and their chance to say so if the figure is not what they
// handed over.
func cashRecordedNotice(order dbgen.Order, store dbgen.Vendor, collectedPaise int32) dbgen.CreateNotificationsParams {
	body := fmt.Sprintf("%s recorded %s in cash for order %s.", store.Name, inRupees(int64(collectedPaise)), order.Number)
	if collectedPaise < order.TotalPaise {
		body = fmt.Sprintf("%s recorded %s in cash for order %s, which came to %s. If that is not what you paid, report a problem with the order.",
			store.Name, inRupees(int64(collectedPaise)), order.Number, inRupees(int64(order.TotalPaise)))
	}
	n := notice{NoticeCashRecorded, "Payment recorded", body}
	return n.to(order.CustomerID, orderNoticeData(order, AudienceCustomer))
}
