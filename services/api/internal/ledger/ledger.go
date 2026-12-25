// Package ledger keeps the platform's books: what it has earned, what it owes
// each shop and what each shop owes it.
//
// The books are double-entry. Every event that moves value is a Transfer
// whose entries add up to nothing, because what leaves one account arrives in
// another. Nothing is ever changed or removed; a mistake is put right by a
// further transfer that says so. Both rules are also enforced by the database
// (migration 00027), so a transfer that does not balance cannot be committed
// by this code or by any other.
//
// A balance is never stored. It is the sum of an account's entries, and can
// be worked out again from nothing at any time.
package ledger

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"maach/services/api/internal/dbgen"
)

// Account is one of the places value can be. An entry's amount is positive
// for a debit and negative for a credit.
type Account string

// The accounts. Migration 00027 lists the same names and says what each holds.
const (
	// VendorBalance is one account per shop. A credit is money the platform
	// owes the shop, a debit money the shop owes the platform.
	VendorBalance Account = "vendor_balance"
	// CommissionIncome is what the platform has earned.
	CommissionIncome Account = "commission_income"
	// Gateway is money the payment provider holds for the platform.
	Gateway Account = "gateway"
	// Bank is the platform's own bank account.
	Bank Account = "bank"
	// CustomerFunds is money taken online for orders not yet delivered.
	CustomerFunds Account = "customer_funds"
	// RefundsPayable is refunds promised and not yet sent.
	RefundsPayable Account = "refunds_payable"
	// GatewayFees is what the payment provider charged.
	GatewayFees Account = "gateway_fees"
)

// Kinds of transfer (ledger_transfers.kind).
const (
	// KindCODCommission is the commission a shop owes on cash it collected.
	KindCODCommission = "cod_commission"
)

// Entry is one side of a transfer.
type Entry struct {
	Account Account
	// VendorID says whose balance, for VendorBalance. Zero for every other account.
	VendorID uuid.UUID
	// AmountPaise is positive for a debit, negative for a credit, never zero.
	AmountPaise int64
}

// Debit and Credit build entries so that the sign is never typed by hand.
func Debit(account Account, paise int64) Entry  { return Entry{Account: account, AmountPaise: paise} }
func Credit(account Account, paise int64) Entry { return Entry{Account: account, AmountPaise: -paise} }

// Of makes an entry about a shop's balance name the shop.
func (e Entry) Of(vendorID uuid.UUID) Entry {
	e.VendorID = vendorID
	return e
}

// Transfer is one event that moved value.
type Transfer struct {
	Kind string
	// Source names the fact the transfer records, such as
	// "cash_collection:<id>". A fact is booked once per kind: posting it
	// again changes nothing and returns the first transfer's id.
	Source string
	// OrderID and VendorID say what the transfer was about, where it was
	// about one. They are for finding it, not for the arithmetic.
	OrderID  uuid.NullUUID
	VendorID uuid.NullUUID
	Note     *string
	// By is who caused it. Zero when the platform booked it by itself.
	By      uuid.NullUUID
	Entries []Entry
}

// ErrUnbalanced means a transfer's entries do not add up to nothing, or it
// has fewer than two, or one of them is malformed.
var ErrUnbalanced = errors.New("ledger: the transfer does not balance")

// check is the arithmetic the database will also do, done first so that a
// mistake in the code that builds a transfer is reported where it was made.
func (t Transfer) check() error {
	if len(t.Entries) < 2 {
		return fmt.Errorf("%w: %d entries", ErrUnbalanced, len(t.Entries))
	}
	var sum int64
	for _, e := range t.Entries {
		switch {
		case e.AmountPaise == 0:
			return fmt.Errorf("%w: an entry in %s of nothing", ErrUnbalanced, e.Account)
		case (e.Account == VendorBalance) != (e.VendorID != uuid.Nil):
			return fmt.Errorf("%w: an entry in %s must name a shop if and only if it is a shop's balance", ErrUnbalanced, e.Account)
		}
		sum += e.AmountPaise
	}
	if sum != 0 {
		return fmt.Errorf("%w: its entries add up to %d paise", ErrUnbalanced, sum)
	}
	return nil
}

// Post books a transfer. q must be inside the transaction of the event the
// transfer records, so that the two are written or not written together.
//
// It returns the transfer's id and whether this call booked it. False means
// the fact was booked before, by a retry or by a request that arrived twice,
// and nothing was written now.
func Post(ctx context.Context, q *dbgen.Queries, t Transfer) (id uuid.UUID, booked bool, err error) {
	if err := t.check(); err != nil {
		return uuid.Nil, false, err
	}
	id, err = q.CreateLedgerTransfer(ctx, dbgen.CreateLedgerTransferParams{
		Kind: t.Kind, Source: t.Source, OrderID: t.OrderID, VendorID: t.VendorID, Note: t.Note, CreatedBy: t.By,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		first, err := q.GetLedgerTransferBySource(ctx, dbgen.GetLedgerTransferBySourceParams{Kind: t.Kind, Source: t.Source})
		if err != nil {
			return uuid.Nil, false, fmt.Errorf("ledger: find the transfer already booked for %s: %w", t.Source, err)
		}
		return first.ID, false, nil
	}
	if err != nil {
		return uuid.Nil, false, fmt.Errorf("ledger: book %s for %s: %w", t.Kind, t.Source, err)
	}
	rows := make([]dbgen.CreateLedgerEntriesParams, len(t.Entries))
	for i, e := range t.Entries {
		rows[i] = dbgen.CreateLedgerEntriesParams{
			TransferID: id, Account: string(e.Account), AmountPaise: e.AmountPaise,
			VendorID: uuid.NullUUID{UUID: e.VendorID, Valid: e.VendorID != uuid.Nil},
		}
	}
	if _, err := q.CreateLedgerEntries(ctx, rows); err != nil {
		return uuid.Nil, false, fmt.Errorf("ledger: write the entries of %s for %s: %w", t.Kind, t.Source, err)
	}
	return id, true, nil
}

// Commission is the platform's share of an amount at a rate in basis points
// (1000 is 10%), rounded to the nearest paisa with half a paisa rounding up.
// Integer arithmetic throughout, like every other sum of money here.
func Commission(paise int64, bps int32) int64 {
	return (paise*int64(bps) + 5000) / 10000
}

// OwedToVendor is what the platform owes a shop, in paise: positive when the
// shop is owed, negative when the shop owes. It is the shop's balance turned
// the way a person reads it.
func OwedToVendor(ctx context.Context, q *dbgen.Queries, vendorID uuid.UUID) (int64, error) {
	balance, err := q.VendorBalance(ctx, uuid.NullUUID{UUID: vendorID, Valid: true})
	if err != nil {
		return 0, fmt.Errorf("ledger: balance of shop %s: %w", vendorID, err)
	}
	return -balance, nil
}
