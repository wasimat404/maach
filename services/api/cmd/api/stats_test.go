package main

import (
	"net/http"
	"testing"
	"time"

	"maach/services/api/internal/orders"
	"maach/services/api/internal/vendors"
)

// stats reads the store dashboard's numbers as its owner.
func (m *market) stats() orders.StatsResponse {
	m.a.t.Helper()
	res := m.a.call(http.MethodGet, "/v1/vendor/stats", m.vendor, nil)
	if res.status != http.StatusOK {
		m.a.t.Fatalf("stats: %d %s", res.status, res.raw)
	}
	var s orders.StatsResponse
	res.into(m.a.t, &s)
	return s
}

func TestAStoresDayAtAGlance(t *testing.T) {
	m := newMarket(t)
	a := m.a
	midnight := time.Date(2026, time.December, 15, 0, 0, 0, 0, vendors.IST)

	quiet := m.stats()
	if !quiet.Since.Equal(midnight) || quiet.AwaitingCount != 0 || quiet.InProgressCount != 0 || quiet.ReceivedToday != 0 ||
		quiet.DeliveredToday != 0 || quiet.RevenueTodayPaise != 0 || quiet.LowStock == nil || len(quiet.LowStock) != 0 {
		t.Fatalf("a store with no orders: %+v", quiet)
	}

	// Tuesday, 10:00: one order waits, one is being prepared, two are
	// delivered, one is declined and one cancelled. Each is 1 kg of rohu at
	// Rs 320.
	m.placed()
	m.orderIn("preparing")
	m.orderIn("delivered")
	m.orderIn("delivered")
	if _, res := m.act(m.placed(), "vendor", "decline"); res.status != http.StatusOK {
		t.Fatalf("decline: %d", res.status)
	}
	if _, res := m.act(m.placed(), "customer", "cancel"); res.status != http.StatusOK {
		t.Fatalf("cancel: %d", res.status)
	}

	// Takings are cash recorded, which is its own test (cash_test.go); here
	// the two deliveries are still to be recorded.
	busy := m.stats()
	if busy.AwaitingCount != 1 || busy.InProgressCount != 1 || busy.ReceivedToday != 6 || busy.DeliveredToday != 2 ||
		busy.RevenueTodayPaise != 0 || busy.CashToRecordCount != 2 || busy.CashToRecordPaise != 64000 {
		t.Errorf("Tuesday at ten: %+v, want 1 waiting, 1 in progress, 6 received, 2 delivered with Rs 640 to record", busy)
	}

	t.Run("the day turns at midnight in India, not in UTC", func(t *testing.T) {
		// 23:59 on Tuesday in India is still Tuesday there (18:29 UTC).
		a.now = midnight.Add(24*time.Hour - time.Minute)
		if late := m.stats(); late.ReceivedToday != 6 || late.DeliveredToday != 2 || !late.Since.Equal(midnight) {
			t.Errorf("a minute before midnight: %+v", late)
		}
		// 00:01 on Wednesday: a new day. What is still open stays open.
		a.now = midnight.Add(24*time.Hour + time.Minute)
		next := m.stats()
		if !next.Since.Equal(midnight.Add(24*time.Hour)) || next.ReceivedToday != 0 || next.DeliveredToday != 0 || next.RevenueTodayPaise != 0 {
			t.Errorf("a minute after midnight: %+v, want a fresh day", next)
		}
		if next.AwaitingCount != 1 || next.InProgressCount != 1 {
			t.Errorf("open orders across midnight: %d waiting, %d in progress, want 1 and 1", next.AwaitingCount, next.InProgressCount)
		}
	})

	t.Run("an order placed yesterday and delivered today counts as today's delivery", func(t *testing.T) {
		a.now = midnight.Add(24*time.Hour + 9*time.Hour) // Wednesday, 09:00; the store opens at some hour before this
		res := a.call(http.MethodGet, "/v1/vendor/orders?status=preparing", m.vendor, nil)
		var page struct{ Items []orders.Response }
		res.into(t, &page)
		if len(page.Items) != 1 {
			t.Fatalf("%d orders being prepared, want Tuesday's one", len(page.Items))
		}
		o := page.Items[0]
		for _, action := range []string{"ready", "out-for-delivery", "delivered"} {
			var step result
			if o, step = m.act(o, "vendor", action); step.status != http.StatusOK {
				t.Fatalf("%s: %d %s", action, step.status, step.raw)
			}
		}
		if o.DeliveredAt == nil || !o.DeliveredAt.Equal(a.now) {
			t.Errorf("delivered_at = %v, want the service's clock, %v", o.DeliveredAt, a.now)
		}
		if s := m.stats(); s.ReceivedToday != 0 || s.DeliveredToday != 1 || s.InProgressCount != 0 {
			t.Errorf("Wednesday at nine: %+v, want nothing received and 1 delivered", s)
		}
	})
}

func TestStatsListWhatIsRunningOut(t *testing.T) {
	m := newMarket(t)
	a := m.a
	// Rohu: 12 kg, sold from 500 g. Three minimum orders are 1.5 kg.
	if low := m.stats().LowStock; len(low) != 0 {
		t.Fatalf("12 kg of rohu is not low: %+v", low)
	}

	stock := func(item string, grams int) {
		t.Helper()
		if _, res := a.patchItem(m.vendor, m.rohu.ID, map[string]any{"stock_grams": grams}); res.status != http.StatusOK {
			t.Fatalf("set %s stock: %d %s", item, res.status, res.raw)
		}
	}
	stock("rohu", 1500)
	if low := m.stats().LowStock; len(low) != 0 {
		t.Errorf("exactly three minimum orders left is not low yet: %+v", low)
	}
	stock("rohu", 1250)
	low := m.stats().LowStock
	if len(low) != 1 || low[0].ID != m.rohu.ID || low[0].Names["en"] != "Rohu" || low[0].StockGrams != 1250 ||
		low[0].MinOrderGrams != 500 || low[0].Status != "in_stock" {
		t.Fatalf("1.25 kg of rohu: %+v", low)
	}

	t.Run("sold out through an order is listed, emptiest first", func(t *testing.T) {
		katla := a.addItem(m.vendor, with(a.listing("katla"), map[string]any{"stock_grams": 1000}))
		if _, res := a.order(m.customer, "sold-out-katla-1", m.cod(line(katla, "whole", 1000))); res.status != http.StatusCreated {
			t.Fatalf("buy the last katla: %d %s", res.status, res.raw)
		}
		low := m.stats().LowStock
		if len(low) != 2 || low[0].ID != katla.ID || low[0].Status != "sold_out" || low[0].StockGrams != 0 || low[1].ID != m.rohu.ID {
			t.Errorf("low stock = %+v, want katla (sold out) then rohu", low)
		}
	})

	t.Run("what the store switched off itself is not reported back to it", func(t *testing.T) {
		if _, res := a.patchItem(m.vendor, m.rohu.ID, map[string]any{"status": "out_of_stock"}); res.status != http.StatusOK {
			t.Fatalf("switch rohu off: %d %s", res.status, res.raw)
		}
		for _, item := range m.stats().LowStock {
			if item.ID == m.rohu.ID {
				t.Errorf("rohu, switched off by the store, is listed as low")
			}
		}
	})

	t.Run("only the store's owner may ask", func(t *testing.T) {
		if res := a.call(http.MethodGet, "/v1/vendor/stats", m.customer, nil); res.status != http.StatusForbidden && res.status != http.StatusNotFound {
			t.Errorf("a customer: %d, want 403 or 404", res.status)
		}
		if res := a.call(http.MethodGet, "/v1/vendor/stats", "", nil); res.status != http.StatusUnauthorized {
			t.Errorf("without a token: %d, want 401", res.status)
		}
		other, _ := a.openShop("Lake Market Machher Dokan", gariahat, 5000)
		res := a.call(http.MethodGet, "/v1/vendor/stats", other, nil)
		var s orders.StatsResponse
		res.into(t, &s)
		if res.status != http.StatusOK || s.ReceivedToday != 0 || len(s.LowStock) != 0 {
			t.Errorf("another store sees this one's day: %d %+v", res.status, s)
		}
	})
}
