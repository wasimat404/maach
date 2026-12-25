package main

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"maach/services/api/internal/orders"
	"maach/services/api/internal/platform/dbtest"
)

// A cash order holds a store's fish from the moment it is placed and costs
// whoever placed it nothing. The tests here are the ways that could be used
// against a store, each stopped.

func TestACustomerHasOnlySoManyOrdersUnderWay(t *testing.T) {
	m := newMarket(t)
	a := m.a

	var open []orders.Response
	keys := make([]string, orders.MaxOpenOrders)
	for i := range orders.MaxOpenOrders {
		keys[i] = uuid.NewString()
		o, res := a.order(m.customer, keys[i], m.cod(line(m.rohu, "whole", 1000)))
		if res.status != http.StatusCreated {
			t.Fatalf("order %d: %d %s", i+1, res.status, res.raw)
		}
		open = append(open, o)
	}

	_, res := a.order(m.customer, uuid.NewString(), m.cod(line(m.rohu, "whole", 1000)))
	wantCode(t, res, http.StatusConflict, "too_many_open_orders")
	if grams, _ := a.stock(m.rohu.ID); grams != 12000-1000*orders.MaxOpenOrders {
		t.Errorf("stock = %d g: the refused order took fish", grams)
	}

	t.Run("a retry of an order already placed is still answered with it", func(t *testing.T) {
		again, res := a.order(m.customer, keys[0], m.cod(line(m.rohu, "whole", 1000)))
		if res.status != http.StatusOK || again.ID != open[0].ID {
			t.Fatalf("retry at the limit: %d %s", res.status, res.raw)
		}
	})

	t.Run("somebody else is not affected", func(t *testing.T) {
		neighbour := a.customer()
		theirHome := a.addAddress(neighbour, home())
		_, res := a.order(neighbour, uuid.NewString(), map[string]any{
			"vendor_id": m.store.ID, "address_id": theirHome.ID, "payment_method": "cod",
			"items": []map[string]any{line(m.rohu, "whole", 1000)},
		})
		if res.status != http.StatusCreated {
			t.Fatalf("a neighbour's order: %d %s", res.status, res.raw)
		}
	})

	t.Run("an order that is finished makes room for another", func(t *testing.T) {
		m.walk(open[0], "delivered")
		if _, res := a.order(m.customer, uuid.NewString(), m.cod(line(m.rohu, "whole", 1000))); res.status != http.StatusCreated {
			t.Fatalf("after a delivery: %d %s", res.status, res.raw)
		}
	})
}

// Counting and then inserting would let requests sent together all see room
// for one more. They are taken one at a time instead.
func TestTheLimitOnOpenOrdersCannotBeRaced(t *testing.T) {
	m := newMarket(t)
	a := m.a
	for range orders.MaxOpenOrders - 1 {
		m.placed()
	}

	const together = 8
	statuses := make([]int, together)
	var wg sync.WaitGroup
	for i := range together {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, res := a.order(m.customer, uuid.NewString(), m.cod(line(m.rohu, "whole", 500)))
			statuses[i] = res.status
		}()
	}
	wg.Wait()

	placed := 0
	for _, status := range statuses {
		switch status {
		case http.StatusCreated:
			placed++
		case http.StatusConflict:
		default:
			t.Errorf("unexpected status %d", status)
		}
	}
	if placed != 1 {
		t.Fatalf("%d of %d simultaneous orders were placed with room for one", placed, together)
	}
	if n := a.count(`SELECT count(*) FROM orders WHERE status = 'placed'`); n != orders.MaxOpenOrders {
		t.Fatalf("%d orders under way, want %d", n, orders.MaxOpenOrders)
	}
}

func TestOrdersThatKeepFallingThroughPauseTheAccount(t *testing.T) {
	m := newMarket(t)
	a := m.a

	// Placing and cancelling holds the fish for as long as each order lasts.
	// A store that is not looking does the cancelling for you, ten minutes on.
	for i := range orders.MaxFellThroughPerDay {
		o := m.placed()
		if i%2 == 0 {
			if _, res := m.act(o, "customer", "cancel"); res.status != http.StatusOK {
				t.Fatalf("cancel %d: %d %s", i+1, res.status, res.raw)
			}
			continue
		}
		if _, res := m.act(o, "vendor", "decline"); res.status != http.StatusOK {
			t.Fatalf("decline %d: %d %s", i+1, res.status, res.raw)
		}
	}
	if grams, _ := a.stock(m.rohu.ID); grams != 12000 {
		t.Fatalf("stock = %d g, want all of it back", grams)
	}

	_, res := a.order(m.customer, uuid.NewString(), m.cod(line(m.rohu, "whole", 1000)))
	wantCode(t, res, http.StatusTooManyRequests, "ordering_paused")
	if grams, _ := a.stock(m.rohu.ID); grams != 12000 {
		t.Errorf("stock = %d g: the refused order took fish", grams)
	}

	t.Run("somebody else is not affected", func(t *testing.T) {
		paused, pausedHome := m.customer, m.home
		m.newcomer()
		m.walk(m.placed(), "delivered")
		m.customer, m.home = paused, pausedHome
	})

	t.Run("a day later the account may order again", func(t *testing.T) {
		a.now = a.now.Add(24*time.Hour + time.Minute)
		if _, res := a.order(m.customer, uuid.NewString(), m.cod(line(m.rohu, "whole", 1000))); res.status != http.StatusCreated {
			t.Fatalf("the next day: %d %s", res.status, res.raw)
		}
	})
}

// Delivered orders are what a customer is for. They never count against one.
func TestOrdersThatArriveDoNotPauseAnyone(t *testing.T) {
	m := newMarket(t)
	for range orders.MaxFellThroughPerDay + 2 {
		m.walk(m.placed(), "delivered")
	}
	m.placed()
}

// An owner who could buy from their own counter could deliver the order to
// themselves and review it.
func TestAStoreOwnerCannotOrderFromTheirOwnStore(t *testing.T) {
	m := newMarket(t)
	a := m.a
	ownersHome := a.addAddress(m.vendor, home())
	basket := map[string]any{
		"vendor_id": m.store.ID, "address_id": ownersHome.ID,
		"items": []map[string]any{line(m.rohu, "whole", 1000)},
	}

	wantCode(t, a.call(http.MethodPost, "/v1/cart/price", m.vendor, basket), http.StatusForbidden, "own_store")
	_, res := a.order(m.vendor, uuid.NewString(), with(basket, map[string]any{"payment_method": "cod"}))
	wantCode(t, res, http.StatusForbidden, "own_store")
	if n := a.count(`SELECT count(*) FROM orders`); n != 0 {
		t.Fatalf("%d orders exist", n)
	}
	if grams, _ := a.stock(m.rohu.ID); grams != 12000 {
		t.Errorf("stock = %d g: the refused order took fish", grams)
	}

	// The owner of one store is an ordinary customer at another.
	otherVendor, otherStore := a.openShop("Lake Market", north(800), 5000)
	katla := a.addItem(otherVendor, a.listing("katla"))
	_, res = a.order(m.vendor, uuid.NewString(), map[string]any{
		"vendor_id": otherStore.ID, "address_id": ownersHome.ID, "payment_method": "cod",
		"items": []map[string]any{line(katla, "whole", 1000)},
	})
	if res.status != http.StatusCreated {
		t.Fatalf("an owner buying somewhere else: %d %s", res.status, res.raw)
	}
}

// Between seeing a total and confirming it, the store may change a price. The
// order then is not the one the customer agreed to, and is not placed.
func TestAnOrderIsNotPlacedAtATotalTheCustomerDidNotSee(t *testing.T) {
	m := newMarket(t)
	a := m.a
	basket := func() map[string]any { return m.cod(line(m.rohu, "whole", 1000)) }

	var shown orders.QuoteResponse
	res := a.call(http.MethodPost, "/v1/cart/price", m.customer, m.cart(line(m.rohu, "whole", 1000)))
	if res.status != http.StatusOK {
		t.Fatalf("price: %d %s", res.status, res.raw)
	}
	res.into(t, &shown)

	if _, res := a.patchItem(m.vendor, m.rohu.ID, map[string]any{"price_per_kg_paise": 99000}); res.status != http.StatusOK {
		t.Fatalf("raise the price: %d %s", res.status, res.raw)
	}

	_, res = a.order(m.customer, uuid.NewString(), with(basket(), map[string]any{"expected_total_paise": shown.TotalPaise}))
	wantCode(t, res, http.StatusConflict, "price_changed")
	if n := a.count(`SELECT count(*) FROM orders`); n != 0 {
		t.Fatalf("%d orders exist after a refused one", n)
	}
	if grams, _ := a.stock(m.rohu.ID); grams != 12000 {
		t.Errorf("stock = %d g: the refused order took fish", grams)
	}

	// Shown the new total, the customer may agree to it.
	var now orders.QuoteResponse
	a.call(http.MethodPost, "/v1/cart/price", m.customer, m.cart(line(m.rohu, "whole", 1000))).into(t, &now)
	if now.TotalPaise == shown.TotalPaise {
		t.Fatal("the total did not change with the price")
	}
	o, res := a.order(m.customer, uuid.NewString(), with(basket(), map[string]any{"expected_total_paise": now.TotalPaise}))
	if res.status != http.StatusCreated || int64(o.TotalPaise) != now.TotalPaise {
		t.Fatalf("order at the new total: %d %s", res.status, res.raw)
	}

	t.Run("a total of nothing is not a total", func(t *testing.T) {
		_, res := a.order(m.customer, uuid.NewString(), with(basket(), map[string]any{"expected_total_paise": 0}))
		wantCode(t, res, http.StatusUnprocessableEntity, "validation_failed")
	})
}

// A store that refills to the limit while an order is open does not end up
// over the limit when that order falls through.
func TestReturnedStockStopsAtTheLimit(t *testing.T) {
	m := newMarket(t)
	a := m.a
	o := m.placed()
	if _, res := a.patchItem(m.vendor, m.rohu.ID, map[string]any{"stock_grams": 2_000_000}); res.status != http.StatusOK {
		t.Fatalf("refill: %d %s", res.status, res.raw)
	}
	if _, res := m.act(o, "customer", "cancel"); res.status != http.StatusOK {
		t.Fatalf("cancel: %d %s", res.status, res.raw)
	}
	if grams, _ := a.stock(m.rohu.ID); grams != 2_000_000 {
		t.Fatalf("stock = %d g, want it held at 2,000,000", grams)
	}
}

// Orders are swept oldest first. If one that cannot be declined ended the
// sweep, it would head every sweep after it and nothing would time out again.
func TestOneOrderThatCannotBeDeclinedDoesNotStopTheSweep(t *testing.T) {
	m := newMarket(t)
	a := m.a
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	stuck := m.placed()
	a.now = a.now.Add(time.Minute)
	m.newcomer()
	behind := m.placed()
	customerBehind := m.customer

	// Whatever might go wrong with one order, stood in for by a trigger that
	// refuses every change to it.
	if _, err := dbtest.Owner(t, a.pool).Exec(ctx, fmt.Sprintf(`
		CREATE FUNCTION refuse_change() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN RAISE EXCEPTION 'this order cannot be changed'; END $$;
		CREATE TRIGGER stuck_order BEFORE UPDATE ON orders
		    FOR EACH ROW WHEN (OLD.id = '%s') EXECUTE FUNCTION refuse_change()`, stuck.ID)); err != nil {
		t.Fatal(err)
	}

	a.now = a.now.Add(orders.VendorTimeout + time.Minute)
	declined, err := a.orders.DeclineUnanswered(ctx, 100)
	if declined != 1 || err == nil {
		t.Fatalf("declined %d (%v); want the order behind the stuck one declined, and the failure reported", declined, err)
	}
	if got, _ := a.getOrder("/v1/orders/"+behind.ID.String(), customerBehind); got.Status != "declined" {
		t.Fatalf("the order behind the stuck one is %q", got.Status)
	}
	if n := a.count(`SELECT count(*) FROM orders WHERE id = $1 AND status = 'placed'`, stuck.ID); n != 1 {
		t.Fatal("the stuck order changed")
	}
	// Its failure is in the log with its id, which is how it gets found.
	if a.logs.FilterMessage("could not decline an unanswered order").FilterFieldKey("order_id").Len() != 1 {
		t.Errorf("the stuck order was not logged: %v", a.logs.All())
	}
}
