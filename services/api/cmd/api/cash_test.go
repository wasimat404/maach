package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"maach/services/api/internal/orders"
	"maach/services/api/internal/platform/db"
	"maach/services/api/internal/platform/dbtest"
	"maach/services/api/internal/platform/httpx"
)

// The market's order is a kilogram of rohu at Rs 320 with no delivery fee,
// from a shop on the default commission of 10%: Rs 320 to collect, Rs 32 to
// the platform.
const (
	rohuOrderPaise      = 32000
	rohuCommissionPaise = 3200
)

// errorCode is the code of an error response, or "" if the body is not one.
func (r result) errorCode() string {
	var body httpx.ErrorBody
	_ = json.Unmarshal(r.raw, &body)
	return body.Error.Code
}

// fieldError is what an error response says is wrong with one field.
func (r result) fieldError(name string) string {
	var body httpx.ErrorBody
	_ = json.Unmarshal(r.raw, &body)
	return body.Error.Fields[name]
}

// cash records cash for an order as the shop, or as an admin.
func (m *market) cash(o orders.Response, who string, body map[string]any) (orders.Response, result) {
	m.a.t.Helper()
	path, token := fmt.Sprintf("/v1/vendor/orders/%s/cash", o.ID), m.vendor
	if who == "admin" {
		path, token = fmt.Sprintf("/v1/admin/orders/%s/cash", o.ID), m.a.adminToken()
	}
	return m.a.postForOrder(path, token, body)
}

// owed is what the ledger says the platform owes a shop: negative when the
// shop owes the platform.
func (a *app) owed(vendorID uuid.UUID) int {
	a.t.Helper()
	return -a.count(`SELECT coalesce(sum(amount_paise), 0) FROM ledger_entries WHERE vendor_id = $1 AND account = 'vendor_balance'`, vendorID)
}

// booksBalance fails the test unless every transfer in the ledger adds up to
// nothing and the accounts between them hold nothing: value is moved, never made.
func (a *app) booksBalance() {
	a.t.Helper()
	if crooked := a.count(`SELECT count(*) FROM (SELECT transfer_id FROM ledger_entries GROUP BY transfer_id HAVING sum(amount_paise) <> 0) t`); crooked != 0 {
		a.t.Errorf("%d ledger transfers do not balance", crooked)
	}
	if total := a.count(`SELECT coalesce(sum(amount_paise), 0) FROM ledger_entries`); total != 0 {
		a.t.Errorf("the ledger's accounts add up to %d paise, want nothing", total)
	}
}

func TestADeliveredOrderIsNotPaidUntilItsCashIsRecorded(t *testing.T) {
	m := newMarket(t)
	a := m.a
	o := m.orderIn("delivered")

	if o.PaymentStatus != "cod_due" || o.Cash != nil {
		t.Fatalf("delivered: payment %q, cash %+v; want cod_due and nothing recorded", o.PaymentStatus, o.Cash)
	}
	if got := a.owed(m.store.ID); got != 0 {
		t.Fatalf("the shop owes %d before any cash is recorded", -got)
	}

	a.now = a.now.Add(3 * time.Minute)
	paid, res := m.cash(o, "vendor", map[string]any{"collected_paise": rohuOrderPaise})
	if res.status != http.StatusOK {
		t.Fatalf("record cash: %d %s", res.status, res.raw)
	}
	if paid.PaymentStatus != "paid" || paid.Status != "delivered" {
		t.Fatalf("after recording: %s, %s", paid.Status, paid.PaymentStatus)
	}
	if paid.Cash == nil || paid.Cash.CollectedPaise != rohuOrderPaise || paid.Cash.DuePaise != rohuOrderPaise ||
		paid.Cash.Note != nil || !paid.Cash.CollectedAt.Equal(a.now) {
		t.Fatalf("cash on the order = %+v", paid.Cash)
	}

	// The shop holds the cash and owes the platform its tenth.
	if got := a.owed(m.store.ID); got != -rohuCommissionPaise {
		t.Errorf("the platform owes the shop %d paise, want %d (the shop owes commission)", got, -rohuCommissionPaise)
	}
	if income := a.count(`SELECT -coalesce(sum(amount_paise), 0) FROM ledger_entries WHERE account = 'commission_income'`); income != rohuCommissionPaise {
		t.Errorf("commission earned = %d, want %d", income, rohuCommissionPaise)
	}
	a.booksBalance()

	// Who recorded it, in what capacity, is kept.
	if n := a.count(`SELECT count(*) FROM cash_collections WHERE order_id = $1 AND collector_role = 'vendor' AND collected_by IS NOT NULL AND commission_paise = $2`,
		o.ID, rohuCommissionPaise); n != 1 {
		t.Errorf("%d collections recorded by the shop with its commission, want 1", n)
	}

	// The customer is told the figure: it is their receipt.
	var told bool
	for _, n := range a.notices(m.customer, "").Items {
		if n.Kind == orders.NoticeCashRecorded {
			told = true
			if !strings.Contains(n.Body, "₹320") || !strings.Contains(n.Body, o.Number) {
				t.Errorf("the customer was told %q", n.Body)
			}
		}
	}
	if !told {
		t.Error("the customer was not told what the shop recorded")
	}

	// And everyone who can see the order sees the same record.
	for who, got := range map[string]func() (orders.Response, result){
		"customer": func() (orders.Response, result) { return a.getOrder("/v1/orders/"+o.ID.String(), m.customer) },
		"admin":    func() (orders.Response, result) { return a.getOrder("/v1/admin/orders/"+o.ID.String(), a.adminToken()) },
	} {
		seen, res := got()
		if res.status != http.StatusOK || seen.Cash == nil || seen.Cash.CollectedPaise != rohuOrderPaise || seen.PaymentStatus != "paid" {
			t.Errorf("%s sees %d: payment %q, cash %+v", who, res.status, seen.PaymentStatus, seen.Cash)
		}
	}
}

func TestRecordingCashTwiceIsOneRecord(t *testing.T) {
	m := newMarket(t)
	a := m.a
	o := m.orderIn("delivered")
	full := map[string]any{"collected_paise": rohuOrderPaise}

	first, res := m.cash(o, "vendor", full)
	if res.status != http.StatusOK {
		t.Fatalf("first: %d %s", res.status, res.raw)
	}
	a.now = a.now.Add(time.Hour)
	again, res := m.cash(o, "vendor", full)
	if res.status != http.StatusOK || again.Cash == nil || !again.Cash.CollectedAt.Equal(first.Cash.CollectedAt) {
		t.Fatalf("the same amount again: %d, cash %+v; want the first record", res.status, again.Cash)
	}
	// An admin saying the same thing changes nothing either.
	if _, res := m.cash(o, "admin", full); res.status != http.StatusOK {
		t.Fatalf("an admin recording the same amount: %d %s", res.status, res.raw)
	}

	if n := a.count(`SELECT count(*) FROM cash_collections WHERE order_id = $1`, o.ID); n != 1 {
		t.Errorf("%d collections for the order, want 1", n)
	}
	if n := a.count(`SELECT count(*) FROM ledger_transfers WHERE order_id = $1`, o.ID); n != 1 {
		t.Errorf("%d ledger transfers for the order, want 1", n)
	}
	if got := a.owed(m.store.ID); got != -rohuCommissionPaise {
		t.Errorf("commission charged %d, want it charged once (%d)", -got, rohuCommissionPaise)
	}
	if told := a.count(`SELECT count(*) FROM notifications WHERE kind = 'cash_recorded'`); told != 1 {
		t.Errorf("the customer was told %d times, want once", told)
	}

	// A different figure is refused; what was said first stands.
	if _, res := m.cash(o, "vendor", map[string]any{"collected_paise": rohuOrderPaise - 5000, "note": "Actually less"}); res.status != http.StatusConflict || res.errorCode() != "cash_already_recorded" {
		t.Fatalf("a different amount: %d %s, want 409 cash_already_recorded", res.status, res.raw)
	}
	if seen, _ := a.getOrder("/v1/vendor/orders/"+o.ID.String(), m.vendor); seen.Cash.CollectedPaise != rohuOrderPaise || seen.PaymentStatus != "paid" {
		t.Errorf("after the refused change: %+v, %s", seen.Cash, seen.PaymentStatus)
	}
}

func TestCashCollectedShort(t *testing.T) {
	m := newMarket(t)
	a := m.a

	t.Run("less than the bill needs the reason", func(t *testing.T) {
		o := m.orderIn("delivered")
		for _, body := range []map[string]any{
			{"collected_paise": 30000},
			{"collected_paise": 30000, "note": "   "},
			{"collected_paise": 0},
		} {
			if _, res := m.cash(o, "vendor", body); res.status != http.StatusUnprocessableEntity || res.fieldError("note") == "" {
				t.Errorf("%v: %d %s, want 422 on note", body, res.status, res.raw)
			}
		}
		if n := a.count(`SELECT count(*) FROM cash_collections WHERE order_id = $1`, o.ID); n != 0 {
			t.Fatalf("a refused collection was written")
		}
	})

	t.Run("short is recorded as short, with commission on what was paid", func(t *testing.T) {
		m.newcomer()
		before := a.owed(m.store.ID)
		o := m.orderIn("delivered")
		short, res := m.cash(o, "vendor", map[string]any{"collected_paise": 30000, "note": "  Said the fish was 60 g under  "})
		if res.status != http.StatusOK || short.PaymentStatus != "cod_short" {
			t.Fatalf("short collection: %d, payment %q: %s", res.status, short.PaymentStatus, res.raw)
		}
		if short.Cash == nil || short.Cash.CollectedPaise != 30000 || short.Cash.DuePaise != rohuOrderPaise ||
			short.Cash.Note == nil || *short.Cash.Note != "Said the fish was 60 g under" {
			t.Fatalf("cash = %+v", short.Cash)
		}
		// Rs 300 of fish was paid for: Rs 30 to the platform, not Rs 32.
		if got := before - a.owed(m.store.ID); got != 3000 {
			t.Errorf("commission on Rs 300 collected = %d paise, want 3000", got)
		}
		var body string
		for _, n := range a.notices(m.customer, "").Items {
			if n.Kind == orders.NoticeCashRecorded {
				body = n.Body
			}
		}
		if !strings.Contains(body, "₹300") || !strings.Contains(body, "₹320") || !strings.Contains(body, "report a problem") {
			t.Errorf("the customer was told %q; want both figures and what to do", body)
		}
	})

	t.Run("nothing collected owes no commission", func(t *testing.T) {
		m.newcomer()
		before := a.owed(m.store.ID)
		o := m.orderIn("delivered")
		none, res := m.cash(o, "vendor", map[string]any{"collected_paise": 0, "note": "Took the fish and shut the door"})
		if res.status != http.StatusOK || none.PaymentStatus != "cod_short" || none.Cash.CollectedPaise != 0 {
			t.Fatalf("nothing collected: %d, %q, %+v", res.status, none.PaymentStatus, none.Cash)
		}
		if got := a.owed(m.store.ID); got != before {
			t.Errorf("the shop's balance moved by %d on a collection of nothing", before-got)
		}
		if n := a.count(`SELECT count(*) FROM ledger_transfers WHERE order_id = $1`, o.ID); n != 0 {
			t.Errorf("%d ledger transfers for nothing collected, want none", n)
		}
	})

	t.Run("more than the bill is a mistake", func(t *testing.T) {
		m.newcomer()
		o := m.orderIn("delivered")
		if _, res := m.cash(o, "vendor", map[string]any{"collected_paise": rohuOrderPaise + 1}); res.status != http.StatusUnprocessableEntity || res.fieldError("collected_paise") == "" {
			t.Errorf("a paisa over: %d %s, want 422 on collected_paise", res.status, res.raw)
		}
		for _, body := range []map[string]any{{}, {"collected_paise": -1}, {"collected_paise": "all of it"}, {"collected_paise": 100, "paid": true}} {
			if _, res := m.cash(o, "vendor", body); res.status != http.StatusUnprocessableEntity && res.status != http.StatusBadRequest {
				t.Errorf("%v: %d, want it refused", body, res.status)
			}
		}
	})
	a.booksBalance()
}

func TestCashCommissionIsOnTheGoodsAndNotTheDeliveryFee(t *testing.T) {
	m := newMarket(t)
	a := m.a
	// Rs 40 to deliver. The order is Rs 320 of fish and Rs 360 to collect.
	if _, res := a.patchProfile(m.vendor, map[string]any{"delivery_fee_paise": 4000}); res.status != http.StatusOK {
		t.Fatalf("set a delivery fee: %d %s", res.status, res.raw)
	}

	full := m.orderIn("delivered")
	if full.TotalPaise != 36000 {
		t.Fatalf("the order came to %d, want 36000", full.TotalPaise)
	}
	if _, res := m.cash(full, "vendor", map[string]any{"collected_paise": 36000}); res.status != http.StatusOK {
		t.Fatalf("record: %d %s", res.status, res.raw)
	}
	if got := -a.owed(m.store.ID); got != 3200 {
		t.Errorf("commission on Rs 360 collected for Rs 320 of fish = %d, want 3200", got)
	}

	// Paid for the fish and not the delivery: commission on all of the fish.
	m.newcomer()
	fishOnly := m.orderIn("delivered")
	if _, res := m.cash(fishOnly, "vendor", map[string]any{"collected_paise": 32000, "note": "Would not pay the delivery charge"}); res.status != http.StatusOK {
		t.Fatalf("record: %d %s", res.status, res.raw)
	}
	if got := -a.owed(m.store.ID); got != 6400 {
		t.Errorf("after a second order paid for its fish only, the shop owes %d, want 6400", got)
	}
}

func TestTheCommissionRateIsTheOneTheOrderWasPlacedUnder(t *testing.T) {
	m := newMarket(t)
	a := m.a
	o := m.orderIn("delivered")

	// The shop's rate is raised after the order was placed.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := a.pool.Exec(ctx, `UPDATE vendors SET commission_bps = 2500 WHERE id = $1`, m.store.ID); err != nil {
		t.Fatal(err)
	}
	if _, res := m.cash(o, "vendor", map[string]any{"collected_paise": rohuOrderPaise}); res.status != http.StatusOK {
		t.Fatalf("record: %d %s", res.status, res.raw)
	}
	if got := -a.owed(m.store.ID); got != rohuCommissionPaise {
		t.Errorf("commission = %d, want the %d of the rate the order was placed under", got, rohuCommissionPaise)
	}

	// An order placed now is under the new one.
	m.newcomer()
	later := m.orderIn("delivered")
	if _, res := m.cash(later, "vendor", map[string]any{"collected_paise": rohuOrderPaise}); res.status != http.StatusOK {
		t.Fatalf("record: %d %s", res.status, res.raw)
	}
	if got := -a.owed(m.store.ID); got != rohuCommissionPaise+8000 {
		t.Errorf("after an order at 25%%, the shop owes %d, want %d", got, rohuCommissionPaise+8000)
	}
}

func TestCashIsRecordedOnlyForDeliveredOrdersAndOnlyByThoseItConcerns(t *testing.T) {
	m := newMarket(t)
	a := m.a
	full := map[string]any{"collected_paise": rohuOrderPaise}

	for _, status := range []string{"placed", "accepted", "preparing", "ready_for_pickup", "out_for_delivery", "declined", "cancelled"} {
		m.newcomer()
		o := m.orderIn(status)
		if _, res := m.cash(o, "vendor", full); res.status != http.StatusConflict || res.errorCode() != "cash_before_delivery" {
			t.Errorf("cash for an order that is %s: %d %s, want 409 cash_before_delivery", status, res.status, res.raw)
		}
	}
	if n := a.count(`SELECT count(*) FROM cash_collections`); n != 0 {
		t.Fatalf("%d collections written for orders that were never delivered", n)
	}

	m.newcomer()
	o := m.orderIn("delivered")
	path := fmt.Sprintf("/v1/vendor/orders/%s/cash", o.ID)

	// Another shop does not know the order exists.
	other, _ := a.openShop("Lake Market Fish", gariahat, 5000)
	if res := a.call(http.MethodPost, path, other, full); res.status != http.StatusNotFound {
		t.Errorf("another shop recording cash for the order: %d, want 404", res.status)
	}
	// The customer has no such button, on their own routes or the shop's.
	if res := a.call(http.MethodPost, fmt.Sprintf("/v1/orders/%s/cash", o.ID), m.customer, full); res.status != http.StatusNotFound && res.status != http.StatusMethodNotAllowed {
		t.Errorf("the customer recording their own payment: %d", res.status)
	}
	if res := a.call(http.MethodPost, path, m.customer, full); res.status != http.StatusForbidden {
		t.Errorf("the customer on the shop's route: %d, want 403", res.status)
	}
	if res := a.call(http.MethodPost, fmt.Sprintf("/v1/admin/orders/%s/cash", o.ID), m.vendor, full); res.status != http.StatusForbidden {
		t.Errorf("the shop on the admin's route: %d, want 403", res.status)
	}
	if res := a.call(http.MethodPost, path, "", full); res.status != http.StatusUnauthorized {
		t.Errorf("signed out: %d, want 401", res.status)
	}
	if res := a.call(http.MethodPost, "/v1/vendor/orders/"+uuid.NewString()+"/cash", m.vendor, full); res.status != http.StatusNotFound {
		t.Errorf("an order that does not exist: %d, want 404", res.status)
	}
	if n := a.count(`SELECT count(*) FROM cash_collections`); n != 0 {
		t.Fatalf("%d collections written by people who may not write them", n)
	}

	// An admin writing down what the shop told them is recorded as the admin's.
	if got, res := m.cash(o, "admin", full); res.status != http.StatusOK || got.PaymentStatus != "paid" {
		t.Fatalf("an admin recording cash: %d %s", res.status, res.raw)
	}
	if n := a.count(`SELECT count(*) FROM cash_collections WHERE order_id = $1 AND collector_role = 'admin'`, o.ID); n != 1 {
		t.Error("the admin's collection is not recorded as an admin's")
	}
}

// The shop taps twice, the app retries, support records it at the same
// moment: however many say it at once, it is said once.
func TestCashRecordedByManyAtOnce(t *testing.T) {
	m := newMarket(t)
	a := m.a
	admin := a.adminToken()

	t.Run("the same amount from everyone is one record and every answer is yes", func(t *testing.T) {
		o := m.orderIn("delivered")
		const callers = 12
		statuses := make([]int, callers)
		var wg sync.WaitGroup
		for i := range callers {
			wg.Add(1)
			go func() {
				defer wg.Done()
				path, token := fmt.Sprintf("/v1/vendor/orders/%s/cash", o.ID), m.vendor
				if i%3 == 0 {
					path, token = fmt.Sprintf("/v1/admin/orders/%s/cash", o.ID), admin
				}
				statuses[i] = a.call(http.MethodPost, path, token, map[string]any{"collected_paise": rohuOrderPaise}).status
			}()
		}
		wg.Wait()
		for i, status := range statuses {
			if status != http.StatusOK {
				t.Errorf("caller %d: %d, want 200", i, status)
			}
		}
		if n := a.count(`SELECT count(*) FROM cash_collections WHERE order_id = $1`, o.ID); n != 1 {
			t.Errorf("%d collections, want 1", n)
		}
		if got := -a.owed(m.store.ID); got != rohuCommissionPaise {
			t.Errorf("commission charged = %d, want once (%d)", got, rohuCommissionPaise)
		}
	})

	t.Run("two different amounts: one stands and the other is told so", func(t *testing.T) {
		m.newcomer()
		before := -a.owed(m.store.ID)
		o := m.orderIn("delivered")
		bodies := []map[string]any{
			{"collected_paise": rohuOrderPaise},
			{"collected_paise": 20000, "note": "Paid Rs 200"},
		}
		statuses := make([]int, len(bodies))
		var wg sync.WaitGroup
		for i, body := range bodies {
			wg.Add(1)
			go func() {
				defer wg.Done()
				statuses[i] = a.call(http.MethodPost, fmt.Sprintf("/v1/vendor/orders/%s/cash", o.ID), m.vendor, body).status
			}()
		}
		wg.Wait()
		wins := 0
		for _, status := range statuses {
			switch status {
			case http.StatusOK:
				wins++
			case http.StatusConflict:
			default:
				t.Fatalf("statuses %v, want one 200 and one 409", statuses)
			}
		}
		if wins != 1 {
			t.Fatalf("statuses %v, want one 200 and one 409", statuses)
		}
		seen, _ := a.getOrder("/v1/vendor/orders/"+o.ID.String(), m.vendor)
		wantCollected, wantCommission, wantPayment := int32(rohuOrderPaise), rohuCommissionPaise, "paid"
		if statuses[1] == http.StatusOK {
			wantCollected, wantCommission, wantPayment = 20000, 2000, "cod_short"
		}
		if seen.Cash == nil || seen.Cash.CollectedPaise != wantCollected || seen.PaymentStatus != wantPayment {
			t.Errorf("the order shows %+v, %s; want the winner's %d, %s", seen.Cash, seen.PaymentStatus, wantCollected, wantPayment)
		}
		if got := -a.owed(m.store.ID) - before; got != wantCommission {
			t.Errorf("commission for the order = %d, want the winner's %d", got, wantCommission)
		}
	})
	a.booksBalance()
}

func TestAShopsTakingsAreWhatItCollected(t *testing.T) {
	m := newMarket(t)
	a := m.a

	delivered := m.orderIn("delivered")
	m.newcomer()
	alsoDelivered := m.orderIn("delivered")

	// Two orders out, no cash recorded: nothing has come in yet.
	s := m.stats()
	if s.DeliveredToday != 2 || s.RevenueTodayPaise != 0 || s.CashToRecordCount != 2 || s.CashToRecordPaise != 2*rohuOrderPaise || s.BalancePaise != 0 {
		t.Fatalf("two delivered, none recorded: %+v", s)
	}

	m.cash(delivered, "vendor", map[string]any{"collected_paise": rohuOrderPaise})
	m.cash(alsoDelivered, "vendor", map[string]any{"collected_paise": 25000, "note": "Short by Rs 70"})
	s = m.stats()
	if s.RevenueTodayPaise != rohuOrderPaise+25000 || s.CashToRecordCount != 0 || s.CashToRecordPaise != 0 {
		t.Errorf("after recording Rs 320 and Rs 250: %+v", s)
	}
	// Rs 32 and Rs 25 owed to the platform.
	if s.BalancePaise != -(rohuCommissionPaise + 2500) {
		t.Errorf("balance = %d, want %d", s.BalancePaise, -(rohuCommissionPaise + 2500))
	}

	// Cash for an order delivered yesterday, recorded today, is today's taking.
	m.newcomer()
	yesterdays := m.orderIn("delivered")
	a.now = a.now.Add(24 * time.Hour)
	if s = m.stats(); s.RevenueTodayPaise != 0 || s.CashToRecordCount != 1 {
		t.Fatalf("the next morning: %+v, want nothing taken yet and one order to record", s)
	}
	m.cash(yesterdays, "vendor", map[string]any{"collected_paise": rohuOrderPaise})
	if s = m.stats(); s.RevenueTodayPaise != rohuOrderPaise || s.CashToRecordCount != 0 || s.DeliveredToday != 0 {
		t.Errorf("after recording yesterday's cash today: %+v", s)
	}
}

// Rolling the migration back and applying it again is what a database that
// already holds delivered orders goes through: each order the old rule called
// paid gets the collection it was assumed to have had, and the books balance.
func TestOrdersPaidUnderTheOldRuleGetTheirCollections(t *testing.T) {
	m := newMarket(t)
	a := m.a
	recorded := m.orderIn("delivered")
	m.cash(recorded, "vendor", map[string]any{"collected_paise": rohuOrderPaise})
	m.newcomer()
	unrecorded := m.orderIn("delivered")
	m.newcomer()
	open := m.orderIn("preparing")
	m.newcomer()
	cancelled := m.orderIn("cancelled")

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	migrator, err := db.NewMigrator(dbtest.DirectURL(t, a.pool))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = migrator.Close() }()
	if version, err := migrator.Down(ctx); err != nil || version != 27 {
		t.Fatalf("roll back: version %d, %v", version, err)
	}
	// Back under the old rule, delivered is paid.
	if n := a.count(`SELECT count(*) FROM orders WHERE status = 'delivered' AND payment_status = 'paid'`); n != 2 {
		t.Fatalf("%d delivered orders read as paid under the old rule, want 2", n)
	}
	if _, err := migrator.Up(ctx); err != nil {
		t.Fatalf("apply again: %v", err)
	}

	for _, o := range []orders.Response{recorded, unrecorded} {
		if n := a.count(`SELECT count(*) FROM cash_collections WHERE order_id = $1 AND collector_role = 'system' AND collected_paise = due_paise AND commission_paise = $2`,
			o.ID, rohuCommissionPaise); n != 1 {
			t.Errorf("order %s: %d collections carried over in full, want 1", o.Number, n)
		}
	}
	for _, o := range []orders.Response{open, cancelled} {
		if n := a.count(`SELECT count(*) FROM cash_collections WHERE order_id = $1`, o.ID); n != 0 {
			t.Errorf("order %s was never delivered and has a collection", o.Number)
		}
	}
	if got := -a.owed(m.store.ID); got != 2*rohuCommissionPaise {
		t.Errorf("the shop owes %d, want commission on the two delivered orders (%d)", got, 2*rohuCommissionPaise)
	}
	if n := a.count(`SELECT count(*) FROM orders WHERE commission_bps <> 1000`); n != 0 {
		t.Errorf("%d orders lost the rate they were placed under", n)
	}
	a.booksBalance()
}

func TestOrderListsNarrowedByPayment(t *testing.T) {
	m := newMarket(t)
	a := m.a
	toRecord := m.orderIn("delivered")
	m.newcomer()
	paid := m.orderIn("delivered")
	m.cash(paid, "vendor", map[string]any{"collected_paise": rohuOrderPaise})
	m.newcomer()
	short := m.orderIn("delivered")
	m.cash(short, "vendor", map[string]any{"collected_paise": 100, "note": "Paid Re 1"})
	m.newcomer()
	onItsWay := m.orderIn("out_for_delivery")
	m.newcomer()
	if _, res := m.act(m.placed(), "customer", "cancel"); res.status != http.StatusOK {
		t.Fatalf("cancel: %d %s", res.status, res.raw)
	}

	numbers := func(path, token string) string {
		t.Helper()
		var found []string
		for _, o := range a.orderPage(path, token).Items {
			found = append(found, o.Number)
		}
		return strings.Join(found, " ")
	}
	admin := a.adminToken()
	for path, want := range map[string]string{
		// What the shop still has to do: deliveries with no cash recorded.
		"/v1/vendor/orders?status=delivered&payment=cod_due": toRecord.Number,
		// Cash is owed on an order still on its way, too.
		"/v1/vendor/orders?payment=cod_due":   onItsWay.Number + " " + toRecord.Number,
		"/v1/vendor/orders?payment=paid":      paid.Number,
		"/v1/vendor/orders?payment=cod_short": short.Number,
	} {
		if got := numbers(path, m.vendor); got != want {
			t.Errorf("%s: %q, want %q", path, got, want)
		}
	}
	if got := numbers("/v1/admin/orders?payment=cod_short", admin); got != short.Number {
		t.Errorf("the admin's short collections: %q, want %q", got, short.Number)
	}
	if got := len(a.orderPage("/v1/vendor/orders?payment=void", m.vendor).Items); got != 1 {
		t.Errorf("%d orders ended with nothing owed, want the cancelled one", got)
	}
	for _, token := range []string{m.vendor, admin} {
		path := "/v1/vendor/orders?payment=bitcoin"
		if token == admin {
			path = "/v1/admin/orders?payment=bitcoin"
		}
		if res := a.call(http.MethodGet, path, token, nil); res.status != http.StatusBadRequest || res.errorCode() != "invalid_payment" {
			t.Errorf("%s: %d %s, want 400 invalid_payment", path, res.status, res.raw)
		}
	}
}
