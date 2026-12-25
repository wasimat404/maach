package main

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"maach/services/api/internal/dbgen"
	"maach/services/api/internal/orders"
	"maach/services/api/internal/vendors"
)

// The days of the week as a regular order names them.
const (
	sunday    = 0
	tuesday   = 2
	wednesday = 3
	thursday  = 4
)

// onTuesdayAt is that time of day on the Tuesday every market starts on.
func onTuesdayAt(hour, minute int) time.Time {
	return time.Date(2026, time.December, 15, hour, minute, 0, 0, vendors.IST)
}

// regularOf is the body that sets up a regular order of a kilo of the
// market's rohu on some days at a time of day.
func (m *market) regularOf(placeAt string, weekdays ...int) map[string]any {
	return with(m.cart(line(m.rohu, "whole", 1000)), map[string]any{"weekdays": weekdays, "place_at": placeAt})
}

func (a *app) setUpRegular(token string, body map[string]any) (orders.RegularResponse, result) {
	a.t.Helper()
	res := a.call(http.MethodPost, "/v1/me/regular-orders", token, body)
	var regular orders.RegularResponse
	if res.status == http.StatusCreated {
		res.into(a.t, &regular)
	}
	return regular, res
}

// regular sets one up and fails the test if it is refused.
func (m *market) regular(placeAt string, weekdays ...int) orders.RegularResponse {
	m.a.t.Helper()
	regular, res := m.a.setUpRegular(m.customer, m.regularOf(placeAt, weekdays...))
	if res.status != http.StatusCreated {
		m.a.t.Fatalf("set up a regular order: %d %s", res.status, res.raw)
	}
	return regular
}

func (a *app) getRegular(token string, id uuid.UUID) (orders.RegularResponse, result) {
	a.t.Helper()
	res := a.call(http.MethodGet, "/v1/me/regular-orders/"+id.String(), token, nil)
	var regular orders.RegularResponse
	if res.status == http.StatusOK {
		res.into(a.t, &regular)
	}
	return regular, res
}

func (a *app) changeRegular(token string, id uuid.UUID, body map[string]any) (orders.RegularResponse, result) {
	a.t.Helper()
	res := a.call(http.MethodPatch, "/v1/me/regular-orders/"+id.String(), token, body)
	var regular orders.RegularResponse
	if res.status == http.StatusOK {
		res.into(a.t, &regular)
	}
	return regular, res
}

// placeDue is the worker's minute: it places the regular orders whose time has come.
func (a *app) placeDue() {
	a.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := a.orders.PlaceDueRegularOrders(ctx, 100); err != nil {
		a.t.Fatalf("place due regular orders: %v", err)
	}
}

// ordersOf is how many orders a customer has.
func (a *app) ordersOf(token string) []orders.Response {
	a.t.Helper()
	return a.orderPage("/v1/orders", token).Items
}

func nextOn(regular orders.RegularResponse) string {
	if regular.NextOn == nil {
		return "never"
	}
	return *regular.NextOn
}

func TestARegularOrderIsPlacedOnItsDays(t *testing.T) {
	m := newMarket(t)
	a := m.a

	regular := m.regular("11:00", thursday, tuesday)
	if regular.Status != "active" || regular.PlaceAt != "11:00" || len(regular.Weekdays) != 2 || regular.Weekdays[0] != tuesday || regular.Weekdays[1] != thursday {
		t.Fatalf("as set up: %+v", regular)
	}
	if regular.Store.Name != "Gariahat Fish Centre" || regular.Address.Label != "Home" || regular.Address.Removed ||
		len(regular.Items) != 1 || regular.Items[0].Names["en"] != "Rohu" || regular.Items[0].CutNames["en"] != "Whole" || regular.Items[0].QuantityGrams != 1000 {
		t.Fatalf("what it is of and where it goes: %+v", regular)
	}
	// It is ten on Tuesday and its time is eleven: today is its first day.
	if nextOn(regular) != "2026-12-15" || len(regular.Runs) != 0 {
		t.Fatalf("next on %s with %d days behind it", nextOn(regular), len(regular.Runs))
	}
	storeHad := len(a.notices(m.vendor, "").Items)

	t.Run("not before its time", func(t *testing.T) {
		a.now = onTuesdayAt(10, 59)
		a.placeDue()
		if got := a.ordersOf(m.customer); len(got) != 0 {
			t.Fatalf("%d orders at a minute to eleven", len(got))
		}
	})

	var first orders.Response
	t.Run("at its time the order is placed as the customer would have placed it", func(t *testing.T) {
		a.now = onTuesdayAt(11, 0)
		a.placeDue()
		got := a.ordersOf(m.customer)
		if len(got) != 1 {
			t.Fatalf("%d orders at eleven", len(got))
		}
		first = got[0]
		if first.Status != "placed" || first.PaymentMethod != "cod" || first.TotalPaise != 32000 || first.Store.ID != m.store.ID ||
			len(first.Items) != 1 || first.Items[0].QuantityGrams != 1000 || first.Items[0].CutCode != "whole" {
			t.Fatalf("the order: %+v", first)
		}
		// The shop hears of it as of any order, and has to accept it.
		store := a.notices(m.vendor, "")
		if len(store.Items) != storeHad+1 || store.Items[0].Kind != "order_placed" {
			t.Fatalf("the store's inbox: %v", titles(store))
		}
		// The customer pressed nothing today, so they are told.
		inbox := a.notices(m.customer, "")
		if len(inbox.Items) != 1 {
			t.Fatalf("the customer's inbox: %v", titles(inbox))
		}
		told := inbox.Items[0]
		if told.Kind != "regular_order_placed" || told.Title != "Your regular order is placed" ||
			told.Body != "Order "+first.Number+" from Gariahat Fish Centre: ₹320, to pay in cash when it arrives." {
			t.Fatalf("what the customer was told: %+v", told)
		}
		for _, want := range []string{first.ID.String(), regular.ID.String(), `"order_number":"` + first.Number + `"`} {
			if !strings.Contains(string(told.Data), want) {
				t.Errorf("the notice's data lacks %s: %s", want, told.Data)
			}
		}
	})

	t.Run("once a day, however often the worker looks", func(t *testing.T) {
		for _, at := range []time.Time{onTuesdayAt(11, 0), onTuesdayAt(11, 1), onTuesdayAt(11, 45), onTuesdayAt(19, 0)} {
			a.now = at
			a.placeDue()
		}
		if got := a.ordersOf(m.customer); len(got) != 1 {
			t.Fatalf("%d orders by the evening", len(got))
		}
		if inbox := a.notices(m.customer, ""); len(inbox.Items) != 1 {
			t.Fatalf("the customer was told %d times", len(inbox.Items))
		}
	})

	t.Run("the day is on its record, and the next is Thursday", func(t *testing.T) {
		got, res := a.getRegular(m.customer, regular.ID)
		if res.status != http.StatusOK || len(got.Runs) != 1 {
			t.Fatalf("get: %d %s", res.status, res.raw)
		}
		day := got.Runs[0]
		if day.On != "2026-12-15" || day.Outcome != "placed" || day.Reason != nil || day.OrderID == nil || *day.OrderID != first.ID || *day.OrderNumber != first.Number {
			t.Fatalf("Tuesday on record: %+v", day)
		}
		if nextOn(got) != "2026-12-17" {
			t.Fatalf("next on %s", nextOn(got))
		}
	})

	t.Run("not on a day it was not asked for", func(t *testing.T) {
		a.now = onTuesdayAt(11, 0).AddDate(0, 0, 1)
		a.placeDue()
		if got := a.ordersOf(m.customer); len(got) != 1 {
			t.Fatalf("%d orders on Wednesday", len(got))
		}
	})

	t.Run("and again on Thursday, at Thursday's price", func(t *testing.T) {
		if _, res := a.patchItem(m.vendor, m.rohu.ID, map[string]any{"price_per_kg_paise": 35000}); res.status != http.StatusOK {
			t.Fatalf("raise the price: %d %s", res.status, res.raw)
		}
		a.now = onTuesdayAt(11, 0).AddDate(0, 0, 2)
		a.placeDue()
		got := a.ordersOf(m.customer)
		if len(got) != 2 || got[0].TotalPaise != 35000 {
			t.Fatalf("Thursday: %d orders, the newest for %d paise", len(got), got[0].TotalPaise)
		}
		after, _ := a.getRegular(m.customer, regular.ID)
		if len(after.Runs) != 2 || after.Runs[0].On != "2026-12-17" || nextOn(after) != "2026-12-22" {
			t.Fatalf("after Thursday: %+v, next on %s", after.Runs, nextOn(after))
		}
	})
}

// skipped runs one scenario: a regular order at eleven on a Tuesday, with
// something in its way, and the worker looking at the given times. It returns
// the regular order as it stands afterwards and what the customer was told
// about days that were not placed.
func skipped(t *testing.T, limitPaise int, spoil func(m *market), looks ...time.Time) (*market, orders.RegularResponse, []string) {
	t.Helper()
	m := newMarket(t)
	a := m.a
	body := m.regularOf("11:00", tuesday)
	if limitPaise > 0 {
		body["max_total_paise"] = limitPaise
	}
	regular, res := a.setUpRegular(m.customer, body)
	if res.status != http.StatusCreated {
		t.Fatalf("set up: %d %s", res.status, res.raw)
	}
	spoil(m)
	for _, at := range looks {
		a.now = at
		a.placeDue()
	}
	after, res := a.getRegular(m.customer, regular.ID)
	if res.status != http.StatusOK {
		t.Fatalf("get: %d %s", res.status, res.raw)
	}
	var bodies []string
	for _, n := range a.notices(m.customer, "").Items {
		if n.Kind == "regular_order_placed" {
			continue
		}
		if n.Kind != "regular_order_skipped" || n.Title != "Today's regular order was not placed" || !strings.Contains(string(n.Data), `"reason":"`) {
			t.Errorf("a notice that is not of a skipped day: %+v %s", n, n.Data)
		}
		bodies = append(bodies, n.Body)
	}
	return m, after, bodies
}

// Each case sets up a market of its own, so they run side by side.
func TestWhyARegularOrderIsNotPlaced(t *testing.T) {
	atEleven := onTuesdayAt(11, 0)

	for name, c := range map[string]struct {
		limit  int
		spoil  func(m *market)
		reason string
		told   string
	}{
		"the shop is out of the fish": {
			spoil:  func(m *market) { m.a.patchItem(m.vendor, m.rohu.ID, map[string]any{"stock_grams": 500}) },
			reason: "unavailable", told: "Gariahat Fish Centre does not have everything in it today.",
		},
		"the price has gone above the customer's limit": {
			limit:  33000,
			spoil:  func(m *market) { m.a.patchItem(m.vendor, m.rohu.ID, map[string]any{"price_per_kg_paise": 40000}) },
			reason: "price_above_limit", told: "It would have cost ₹400, above your limit of ₹330.",
		},
		"the shop's minimum has gone above it": {
			spoil:  func(m *market) { m.a.patchProfile(m.vendor, map[string]any{"min_order_paise": 50000}) },
			reason: "below_minimum", told: "It is now below the minimum order at Gariahat Fish Centre.",
		},
		"the shop has stopped taking cash": {
			spoil:  func(m *market) { m.a.patchProfile(m.vendor, map[string]any{"cod_enabled": false}) },
			reason: "payment_unavailable", told: "Gariahat Fish Centre is not taking cash on delivery.",
		},
		"the customer has three orders on the way already": {
			spoil: func(m *market) {
				for range orders.MaxOpenOrders {
					m.placed()
				}
			},
			reason: "too_many_open_orders", told: "You already had 3 orders on the way.",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			m, after, told := skipped(t, c.limit, c.spoil, atEleven, atEleven.Add(time.Minute))
			if len(after.Runs) != 1 || after.Runs[0].Outcome != "skipped" || after.Runs[0].Reason == nil || *after.Runs[0].Reason != c.reason || after.Runs[0].OrderID != nil {
				t.Fatalf("the day on record: %+v", after.Runs)
			}
			if len(told) != 1 || told[0] != c.told {
				t.Fatalf("told %q, want %q once", told, c.told)
			}
			if after.Status != "active" || nextOn(after) != "2026-12-22" {
				t.Fatalf("afterwards it is %s, next on %s", after.Status, nextOn(after))
			}
			// Nothing was ordered on its account.
			placedBefore := 0
			if c.reason == "too_many_open_orders" {
				placedBefore = orders.MaxOpenOrders
			}
			if got := m.a.ordersOf(m.customer); len(got) != placedBefore {
				t.Fatalf("%d orders", len(got))
			}
		})
	}

	t.Run("its address has been removed, and it is paused", func(t *testing.T) {
		t.Parallel()
		m, after, told := skipped(t, 0, func(m *market) {
			if res := m.a.call(http.MethodDelete, "/v1/me/addresses/"+m.home.ID.String(), m.customer, nil); res.status != http.StatusNoContent {
				t.Fatalf("remove the address: %d %s", res.status, res.raw)
			}
		}, atEleven, atEleven.AddDate(0, 0, 7))
		if len(after.Runs) != 1 || *after.Runs[0].Reason != "address_removed" || after.Status != "paused" || after.NextOn != nil || !after.Address.Removed {
			t.Fatalf("afterwards: %+v", after)
		}
		if len(told) != 1 || told[0] != "The address it goes to has been removed, so it has been paused." {
			t.Fatalf("told %q", told)
		}
		if got := m.a.ordersOf(m.customer); len(got) != 0 {
			t.Fatalf("%d orders", len(got))
		}
	})

	t.Run("a shop that opens a little late still gets the order", func(t *testing.T) {
		t.Parallel()
		m, after, told := skipped(t, 0, func(m *market) {
			m.a.patchProfile(m.vendor, map[string]any{"hours": allWeek("11:30", "21:00")})
		}, atEleven, onTuesdayAt(11, 15), onTuesdayAt(11, 30))
		if len(after.Runs) != 1 || after.Runs[0].Outcome != "placed" || len(told) != 0 {
			t.Fatalf("afterwards: %+v, told %q", after.Runs, told)
		}
		got := m.a.ordersOf(m.customer)
		if len(got) != 1 || !got[0].PlacedAt.Equal(onTuesdayAt(11, 30)) {
			t.Fatalf("the order: %+v", got)
		}
	})

	t.Run("a shop still closed an hour on does not", func(t *testing.T) {
		t.Parallel()
		m, after, told := skipped(t, 0, func(m *market) {
			m.a.patchProfile(m.vendor, map[string]any{"hours": allWeek("13:00", "20:00")})
		}, atEleven, onTuesdayAt(12, 0), onTuesdayAt(12, 1), onTuesdayAt(13, 0))
		if len(after.Runs) != 1 || *after.Runs[0].Reason != "store_closed" {
			t.Fatalf("the day on record: %+v", after.Runs)
		}
		if len(told) != 1 || told[0] != "Gariahat Fish Centre was closed at the time." {
			t.Fatalf("told %q", told)
		}
		// Fish asked for at eleven is not sent for when the shop opens at one.
		if got := m.a.ordersOf(m.customer); len(got) != 0 {
			t.Fatalf("%d orders", len(got))
		}
	})

	t.Run("a day the worker was not running is owned up to, not made up for", func(t *testing.T) {
		t.Parallel()
		m, after, told := skipped(t, 0, func(*market) {}, onTuesdayAt(12, 1), onTuesdayAt(12, 2))
		if len(after.Runs) != 1 || *after.Runs[0].Reason != "missed" {
			t.Fatalf("the day on record: %+v", after.Runs)
		}
		if len(told) != 1 || told[0] != "We could not place it at its time. We are sorry." {
			t.Fatalf("told %q", told)
		}
		if got := m.a.ordersOf(m.customer); len(got) != 0 {
			t.Fatalf("%d orders", len(got))
		}
	})

	t.Run("exactly an hour late is still in time", func(t *testing.T) {
		t.Parallel()
		m, after, _ := skipped(t, 0, func(*market) {}, onTuesdayAt(12, 0))
		if len(after.Runs) != 1 || after.Runs[0].Outcome != "placed" || len(m.a.ordersOf(m.customer)) != 1 {
			t.Fatalf("the day on record: %+v", after.Runs)
		}
	})

	t.Run("a price at the limit is not above it", func(t *testing.T) {
		t.Parallel()
		m, after, _ := skipped(t, 32000, func(*market) {}, atEleven)
		if len(after.Runs) != 1 || after.Runs[0].Outcome != "placed" || len(m.a.ordersOf(m.customer)) != 1 {
			t.Fatalf("the day on record: %+v", after.Runs)
		}
	})
}

func TestSettingUpARegularOrder(t *testing.T) {
	m := newMarket(t)
	a := m.a

	t.Run("on days and at a time it can be placed at", func(t *testing.T) {
		for name, change := range map[string]map[string]any{
			"no days":                {"weekdays": []int{}},
			"a day that is not one":  {"weekdays": []int{7}},
			"a day before Sunday":    {"weekdays": []int{-1}},
			"a day twice":            {"weekdays": []int{tuesday, tuesday}},
			"before six":             {"place_at": "05:30"},
			"after eight at night":   {"place_at": "20:30"},
			"not on the half hour":   {"place_at": "07:15"},
			"not a time":             {"place_at": "seven"},
			"a time that is not one": {"place_at": "25:00"},
			"no time":                {"place_at": ""},
			"a limit of nothing":     {"max_total_paise": 0},
		} {
			_, res := a.setUpRegular(m.customer, with(m.regularOf("07:00", tuesday), change))
			if res.status != http.StatusUnprocessableEntity {
				t.Errorf("%s: %d %s", name, res.status, res.raw)
			}
		}
		for _, edge := range []string{"06:00", "20:00", "13:30"} {
			got, res := a.setUpRegular(m.customer, m.regularOf(edge, sunday))
			if res.status != http.StatusCreated || got.PlaceAt != edge {
				t.Errorf("%s: %d %s", edge, res.status, res.raw)
			}
			if res := a.call(http.MethodDelete, "/v1/me/regular-orders/"+got.ID.String(), m.customer, nil); res.status != http.StatusNoContent {
				t.Errorf("end it: %d", res.status)
			}
		}
	})

	t.Run("its first day is today only if its time is still to come", func(t *testing.T) {
		// It is ten on Tuesday.
		for placeAt, want := range map[string]string{"10:30": "2026-12-15", "10:00": "2026-12-22", "09:30": "2026-12-22"} {
			got, res := a.setUpRegular(m.customer, m.regularOf(placeAt, tuesday))
			if res.status != http.StatusCreated || nextOn(got) != want {
				t.Errorf("set up at ten for %s: next on %s, want %s", placeAt, nextOn(got), want)
			}
			a.call(http.MethodDelete, "/v1/me/regular-orders/"+got.ID.String(), m.customer, nil)
		}
	})

	t.Run("of a cart that could be ordered", func(t *testing.T) {
		far := a.addAddress(m.customer, with(home(), map[string]any{"label": "Office", "lat": 22.60, "lng": 88.45}))
		_, res := a.setUpRegular(m.customer, with(m.regularOf("07:00", tuesday), map[string]any{"address_id": far.ID}))
		wantCode(t, res, http.StatusUnprocessableEntity, "outside_delivery_area")

		_, res = a.setUpRegular(m.customer, with(m.regularOf("07:00", tuesday), map[string]any{"items": []map[string]any{line(m.rohu, "fillet", 1000)}}))
		if res.status != http.StatusUnprocessableEntity {
			t.Errorf("a cut the shop does not offer: %d %s", res.status, res.raw)
		}
		_, res = a.setUpRegular(m.customer, with(m.regularOf("07:00", tuesday), map[string]any{"vendor_id": uuid.New()}))
		if res.status != http.StatusNotFound && res.status != http.StatusUnprocessableEntity {
			t.Errorf("a shop that does not exist: %d %s", res.status, res.raw)
		}
		_, res = a.setUpRegular(m.vendor, m.regularOf("07:00", tuesday))
		if res.status < 400 {
			t.Errorf("the shop's owner ordering from their own shop: %d %s", res.status, res.raw)
		}
		if res := a.call(http.MethodPost, "/v1/me/regular-orders", "", m.regularOf("07:00", tuesday)); res.status != http.StatusUnauthorized {
			t.Errorf("signed out: %d", res.status)
		}

		a.patchProfile(m.vendor, map[string]any{"min_order_paise": 50000})
		_, res = a.setUpRegular(m.customer, m.regularOf("07:00", tuesday))
		wantCode(t, res, http.StatusUnprocessableEntity, "below_minimum_order")
		a.patchProfile(m.vendor, map[string]any{"min_order_paise": 0, "cod_enabled": false})
		_, res = a.setUpRegular(m.customer, m.regularOf("07:00", tuesday))
		wantCode(t, res, http.StatusUnprocessableEntity, "payment_method_unavailable")
		a.patchProfile(m.vendor, map[string]any{"cod_enabled": true})

		// That the shop is shut at this moment is no obstacle.
		a.patchProfile(m.vendor, map[string]any{"accepting_orders": false})
		got, res := a.setUpRegular(m.customer, m.regularOf("07:00", tuesday))
		if res.status != http.StatusCreated {
			t.Fatalf("while the shop is shut: %d %s", res.status, res.raw)
		}
		a.patchProfile(m.vendor, map[string]any{"accepting_orders": true})
		a.call(http.MethodDelete, "/v1/me/regular-orders/"+got.ID.String(), m.customer, nil)
	})

	t.Run("five at most, and the ones that are ended do not count", func(t *testing.T) {
		var made []orders.RegularResponse
		for range orders.MaxRegularOrders {
			made = append(made, m.regular("07:00", tuesday))
		}
		_, res := a.setUpRegular(m.customer, m.regularOf("07:00", tuesday))
		wantCode(t, res, http.StatusConflict, "too_many_regular_orders")

		list := a.call(http.MethodGet, "/v1/me/regular-orders", m.customer, nil)
		var page struct {
			Items      []orders.RegularResponse `json:"items"`
			NextCursor *string                  `json:"next_cursor"`
		}
		list.into(t, &page)
		if list.status != http.StatusOK || len(page.Items) != orders.MaxRegularOrders || page.NextCursor != nil || page.Items[0].ID != made[len(made)-1].ID {
			t.Fatalf("the list: %d, %d of them", list.status, len(page.Items))
		}

		if res := a.call(http.MethodDelete, "/v1/me/regular-orders/"+made[0].ID.String(), m.customer, nil); res.status != http.StatusNoContent {
			t.Fatalf("end one: %d %s", res.status, res.raw)
		}
		if _, res := a.setUpRegular(m.customer, m.regularOf("07:00", tuesday)); res.status != http.StatusCreated {
			t.Fatalf("after ending one: %d %s", res.status, res.raw)
		}
	})

	t.Run("it is its owner's alone", func(t *testing.T) {
		mine := a.call(http.MethodGet, "/v1/me/regular-orders", m.customer, nil)
		var page struct {
			Items []orders.RegularResponse `json:"items"`
		}
		mine.into(t, &page)
		id := page.Items[0].ID
		stranger := a.customer()
		_, res := a.getRegular(stranger, id)
		wantCode(t, res, http.StatusNotFound, "not_found")
		_, res = a.changeRegular(stranger, id, map[string]any{"status": "paused"})
		wantCode(t, res, http.StatusNotFound, "not_found")
		wantCode(t, a.call(http.MethodDelete, "/v1/me/regular-orders/"+id.String(), stranger, nil), http.StatusNotFound, "not_found")
		wantCode(t, a.call(http.MethodGet, "/v1/me/regular-orders/not-an-id", m.customer, nil), http.StatusNotFound, "not_found")
		if got, _ := a.getRegular(m.customer, id); got.Status != "active" {
			t.Fatalf("after a stranger's attempts it is %s", got.Status)
		}
		if strangers := a.call(http.MethodGet, "/v1/me/regular-orders", stranger, nil); !strings.Contains(string(strangers.raw), `"items":[]`) {
			t.Errorf("the stranger's own list: %s", strangers.raw)
		}
	})
}

func TestChangingARegularOrder(t *testing.T) {
	m := newMarket(t)
	a := m.a
	regular := m.regular("11:00", tuesday)

	t.Run("paused, it is not placed", func(t *testing.T) {
		got, res := a.changeRegular(m.customer, regular.ID, map[string]any{"status": "paused"})
		if res.status != http.StatusOK || got.Status != "paused" || got.NextOn != nil {
			t.Fatalf("pause: %d %s", res.status, res.raw)
		}
		a.now = onTuesdayAt(11, 0)
		a.placeDue()
		if n := len(a.ordersOf(m.customer)); n != 0 {
			t.Fatalf("%d orders while paused", n)
		}
	})

	t.Run("started again after its time, it waits for its next day", func(t *testing.T) {
		a.now = onTuesdayAt(11, 20)
		got, res := a.changeRegular(m.customer, regular.ID, map[string]any{"status": "active"})
		if res.status != http.StatusOK || got.Status != "active" || nextOn(got) != "2026-12-22" {
			t.Fatalf("resume: %d %s", res.status, res.raw)
		}
		a.placeDue()
		after, _ := a.getRegular(m.customer, regular.ID)
		if n := len(a.ordersOf(m.customer)); n != 0 || len(after.Runs) != 0 {
			t.Fatalf("%d orders and %d days on record straight after starting it again", n, len(after.Runs))
		}
	})

	t.Run("moved to a time still to come today, it is placed today", func(t *testing.T) {
		got, res := a.changeRegular(m.customer, regular.ID, map[string]any{"place_at": "12:00", "weekdays": []int{wednesday, tuesday}})
		if res.status != http.StatusOK || got.PlaceAt != "12:00" || nextOn(got) != "2026-12-15" || len(got.Weekdays) != 2 || got.Weekdays[0] != tuesday {
			t.Fatalf("move: %d %s", res.status, res.raw)
		}
		a.now = onTuesdayAt(11, 59)
		a.placeDue()
		if n := len(a.ordersOf(m.customer)); n != 0 {
			t.Fatalf("%d orders a minute before the new time", n)
		}
		a.now = onTuesdayAt(12, 0)
		a.placeDue()
		if n := len(a.ordersOf(m.customer)); n != 1 {
			t.Fatalf("%d orders at the new time", n)
		}
	})

	t.Run("a limit can be set, changed and taken away", func(t *testing.T) {
		got, _ := a.changeRegular(m.customer, regular.ID, map[string]any{"max_total_paise": 40000})
		if got.MaxTotalPaise == nil || *got.MaxTotalPaise != 40000 {
			t.Fatalf("set: %+v", got.MaxTotalPaise)
		}
		// Changing something else leaves it.
		got, _ = a.changeRegular(m.customer, regular.ID, map[string]any{"weekdays": []int{tuesday}})
		if got.MaxTotalPaise == nil || *got.MaxTotalPaise != 40000 {
			t.Fatalf("after another change: %+v", got.MaxTotalPaise)
		}
		got, res := a.changeRegular(m.customer, regular.ID, map[string]any{"max_total_paise": nil})
		if res.status != http.StatusOK || got.MaxTotalPaise != nil {
			t.Fatalf("clear: %d %s", res.status, res.raw)
		}
		for name, body := range map[string]map[string]any{
			"a limit of fifty paise":   {"max_total_paise": 50},
			"a limit that is a word":   {"max_total_paise": "lots"},
			"a status of its own":      {"status": "ended"},
			"a time off the half hour": {"place_at": "12:10"},
			"no days left":             {"weekdays": []int{}},
		} {
			if _, res := a.changeRegular(m.customer, regular.ID, body); res.status != http.StatusUnprocessableEntity {
				t.Errorf("%s: %d %s", name, res.status, res.raw)
			}
		}
	})

	t.Run("ended, it is gone from the list, places nothing and cannot be changed", func(t *testing.T) {
		for range 2 {
			if res := a.call(http.MethodDelete, "/v1/me/regular-orders/"+regular.ID.String(), m.customer, nil); res.status != http.StatusNoContent {
				t.Fatalf("end: %d %s", res.status, res.raw)
			}
		}
		if list := a.call(http.MethodGet, "/v1/me/regular-orders", m.customer, nil); !strings.Contains(string(list.raw), `"items":[]`) {
			t.Fatalf("the list: %s", list.raw)
		}
		got, res := a.getRegular(m.customer, regular.ID)
		if res.status != http.StatusOK || got.Status != "ended" || got.NextOn != nil || len(got.Runs) != 1 {
			t.Fatalf("its record: %d %s", res.status, res.raw)
		}
		_, res = a.changeRegular(m.customer, regular.ID, map[string]any{"status": "active"})
		wantCode(t, res, http.StatusConflict, "regular_order_ended")
		a.now = onTuesdayAt(12, 0).AddDate(0, 0, 7)
		a.placeDue()
		if n := len(a.ordersOf(m.customer)); n != 1 {
			t.Fatalf("%d orders a week after it was ended", n)
		}
	})
}

// Several workers looking in the same minute place the day's order once and
// tell the customer once.
func TestWorkersPlaceARegularOrderOnce(t *testing.T) {
	m := newMarket(t)
	a := m.a
	regular := m.regular("11:00", tuesday)
	a.now = onTuesdayAt(11, 0)

	var wg sync.WaitGroup
	errs := make([]error, 6)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			errs[i] = a.orders.PlaceDueRegularOrders(ctx, 100)
		}()
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			t.Errorf("a worker: %v", err)
		}
	}
	if n := len(a.ordersOf(m.customer)); n != 1 {
		t.Fatalf("%d orders", n)
	}
	if n := a.count(`SELECT count(*) FROM regular_order_runs WHERE regular_order_id = $1`, regular.ID); n != 1 {
		t.Fatalf("%d days on record", n)
	}
	if inbox := a.notices(m.customer, ""); len(inbox.Items) != 1 {
		t.Fatalf("the customer was told %d times", len(inbox.Items))
	}
	if n := a.count(`SELECT count(*) FROM vendor_items WHERE id = $1 AND stock_grams = 11000`, m.rohu.ID); n != 1 {
		t.Fatal("the stock was not taken exactly once")
	}
}

// An order that was placed is never written up as a day that was skipped.
//
// The worker places the day's order and then writes the day up, and those are
// two steps. If it stops between them, or a second worker is a moment behind
// the first, the day is looked at again by somebody who finds the shop as the
// order left it. When the order took the last of the fish, that look says
// "sold out", of the order that sold it out.
func TestARegularOrdersDayIsNotSkippedOnceItsOrderExists(t *testing.T) {
	m := newMarket(t)
	a := m.a
	regular := m.regular("11:00", tuesday)
	// One kilogram of rohu in the shop: the day's order is all of it.
	if _, res := a.patchItem(m.vendor, m.rohu.ID, map[string]any{"stock_grams": 1000}); res.status != http.StatusOK {
		t.Fatalf("set stock: %d %s", res.status, res.raw)
	}
	a.now = onTuesdayAt(11, 0)

	// The worker's first step, without its second: the order is placed under
	// the day's key and nothing is on record for the day.
	dayKey := "regular-" + regular.ID.String() + "-20261215"
	order, res := a.order(m.customer, dayKey, m.cod(line(m.rohu, "whole", 1000)))
	if res.status != http.StatusCreated {
		t.Fatalf("the day's order: %d %s", res.status, res.raw)
	}
	if grams, status := a.stock(m.rohu.ID); grams != 0 || status != "sold_out" {
		t.Fatalf("the shop after the order: %d g %s, want none left", grams, status)
	}

	a.placeDue()

	got, _ := a.getRegular(m.customer, regular.ID)
	if len(got.Runs) != 1 || got.Runs[0].Outcome != "placed" || got.Runs[0].OrderID == nil || *got.Runs[0].OrderID != order.ID {
		t.Fatalf("the day on record: %+v, want placed with order %s", got.Runs, order.ID)
	}
	if n := len(a.ordersOf(m.customer)); n != 1 {
		t.Fatalf("%d orders for the day, want the one", n)
	}
	var placed, skipped int
	for _, n := range a.notices(m.customer, "").Items {
		switch n.Kind {
		case "regular_order_placed":
			placed++
		case "regular_order_skipped":
			skipped++
		}
	}
	if placed != 1 || skipped != 0 {
		t.Fatalf("the customer was told placed %d times and skipped %d times, want once and never", placed, skipped)
	}

	t.Run("and the next minute finds nothing left to do", func(t *testing.T) {
		a.now = onTuesdayAt(11, 1)
		a.placeDue()
		if got, _ := a.getRegular(m.customer, regular.ID); len(got.Runs) != 1 || len(a.ordersOf(m.customer)) != 1 {
			t.Fatalf("after another minute: %d days on record, %d orders", len(got.Runs), len(a.ordersOf(m.customer)))
		}
	})
}

// What is on record for a day can be corrected in one direction only: a day
// written up as skipped becomes placed when its order turns out to exist. A
// placed day stays placed whatever anyone writes afterwards.
func TestARecordedDayIsOnlyEverCorrectedToPlaced(t *testing.T) {
	m := newMarket(t)
	a := m.a
	regular := m.regular("11:00", tuesday)
	order := m.placed()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	q := dbgen.New(a.pool)
	day := time.Date(2026, time.December, 15, 0, 0, 0, 0, time.UTC)
	record := func(outcome string, reason *string, order uuid.NullUUID) error {
		_, err := q.RecordRegularOrderRun(ctx, dbgen.RecordRegularOrderRunParams{
			RegularOrderID: regular.ID, RunOn: day, Outcome: outcome, Reason: reason, OrderID: order,
		})
		return err
	}
	onRecord := func() string {
		t.Helper()
		var outcome string
		var reason *string
		var orderID uuid.NullUUID
		if err := a.pool.QueryRow(ctx, `SELECT outcome, reason, order_id FROM regular_order_runs WHERE regular_order_id = $1`, regular.ID).
			Scan(&outcome, &reason, &orderID); err != nil {
			t.Fatal(err)
		}
		if reason != nil {
			return outcome + " (" + *reason + ")"
		}
		return outcome + " " + orderID.UUID.String()
	}
	unavailable, closed := "unavailable", "store_closed"
	theOrder := uuid.NullUUID{UUID: order.ID, Valid: true}

	if err := record("skipped", &unavailable, uuid.NullUUID{}); err != nil {
		t.Fatalf("the first note: %v", err)
	}
	// A second skip is the other worker's and says nothing new.
	if err := record("skipped", &closed, uuid.NullUUID{}); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("a second skip: %v, want it to change nothing", err)
	}
	if got := onRecord(); got != "skipped (unavailable)" {
		t.Fatalf("on record: %s", got)
	}

	// The order exists after all: the day is corrected, and the caller is
	// told it wrote something, which is its cue to tell the customer.
	if err := record("placed", nil, theOrder); err != nil {
		t.Fatalf("the correction: %v", err)
	}
	if got := onRecord(); got != "placed "+order.ID.String() {
		t.Fatalf("on record after the correction: %s", got)
	}

	// Nothing takes a placed day back.
	if err := record("skipped", &unavailable, uuid.NullUUID{}); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("a skip after placed: %v, want it to change nothing", err)
	}
	if err := record("placed", nil, theOrder); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("placed twice: %v, want it to change nothing", err)
	}
	if got := onRecord(); got != "placed "+order.ID.String() {
		t.Fatalf("on record at the end: %s", got)
	}
}

// Suspending an account stops the platform ordering in its name. Nothing is
// placed and nothing is written up: the regular order waits as it stands, and
// goes on from where it was if the account is restored.
func TestASuspendedCustomersRegularOrderIsNotPlaced(t *testing.T) {
	m := newMarket(t)
	a := m.a
	regular := m.regular("11:00", tuesday)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	setStatus := func(status string) {
		t.Helper()
		tag, err := a.pool.Exec(ctx, `UPDATE users SET status = $1 WHERE id = (SELECT customer_id FROM regular_orders WHERE id = $2)`, status, regular.ID)
		if err != nil || tag.RowsAffected() != 1 {
			t.Fatalf("set the account %s: %v", status, err)
		}
	}

	setStatus("suspended")
	a.now = onTuesdayAt(11, 0)
	a.placeDue()
	if orders, days := a.count(`SELECT count(*) FROM orders`), a.count(`SELECT count(*) FROM regular_order_runs`); orders != 0 || days != 0 {
		t.Fatalf("for a suspended account: %d orders placed, %d days written up; want neither", orders, days)
	}
	if grams, _ := a.stock(m.rohu.ID); grams != 12000 {
		t.Fatalf("the shop's rohu = %d g, want all 12 kg still there", grams)
	}

	// Restored within the hour the worker allows itself, the day's order is placed.
	setStatus("active")
	a.now = onTuesdayAt(11, 20)
	a.placeDue()
	if orders := a.count(`SELECT count(*) FROM orders`); orders != 1 {
		t.Fatalf("after the account was restored: %d orders, want the day's", orders)
	}
}
