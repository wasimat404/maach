package main

import (
	"net/http"
	"testing"
	"time"

	"maach/services/api/internal/geo"
	"maach/services/api/internal/orders"
	"maach/services/api/internal/vendors"
)

// deliveredAfter places an order and has the store deliver it so many minutes
// later.
func (m *market) deliveredAfter(minutes int) orders.Response {
	m.a.t.Helper()
	o := m.placed()
	m.a.now = m.a.now.Add(time.Duration(minutes) * time.Minute)
	return m.walk(o, "delivered")
}

// usualTimes reads the store's usual delivery time from each place a customer
// meets it: the list of stores nearby, the store's own page, the price of a
// cart, and an order.
func (m *market) usualTimes(order orders.Response) map[string]*int16 {
	m.a.t.Helper()
	a := m.a
	a.clearStorefrontCache()
	said := map[string]*int16{}

	point := geo.Point{Lat: 22.5177, Lng: 88.3653}
	for _, shop := range a.nearby(point, "").Items {
		if shop.ID == m.store.ID {
			said["the list of stores"] = shop.UsualDeliveryMinutes
		}
	}
	if _, listed := said["the list of stores"]; !listed {
		a.t.Fatal("the store is not in the list of stores near the customer")
	}
	page, res := a.shopPage(m.store.Slug, "")
	if res.status != http.StatusOK {
		a.t.Fatalf("shop page: %d %s", res.status, res.raw)
	}
	said["the store's page"] = page.Shop.UsualDeliveryMinutes

	res = a.call(http.MethodPost, "/v1/cart/price", m.customer, m.cart(line(m.rohu, "whole", 1000)))
	var quote orders.QuoteResponse
	res.into(a.t, &quote)
	said["the cart"] = quote.Store.UsualDeliveryMinutes

	got, res := a.getOrder("/v1/orders/"+order.ID.String(), m.customer)
	if res.status != http.StatusOK {
		a.t.Fatalf("order: %d %s", res.status, res.raw)
	}
	said["the order"] = got.Store.UsualDeliveryMinutes
	return said
}

func (m *market) wantUsual(t *testing.T, order orders.Response, want int16, when string) {
	t.Helper()
	for where, got := range m.usualTimes(order) {
		switch {
		case want == 0 && got != nil:
			t.Errorf("%s: %s says %d minutes, want nothing said", when, where, *got)
		case want != 0 && (got == nil || *got != want):
			t.Errorf("%s: %s says %v, want %d minutes", when, where, deref(got), want)
		}
	}
}

func deref(minutes *int16) any {
	if minutes == nil {
		return nil
	}
	return *minutes
}

// A store's usual delivery time is measured from its own deliveries and said
// wherever a customer decides whether to order.
func TestAStoresUsualDeliveryTime(t *testing.T) {
	m := newMarket(t)
	a := m.a

	var last orders.Response
	for _, minutes := range []int{30, 60, 40, 50} {
		last = m.deliveredAfter(minutes)
	}
	m.wantUsual(t, last, 0, "after four deliveries")

	// The fifth takes 44 minutes. In order they are 30, 40, 44, 50, 60: the
	// middle one, to the nearest five.
	last = m.deliveredAfter(44)
	m.wantUsual(t, last, 45, "after five deliveries")

	t.Run("one very slow delivery does not move the middle", func(t *testing.T) {
		last = m.deliveredAfter(170)
		// 30, 40, 44, 50, 60, 170: halfway between 44 and 50.
		m.wantUsual(t, last, 45, "after a slow one")
	})

	t.Run("it follows the store getting slower", func(t *testing.T) {
		for range 3 {
			last = m.deliveredAfter(75)
		}
		// 30, 40, 44, 50, 60, 75, 75, 75, 170.
		m.wantUsual(t, last, 60, "after three more at 75")
	})

	t.Run("a cancelled order and one still on its way are not deliveries", func(t *testing.T) {
		before := a.now
		cancelled := m.placed()
		a.now = a.now.Add(3 * time.Hour)
		if _, res := m.act(cancelled, "customer", "cancel"); res.status != http.StatusOK {
			t.Fatalf("cancel: %d %s", res.status, res.raw)
		}
		a.now = before
		m.wantUsual(t, last, 60, "after a cancellation")
	})

	t.Run("a figure worked out long ago is not said", func(t *testing.T) {
		before := a.now
		defer func() { a.now = before }()
		a.now = last.DeliveredAt.Add(vendors.DeliveryTimeWindow)
		m.wantUsual(t, last, 60, "on the last day")
		a.now = last.DeliveredAt.Add(vendors.DeliveryTimeWindow + time.Second)
		m.wantUsual(t, last, 0, "a second after the last day")
	})
}

// Old deliveries stop counting, and a store that has only one recent delivery
// has no usual time, whatever it used to have.
func TestAUsualDeliveryTimeIsMadeOfRecentDeliveries(t *testing.T) {
	m := newMarket(t)
	a := m.a
	var last orders.Response
	for range 5 {
		last = m.deliveredAfter(30)
	}
	m.wantUsual(t, last, 30, "after five half-hour deliveries")

	// Five weeks on, at the same hour of a day the store is open, it delivers once.
	a.now = tuesdayMorning.AddDate(0, 0, 35)
	last = m.deliveredAfter(90)
	m.wantUsual(t, last, 0, "after one delivery in five weeks")
	if n := a.count(`SELECT count(*) FROM vendors WHERE id = $1 AND typical_delivery_minutes IS NULL AND typical_delivery_as_of IS NULL`, m.store.ID); n != 1 {
		t.Fatal("the store still has a figure on record")
	}

	for range 4 {
		last = m.deliveredAfter(90)
	}
	m.wantUsual(t, last, 90, "after five recent deliveries")
}

// Orders delivered in no time at all, as a test or a demonstration does it,
// still give a figure a person can read.
func TestAUsualDeliveryTimeIsNeverUnderFiveMinutes(t *testing.T) {
	m := newMarket(t)
	var last orders.Response
	for range 5 {
		last = m.deliveredAfter(0)
	}
	m.wantUsual(t, last, 5, "after five instant deliveries")
}
