package ledger_test

import (
	"context"
	"errors"
	"math/rand/v2"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"maach/services/api/internal/dbgen"
	"maach/services/api/internal/ledger"
	"maach/services/api/internal/platform/dbtest"
)

func TestCommission(t *testing.T) {
	for _, c := range []struct {
		paise int64
		bps   int32
		want  int64
	}{
		{32000, 1000, 3200},
		{32000, 0, 0},
		{32000, 10000, 32000},
		{0, 1000, 0},
		// Rs 333.33 at 10% is 3333.3 paise: rounds down. Rs 333.35 is 3333.5: half rounds up.
		{33333, 1000, 3333},
		{33335, 1000, 3334},
		{1, 4999, 0},
		{1, 5000, 1},
		// The largest order there can be, at the highest rate.
		{1_00_00_000, 10000, 1_00_00_000},
	} {
		if got := ledger.Commission(c.paise, c.bps); got != c.want {
			t.Errorf("Commission(%d, %d) = %d, want %d", c.paise, c.bps, got, c.want)
		}
	}
}

// shop makes a user and an approved-looking shop to hang balances on, and
// returns the shop's id. The ledger does not care what a shop is, only that
// the row exists.
func shop(t *testing.T, ctx context.Context, pool *pgxpool.Pool) uuid.UUID {
	t.Helper()
	var owner, id uuid.UUID
	phone := dbtest.RandomPhone(t)
	if err := pool.QueryRow(ctx, `INSERT INTO users (phone, role) VALUES ($1, 'vendor') RETURNING id`, phone).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO vendors (owner_user_id, name, slug, phone, line1, city, pincode, location)
		VALUES ($1, 'Ledger Test Fish', $2, $3, '1 Test Road', 'Kolkata', '700019', 'SRID=4326;POINT(88.3653 22.5177)')
		RETURNING id`, owner, "ledger-"+strings.TrimPrefix(phone, "+"), phone).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func post(t *testing.T, ctx context.Context, pool *pgxpool.Pool, transfer ledger.Transfer) (uuid.UUID, bool, error) {
	t.Helper()
	var (
		id     uuid.UUID
		booked bool
	)
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		var err error
		id, booked, err = ledger.Post(ctx, dbgen.New(tx), transfer)
		return err
	})
	return id, booked, err
}

func commission(vendorID uuid.UUID, source string, paise int64) ledger.Transfer {
	return ledger.Transfer{
		Kind: ledger.KindCODCommission, Source: source,
		VendorID: uuid.NullUUID{UUID: vendorID, Valid: true},
		Entries: []ledger.Entry{
			ledger.Debit(ledger.VendorBalance, paise).Of(vendorID),
			ledger.Credit(ledger.CommissionIncome, paise),
		},
	}
}

func TestPostBooksAFactOnce(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pool := dbtest.NewMigratedPool(t)
	q := dbgen.New(pool)
	vendorID := shop(t, ctx, pool)

	first, booked, err := post(t, ctx, pool, commission(vendorID, "test:one", 3200))
	if err != nil || !booked {
		t.Fatalf("Post = %v, booked %v", err, booked)
	}
	// The same fact again, even with a different amount, is the first transfer.
	again, booked, err := post(t, ctx, pool, commission(vendorID, "test:one", 9999))
	if err != nil || booked || again != first {
		t.Fatalf("posting the same fact again = %v, booked %v, id %s; want the first transfer %s and nothing booked", err, booked, again, first)
	}
	if owed, err := ledger.OwedToVendor(ctx, q, vendorID); err != nil || owed != -3200 {
		t.Fatalf("OwedToVendor = %d, %v; want -3200 (the shop owes it)", owed, err)
	}

	// Another fact for the same shop adds to it; another shop is untouched.
	if _, _, err := post(t, ctx, pool, commission(vendorID, "test:two", 800)); err != nil {
		t.Fatal(err)
	}
	other := shop(t, ctx, pool)
	if owed, _ := ledger.OwedToVendor(ctx, q, vendorID); owed != -4000 {
		t.Errorf("after a second fact, owed = %d, want -4000", owed)
	}
	if owed, _ := ledger.OwedToVendor(ctx, q, other); owed != 0 {
		t.Errorf("a shop with no entries is owed %d", owed)
	}
	entries, err := q.ListLedgerEntriesForTransfer(ctx, first)
	if err != nil || len(entries) != 2 || entries[0].AmountPaise != 3200 || entries[1].AmountPaise != -3200 ||
		!entries[0].VendorID.Valid || entries[1].VendorID.Valid {
		t.Errorf("entries of the first transfer = %+v (%v)", entries, err)
	}
}

func TestPostRefusesWhatDoesNotBalance(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pool := dbtest.NewMigratedPool(t)
	vendorID := shop(t, ctx, pool)

	for name, entries := range map[string][]ledger.Entry{
		"one entry":  {ledger.Debit(ledger.Bank, 100)},
		"no entries": nil,
		"more out than in": {
			ledger.Debit(ledger.VendorBalance, 3200).Of(vendorID), ledger.Credit(ledger.CommissionIncome, 3100),
		},
		"an entry of nothing": {
			ledger.Debit(ledger.Bank, 100), ledger.Credit(ledger.Gateway, 100), ledger.Debit(ledger.GatewayFees, 0),
		},
		"a shop's balance with no shop": {
			ledger.Debit(ledger.VendorBalance, 100), ledger.Credit(ledger.CommissionIncome, 100),
		},
		"a shop named on an account that is not a shop's": {
			ledger.Debit(ledger.Bank, 100).Of(vendorID), ledger.Credit(ledger.Gateway, 100),
		},
	} {
		_, booked, err := post(t, ctx, pool, ledger.Transfer{Kind: ledger.KindCODCommission, Source: "test:" + name, Entries: entries})
		if !errors.Is(err, ledger.ErrUnbalanced) || booked {
			t.Errorf("%s: %v, booked %v; want ErrUnbalanced", name, err, booked)
		}
	}
	var written int
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM ledger_transfers) + (SELECT count(*) FROM ledger_entries)`).Scan(&written); err != nil || written != 0 {
		t.Fatalf("%d rows written by refused transfers (%v)", written, err)
	}
}

// The rules hold for anything that writes to the tables, not only for Post:
// they are the database's own.
func TestTheDatabaseKeepsTheBooksItself(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pool := dbtest.NewMigratedPool(t)
	vendorID := shop(t, ctx, pool)
	if _, _, err := post(t, ctx, pool, commission(vendorID, "test:kept", 3200)); err != nil {
		t.Fatal(err)
	}

	code := func(err error) string {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			return pgErr.Code + " " + pgErr.ConstraintName
		}
		if err == nil {
			return "committed"
		}
		return err.Error()
	}

	t.Run("a transfer that does not add up is refused when it commits", func(t *testing.T) {
		for name, entries := range map[string]string{
			"lopsided":  `($1, 'vendor_balance', $2, 3200), ($1, 'commission_income', NULL, -3000)`,
			"one entry": `($1, 'commission_income', NULL, -3200)`,
		} {
			err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
				var id uuid.UUID
				if err := tx.QueryRow(ctx, `INSERT INTO ledger_transfers (kind, source) VALUES ('cod_commission', $1) RETURNING id`, "raw:"+name).Scan(&id); err != nil {
					return err
				}
				args := []any{id, vendorID}
				if !strings.Contains(entries, "$2") {
					args = args[:1]
				}
				_, err := tx.Exec(ctx, `INSERT INTO ledger_entries (transfer_id, account, vendor_id, amount_paise) VALUES `+entries, args...)
				return err
			})
			if got := code(err); got != "23514 ledger_transfer_must_balance" {
				t.Errorf("%s: %s, want a check violation from ledger_transfer_must_balance", name, got)
			}
		}
		err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `INSERT INTO ledger_transfers (kind, source) VALUES ('cod_commission', 'raw:empty')`)
			return err
		})
		if got := code(err); got != "23514 ledger_transfer_must_balance" {
			t.Errorf("a transfer with no entries: %s, want it refused", got)
		}
	})

	t.Run("an entry cannot be for nothing, or for an account that does not exist", func(t *testing.T) {
		for name, values := range map[string]string{
			"nothing":             `'bank', NULL, 0`,
			"no such account":     `'petty_cash', NULL, 100`,
			"a balance, no shop":  `'vendor_balance', NULL, 100`,
			"a shop, not balance": `'bank', '` + vendorID.String() + `', 100`,
		} {
			err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
				var id uuid.UUID
				if err := tx.QueryRow(ctx, `INSERT INTO ledger_transfers (kind, source) VALUES ('cod_commission', $1) RETURNING id`, "raw:"+name).Scan(&id); err != nil {
					return err
				}
				_, err := tx.Exec(ctx, `INSERT INTO ledger_entries (transfer_id, account, vendor_id, amount_paise) VALUES ($1, `+values+`)`, id)
				return err
			})
			if got := code(err); !strings.HasPrefix(got, "23514") {
				t.Errorf("%s: %s, want a check violation", name, got)
			}
		}
	})

	t.Run("nothing written can be changed or removed", func(t *testing.T) {
		for _, statement := range []string{
			`UPDATE ledger_entries SET amount_paise = amount_paise * 2`,
			`DELETE FROM ledger_entries`,
			`TRUNCATE ledger_entries`,
			`UPDATE ledger_transfers SET note = 'tidied'`,
			`DELETE FROM ledger_transfers`,
			`TRUNCATE ledger_transfers CASCADE`,
		} {
			// As the database's owner: even the role that may do anything to
			// the schema is stopped by the rule, short of removing it.
			_, err := dbtest.Owner(t, pool).Exec(ctx, statement)
			if got := code(err); !strings.HasPrefix(got, "23001") {
				t.Errorf("%s: %s, want it refused (restrict_violation)", statement, got)
			}
		}
		var transfers, entries int
		if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM ledger_transfers), (SELECT count(*) FROM ledger_entries)`).Scan(&transfers, &entries); err != nil || transfers != 1 || entries != 2 {
			t.Fatalf("%d transfers and %d entries left, want the 1 and 2 that were booked (%v)", transfers, entries, err)
		}
	})
}

// Whatever is posted, in whatever order and however often, every transfer
// adds up to nothing, the accounts between them hold nothing, and each shop's
// balance is the sum of what was posted about it.
func TestTheBooksBalanceWhateverIsPosted(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	pool := dbtest.NewMigratedPool(t)
	q := dbgen.New(pool)
	shops := []uuid.UUID{shop(t, ctx, pool), shop(t, ctx, pool), shop(t, ctx, pool)}

	// A fixed seed: a failure can be run again.
	random := rand.New(rand.NewPCG(27, 2026))
	want := map[uuid.UUID]int64{}
	sources := make([]string, 0, 200)
	for i := range 200 {
		vendorID := shops[random.IntN(len(shops))]
		paise := random.Int64N(5_00_000) + 1
		source := "property:" + uuid.NewString()
		// One in five is a fact already posted, sent again.
		if len(sources) > 0 && random.IntN(5) == 0 {
			source = sources[random.IntN(len(sources))]
		}
		_, booked, err := post(t, ctx, pool, commission(vendorID, source, paise))
		if err != nil {
			t.Fatalf("post %d: %v", i, err)
		}
		if booked {
			want[vendorID] -= paise
			sources = append(sources, source)
		}
	}

	for _, vendorID := range shops {
		if owed, err := ledger.OwedToVendor(ctx, q, vendorID); err != nil || owed != want[vendorID] {
			t.Errorf("shop %s is owed %d (%v), want %d", vendorID, owed, err, want[vendorID])
		}
	}
	var crooked int
	var total, income int64
	if err := pool.QueryRow(ctx, `
		SELECT (SELECT count(*) FROM (SELECT 1 FROM ledger_entries GROUP BY transfer_id HAVING sum(amount_paise) <> 0) t),
		       (SELECT coalesce(sum(amount_paise), 0) FROM ledger_entries),
		       (SELECT coalesce(sum(amount_paise), 0) FROM ledger_entries WHERE account = 'commission_income')`,
	).Scan(&crooked, &total, &income); err != nil {
		t.Fatal(err)
	}
	var owedByShops int64
	for _, paise := range want {
		owedByShops -= paise
	}
	if crooked != 0 || total != 0 || -income != owedByShops {
		t.Errorf("%d transfers do not balance; the accounts add up to %d; income %d against %d owed by shops", crooked, total, -income, owedByShops)
	}
}
