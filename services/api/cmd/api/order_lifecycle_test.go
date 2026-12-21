package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"maach/services/api/internal/orders"
	"maach/services/api/internal/platform/httpx"
)

// act sends one of the buttons a person can press on an order.
func (m *market) act(o orders.Response, who, action string) (orders.Response, result) {
	m.a.t.Helper()
	var body any
	path, token := "", ""
	switch who {
	case "vendor":
		path, token = fmt.Sprintf("/v1/vendor/orders/%s/%s", o.ID, action), m.vendor
		if action == "decline" {
			body = map[string]any{"reason": "The catch did not come in"}
		}
	case "customer":
		path, token = fmt.Sprintf("/v1/orders/%s/%s", o.ID, action), m.customer
	case "admin":
		path, token = fmt.Sprintf("/v1/admin/orders/%s/%s", o.ID, action), m.a.adminToken()
		body = map[string]any{"reason": "Reported by the customer"}
	}
	return m.a.postForOrder(path, token, body)
}

// The store's buttons in the order they are pressed, and the status each
// leads to.
var vendorSteps = []struct{ action, status string }{
	{"accept", "accepted"},
	{"preparing", "preparing"},
	{"ready", "ready_for_pickup"},
	{"out-for-delivery", "out_for_delivery"},
	{"delivered", "delivered"},
}

// walk has the store press its buttons on a placed order until it reaches
// the given status.
func (m *market) walk(o orders.Response, status string) orders.Response {
	m.a.t.Helper()
	for _, step := range vendorSteps {
		var res result
		if o, res = m.act(o, "vendor", step.action); res.status != http.StatusOK {
			m.a.t.Fatalf("%s: %d %s", step.action, res.status, res.raw)
		}
		if step.status == status {
			return o
		}
	}
	m.a.t.Fatalf("walk: the store has no button that leads to %q", status)
	return o
}

// orderIn places an order and walks it forward to the given status.
func (m *market) orderIn(status string) orders.Response {
	m.a.t.Helper()
	o := m.placed()
	if status == "placed" {
		return o
	}
	for _, step := range vendorSteps {
		if step.status == status {
			return m.walk(o, status)
		}
	}
	// The three ways out of the main line.
	var res result
	switch status {
	case "declined":
		o, res = m.act(m.placed(), "vendor", "decline")
	case "cancelled":
		o, res = m.act(m.placed(), "customer", "cancel")
	default:
		m.a.t.Fatalf("orderIn: no way to reach %q", status)
	}
	if res.status != http.StatusOK {
		m.a.t.Fatalf("reach %s: %d %s", status, res.status, res.raw)
	}
	return o
}

func TestAnOrderFromPlacedToDelivered(t *testing.T) {
	m := newMarket(t)
	a := m.a
	o := m.placed()

	stamps := func(o orders.Response) string {
		var set []string
		for name, at := range map[string]*time.Time{
			"accepted": o.AcceptedAt, "ready": o.ReadyAt, "picked_up": o.PickedUpAt,
			"delivered": o.DeliveredAt, "cancelled": o.CancelledAt,
		} {
			if at != nil {
				set = append(set, name)
			}
		}
		return fmt.Sprint(len(set))
	}

	wantStamps := map[string]string{"accepted": "1", "preparing": "1", "ready_for_pickup": "2", "out_for_delivery": "3", "delivered": "4"}
	for _, step := range vendorSteps {
		next, res := m.act(o, "vendor", step.action)
		if res.status != http.StatusOK || next.Status != step.status {
			t.Fatalf("%s: %d, status %q, want %q: %s", step.action, res.status, next.Status, step.status, res.raw)
		}
		if got := stamps(next); got != wantStamps[step.status] {
			t.Errorf("%s: %s timestamps set, want %s", step.status, got, wantStamps[step.status])
		}
		wantPayment := "cod_due"
		if step.status == "delivered" {
			wantPayment = "paid" // the cash changed hands at the door
		}
		if next.PaymentStatus != wantPayment {
			t.Errorf("%s: payment %q, want %q", step.status, next.PaymentStatus, wantPayment)
		}
		o = next
	}

	// The audit trail: one row per step, in order, each by the right actor.
	want := []string{"<nil>→placed by customer", "placed→accepted by vendor", "accepted→preparing by vendor",
		"preparing→ready_for_pickup by vendor", "ready_for_pickup→out_for_delivery by vendor", "out_for_delivery→delivered by vendor"}
	if len(o.Events) != len(want) {
		t.Fatalf("%d events, want %d: %+v", len(o.Events), len(want), o.Events)
	}
	for i, e := range o.Events {
		from := "<nil>"
		if e.FromStatus != nil {
			from = *e.FromStatus
		}
		if got := fmt.Sprintf("%s→%s by %s", from, e.ToStatus, e.ActorRole); got != want[i] {
			t.Errorf("event %d = %q, want %q", i, got, want[i])
		}
		if i > 0 && e.ID <= o.Events[i-1].ID {
			t.Errorf("event ids must rise: %d then %d", o.Events[i-1].ID, e.ID)
		}
	}
	// A delivered order keeps the fish.
	if grams, _ := a.stock(m.rohu.ID); grams != 11000 {
		t.Errorf("stock = %d g after delivery, want 11000", grams)
	}
	// Who acted is in the table, though not in the API.
	if n := a.count(`SELECT count(*) FROM order_events e JOIN vendors v ON v.owner_user_id = e.actor_user_id
	                  WHERE e.order_id = $1 AND e.actor_role = 'vendor' AND v.id = $2`, o.ID, m.store.ID); n != 5 {
		t.Errorf("%d vendor events carry the store owner's user id, want 5", n)
	}
}

// Every button, pressed on an order in every status. The grid is the handoff's
// state machine as seen from the API: what is not listed here answers 409 and
// changes nothing.
func TestEveryTransitionIsAllowedOrRefused(t *testing.T) {
	m := newMarket(t)
	a := m.a
	// Plenty of rohu: the grid places about ninety orders.
	if _, res := a.patchItem(m.vendor, m.rohu.ID, map[string]any{"stock_grams": 500000}); res.status != http.StatusOK {
		t.Fatalf("restock: %d %s", res.status, res.raw)
	}

	type button struct{ who, action, leadsTo string }
	buttons := []button{
		{"vendor", "accept", "accepted"}, {"vendor", "decline", "declined"}, {"vendor", "preparing", "preparing"},
		{"vendor", "ready", "ready_for_pickup"}, {"vendor", "out-for-delivery", "out_for_delivery"},
		{"vendor", "delivered", "delivered"}, {"customer", "cancel", "cancelled"}, {"admin", "cancel", "cancelled"},
	}
	allowed := map[string][]string{
		"placed":           {"vendor accept", "vendor decline", "customer cancel", "admin cancel"},
		"accepted":         {"vendor preparing", "customer cancel", "admin cancel"},
		"preparing":        {"vendor ready", "admin cancel"},
		"ready_for_pickup": {"vendor out-for-delivery", "admin cancel"},
		"out_for_delivery": {"vendor delivered", "admin cancel"},
		"delivered":        {},
		"declined":         {},
		"cancelled":        {},
	}

	for from, may := range allowed {
		for _, b := range buttons {
			name := b.who + " " + b.action
			expected := false
			for _, ok := range may {
				expected = expected || ok == name
			}
			t.Run(from+"/"+name, func(t *testing.T) {
				// Every case is its own customer's order: there are more of
				// them than one person may have under way.
				m.newcomer()
				o := m.orderIn(from)
				after, res := m.act(o, b.who, b.action)
				if expected {
					if res.status != http.StatusOK || after.Status != b.leadsTo {
						t.Fatalf("got %d and status %q, want 200 and %q: %s", res.status, after.Status, b.leadsTo, res.raw)
					}
					return
				}
				wantCode(t, res, http.StatusConflict, "invalid_transition")
				if now, _ := a.getOrder("/v1/orders/"+o.ID.String(), m.customer); now.Status != from || len(now.Events) != len(o.Events) {
					t.Errorf("a refused move changed the order: status %q, %d events", now.Status, len(now.Events))
				}
			})
		}
	}
}

func TestDecliningAndCancelling(t *testing.T) {
	m := newMarket(t)
	a := m.a

	t.Run("a store must say why it declines", func(t *testing.T) {
		o := m.placed()
		path := fmt.Sprintf("/v1/vendor/orders/%s/decline", o.ID)
		if res := a.call(http.MethodPost, path, m.vendor, nil); res.status != http.StatusUnsupportedMediaType {
			t.Errorf("decline with no body at all: %d %s", res.status, res.raw)
		}
		for _, body := range []any{map[string]any{}, map[string]any{"reason": "   "}} {
			if res := a.call(http.MethodPost, path, m.vendor, body); res.status != http.StatusUnprocessableEntity {
				t.Errorf("decline with %v: %d %s", body, res.status, res.raw)
			}
		}
		declined, res := a.postForOrder(path, m.vendor, map[string]any{"reason": "The catch did not come in"})
		if res.status != http.StatusOK || declined.Status != "declined" || declined.PaymentStatus != "void" {
			t.Fatalf("decline: %d %+v", res.status, declined)
		}
		// The customer is told why.
		seen, _ := a.getOrder("/v1/orders/"+o.ID.String(), m.customer)
		last := seen.Events[len(seen.Events)-1]
		if seen.DeclineReason == nil || *seen.DeclineReason != "The catch did not come in" || last.Note == nil || *last.Note != "The catch did not come in" {
			t.Errorf("reason not shown to the customer: %+v", seen)
		}
		if grams, _ := a.stock(m.rohu.ID); grams != 12000 {
			t.Errorf("stock = %d g after a decline, want the full 12000", grams)
		}
	})

	t.Run("an admin's cancellation is recorded with its reason", func(t *testing.T) {
		o := m.orderIn("out_for_delivery")
		cancelled, res := m.act(o, "admin", "cancel")
		last := cancelled.Events[len(cancelled.Events)-1]
		if res.status != http.StatusOK || last.ActorRole != "admin" || last.Note == nil || *last.Note != "Reported by the customer" {
			t.Fatalf("admin cancel: %d %+v", res.status, last)
		}
		if cancelled.DeclineReason != nil {
			t.Errorf("a cancellation is not a decline: decline_reason = %q", *cancelled.DeclineReason)
		}
		if grams, _ := a.stock(m.rohu.ID); grams != 12000 {
			t.Errorf("stock = %d g after an admin cancel, want 12000", grams)
		}
	})

	t.Run("the same fish in two cuts comes back as one amount", func(t *testing.T) {
		o, res := a.order(m.customer, uuid.NewString(), m.cod(line(m.rohu, "whole", 1000), line(m.rohu, "bengali_cut", 750)))
		if res.status != http.StatusCreated {
			t.Fatalf("place: %d %s", res.status, res.raw)
		}
		if _, res := m.act(o, "customer", "cancel"); res.status != http.StatusOK {
			t.Fatalf("cancel: %d %s", res.status, res.raw)
		}
		if grams, _ := a.stock(m.rohu.ID); grams != 12000 {
			t.Errorf("stock = %d g, want 12000", grams)
		}
	})

	t.Run("accepting and cancelling at the same moment: one of them wins", func(t *testing.T) {
		for round := range 10 {
			m.newcomer()
			o := m.placed()
			var accepted, cancelled result
			var wg sync.WaitGroup
			wg.Add(2)
			go func() { defer wg.Done(); _, accepted = m.act(o, "vendor", "accept") }()
			go func() { defer wg.Done(); _, cancelled = m.act(o, "customer", "cancel") }()
			wg.Wait()

			final, _ := a.getOrder("/v1/orders/"+o.ID.String(), m.customer)
			switch {
			// Accept went first; cancelling an accepted order is still allowed.
			case accepted.status == http.StatusOK && cancelled.status == http.StatusOK && final.Status == "cancelled" && len(final.Events) == 3:
			// Cancel went first; a cancelled order cannot be accepted.
			case accepted.status == http.StatusConflict && cancelled.status == http.StatusOK && final.Status == "cancelled" && len(final.Events) == 2:
			default:
				t.Fatalf("round %d: accept %d, cancel %d, final %q with %d events", round, accepted.status, cancelled.status, final.Status, len(final.Events))
			}
		}
		if grams, _ := a.stock(m.rohu.ID); grams != 12000 {
			t.Errorf("stock = %d g after ten cancelled orders, want 12000 (each returned exactly once)", grams)
		}
	})
}

func TestOrdersArePrivateToTheirParties(t *testing.T) {
	m := newMarket(t)
	a := m.a
	o := m.placed()
	stranger := a.customer()
	otherVendor, _ := a.openShop("Lake Market", north(800), 5000)

	notFound := func(name string, res result) {
		t.Helper()
		if res.status != http.StatusNotFound {
			t.Errorf("%s: %d %s, want 404", name, res.status, res.raw)
		}
	}
	notFound("another customer reading", a.call(http.MethodGet, "/v1/orders/"+o.ID.String(), stranger, nil))
	notFound("another customer cancelling", a.call(http.MethodPost, "/v1/orders/"+o.ID.String()+"/cancel", stranger, nil))
	notFound("another customer following", a.call(http.MethodGet, "/v1/orders/"+o.ID.String()+"/events", stranger, nil))
	notFound("another store reading", a.call(http.MethodGet, "/v1/vendor/orders/"+o.ID.String(), otherVendor, nil))
	notFound("another store accepting", a.call(http.MethodPost, "/v1/vendor/orders/"+o.ID.String()+"/accept", otherVendor, nil))
	// The store's owner is not this order's customer, so the customer's
	// endpoints do not show it to them either.
	notFound("the store through the customer's door", a.call(http.MethodGet, "/v1/orders/"+o.ID.String(), m.vendor, nil))
	notFound("the store cancelling as a customer", a.call(http.MethodPost, "/v1/orders/"+o.ID.String()+"/cancel", m.vendor, nil))
	notFound("not an id", a.call(http.MethodGet, "/v1/orders/not-an-id", m.customer, nil))

	if still, _ := a.getOrder("/v1/orders/"+o.ID.String(), m.customer); still.Status != "placed" {
		t.Fatalf("someone else moved the order to %q", still.Status)
	}
	for name, res := range map[string]result{
		"a customer at the store's door": a.call(http.MethodGet, "/v1/vendor/orders", m.customer, nil),
		"a customer at the admin's door": a.call(http.MethodGet, "/v1/admin/orders", m.customer, nil),
		"a store at the admin's door":    a.call(http.MethodPost, "/v1/admin/orders/"+o.ID.String()+"/cancel", m.vendor, map[string]any{"reason": "x"}),
	} {
		if res.status != http.StatusForbidden {
			t.Errorf("%s: %d, want 403", name, res.status)
		}
	}
	if res := a.call(http.MethodGet, "/v1/orders", "", nil); res.status != http.StatusUnauthorized {
		t.Errorf("signed out: %d, want 401", res.status)
	}

	// The three who are party to it can all read it.
	for name, res := range map[string]result{
		"customer": a.call(http.MethodGet, "/v1/orders/"+o.ID.String(), m.customer, nil),
		"store":    a.call(http.MethodGet, "/v1/vendor/orders/"+o.ID.String(), m.vendor, nil),
		"admin":    a.call(http.MethodGet, "/v1/admin/orders/"+o.ID.String(), a.adminToken(), nil),
	} {
		if res.status != http.StatusOK {
			t.Errorf("%s reading the order: %d %s", name, res.status, res.raw)
		}
	}
}

func TestOrderLists(t *testing.T) {
	m := newMarket(t)
	a := m.a
	list := func(path, token string) httpx.Page[orders.Response] {
		t.Helper()
		res := a.call(http.MethodGet, path, token, nil)
		if res.status != http.StatusOK {
			t.Fatalf("GET %s: %d %s", path, res.status, res.raw)
		}
		var page httpx.Page[orders.Response]
		res.into(t, &page)
		return page
	}
	numbers := func(page httpx.Page[orders.Response]) string {
		var out []string
		for _, o := range page.Items {
			out = append(out, o.Number)
		}
		return strings.Join(out, " ")
	}

	// Five orders, a moment apart. One person may have three under way, so
	// the first two are delivered before the others are placed. Of those, the
	// first is accepted.
	var placed []orders.Response
	for i := range 5 {
		a.now = tuesdayMorning.Add(time.Duration(i) * time.Minute)
		o := m.placed()
		if i < 2 {
			m.walk(o, "delivered")
		}
		placed = append(placed, o)
	}
	if _, res := m.act(placed[2], "vendor", "accept"); res.status != http.StatusOK {
		t.Fatalf("accept: %d", res.status)
	}
	// Someone else's order at another store, which must appear in neither list.
	otherVendor, otherStore := a.openShop("Lake Market", north(800), 5000)
	katla := a.addItem(otherVendor, a.listing("katla"))
	neighbour := a.customer()
	theirHome := a.addAddress(neighbour, home())
	theirs, res := a.order(neighbour, uuid.NewString(), map[string]any{
		"vendor_id": otherStore.ID, "address_id": theirHome.ID, "payment_method": "cod", "items": []map[string]any{line(katla, "whole", 500)},
	})
	if res.status != http.StatusCreated {
		t.Fatalf("neighbour's order: %d %s", res.status, res.raw)
	}

	newestFirst := fmt.Sprintf("%s %s %s %s %s", placed[4].Number, placed[3].Number, placed[2].Number, placed[1].Number, placed[0].Number)
	mine := list("/v1/orders", m.customer)
	if numbers(mine) != newestFirst || mine.NextCursor != nil {
		t.Errorf("my orders = %q, want %q", numbers(mine), newestFirst)
	}
	if len(mine.Items[0].Items) != 1 || mine.Items[0].Events != nil || mine.Items[0].Store.Name != "Gariahat Fish Centre" {
		t.Errorf("a listed order carries its lines and store but not its history: %+v", mine.Items[0])
	}

	t.Run("paged", func(t *testing.T) {
		first := list("/v1/orders?limit=2", m.customer)
		if len(first.Items) != 2 || first.NextCursor == nil {
			t.Fatalf("first page: %d items", len(first.Items))
		}
		second := list("/v1/orders?limit=2&cursor="+*first.NextCursor, m.customer)
		third := list("/v1/orders?limit=2&cursor="+*second.NextCursor, m.customer)
		if got := numbers(first) + " " + numbers(second) + " " + numbers(third); got != newestFirst || third.NextCursor != nil {
			t.Errorf("pages = %q, want %q", got, newestFirst)
		}
	})

	t.Run("the store's list, by status", func(t *testing.T) {
		if all := list("/v1/vendor/orders", m.vendor); numbers(all) != newestFirst {
			t.Errorf("store's orders = %q", numbers(all))
		}
		if accepted := list("/v1/vendor/orders?status=accepted", m.vendor); numbers(accepted) != placed[2].Number {
			t.Errorf("accepted = %q, want %q", numbers(accepted), placed[2].Number)
		}
		if waiting := list("/v1/vendor/orders?status=placed", m.vendor); len(waiting.Items) != 2 {
			t.Errorf("%d orders waiting, want 2", len(waiting.Items))
		}
		if done := list("/v1/vendor/orders?status=delivered", m.vendor); len(done.Items) != 2 {
			t.Errorf("%d orders delivered, want 2", len(done.Items))
		}
		wantCode(t, a.call(http.MethodGet, "/v1/vendor/orders?status=lost", m.vendor, nil), http.StatusBadRequest, "invalid_status")
	})

	t.Run("the admin's list, by store and status", func(t *testing.T) {
		admin := a.adminToken()
		if all := list("/v1/admin/orders", admin); len(all.Items) != 6 || all.Items[0].ID != theirs.ID {
			t.Errorf("all orders: %d, first %s", len(all.Items), all.Items[0].Number)
		}
		if one := list("/v1/admin/orders?vendor_id="+otherStore.ID.String(), admin); numbers(one) != theirs.Number {
			t.Errorf("other store's orders = %q", numbers(one))
		}
		if both := list("/v1/admin/orders?status=accepted&vendor_id="+m.store.ID.String(), admin); numbers(both) != placed[2].Number {
			t.Errorf("accepted at this store = %q", numbers(both))
		}
		wantCode(t, a.call(http.MethodGet, "/v1/admin/orders?vendor_id=nope", admin, nil), http.StatusBadRequest, "invalid_vendor_id")
	})
}

func TestUnansweredOrdersAreDeclinedAfterTenMinutes(t *testing.T) {
	m := newMarket(t)
	a := m.a
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	old := m.placed()      // 10:00, never answered
	answered := m.placed() // 10:00, accepted at once
	if _, res := m.act(answered, "vendor", "accept"); res.status != http.StatusOK {
		t.Fatalf("accept: %d", res.status)
	}
	a.now = tuesdayMorning.Add(2 * time.Minute)
	recent := m.placed() // 10:02

	// At 10:10 exactly nothing is overdue: the store has ten full minutes.
	a.now = tuesdayMorning.Add(orders.VendorTimeout)
	if n, err := a.orders.DeclineUnanswered(ctx, 100); err != nil || n != 0 {
		t.Fatalf("at ten minutes sharp: declined %d (%v), want 0", n, err)
	}
	a.now = tuesdayMorning.Add(orders.VendorTimeout + time.Second)
	if n, err := a.orders.DeclineUnanswered(ctx, 100); err != nil || n != 1 {
		t.Fatalf("a second later: declined %d (%v), want 1", n, err)
	}

	got, _ := a.getOrder("/v1/orders/"+old.ID.String(), m.customer)
	last := got.Events[len(got.Events)-1]
	if got.Status != "declined" || got.PaymentStatus != "void" || got.DeclineReason == nil || *got.DeclineReason != "vendor_timeout" ||
		last.ActorRole != "system" || last.Note == nil || *last.Note != "vendor_timeout" {
		t.Fatalf("the unanswered order: %+v", got)
	}
	if n := a.count(`SELECT count(*) FROM order_events WHERE order_id = $1 AND actor_role = 'system' AND actor_user_id IS NULL`, old.ID); n != 1 {
		t.Errorf("%d system events without a user, want 1", n)
	}
	for name, o := range map[string]orders.Response{"accepted": answered, "placed": recent} {
		if now, _ := a.getOrder("/v1/orders/"+o.ID.String(), m.customer); now.Status != name {
			t.Errorf("the %s order became %q", name, now.Status)
		}
	}
	// Three kilograms went out, one came back.
	if grams, _ := a.stock(m.rohu.ID); grams != 10000 {
		t.Errorf("stock = %d g, want 10000", grams)
	}
	// Running it again finds nothing new to do.
	if n, err := a.orders.DeclineUnanswered(ctx, 100); err != nil || n != 0 {
		t.Errorf("second sweep: declined %d (%v), want 0", n, err)
	}

	t.Run("a batch smaller than the backlog is finished by the next sweeps", func(t *testing.T) {
		a.now = tuesdayMorning.Add(time.Hour)
		for range 5 {
			m.newcomer()
			m.placed()
		}
		a.now = a.now.Add(orders.VendorTimeout + time.Minute)
		total := 0
		for range 4 {
			n, err := a.orders.DeclineUnanswered(ctx, 2)
			if err != nil || n > 2 {
				t.Fatalf("sweep: declined %d (%v)", n, err)
			}
			total += n
		}
		// The five, and the 10:02 order from above that is long overdue by now.
		if total != 6 {
			t.Errorf("declined %d across sweeps of two, want 6", total)
		}
	})

	t.Run("the worker's sweep clears a backlog larger than its batch", func(t *testing.T) {
		a.now = tuesdayMorning.Add(2 * time.Hour)
		for range 5 {
			m.newcomer()
			m.placed()
		}
		a.now = a.now.Add(orders.VendorTimeout + time.Minute)
		sweep(ctx, a.orders, 2, zap.NewNop())
		if n := a.count(`SELECT count(*) FROM orders WHERE status = 'placed'`); n != 0 {
			t.Errorf("%d orders still waiting after one sweep in batches of two, want 0", n)
		}
		if n := a.count(`SELECT count(*) FROM orders WHERE status = 'declined' AND decline_reason = 'vendor_timeout'`); n != 12 {
			t.Errorf("%d orders timed out in all, want 12", n)
		}
	})
}

// sseEvent is one event as it arrives on the stream.
type sseEvent struct {
	id   string
	data orders.EventResponse
}

// stream is one open connection to an order's live feed: how the server
// answered, and the events it sends. The channel closes when the server ends
// the stream.
type stream struct {
	status int
	header http.Header
	events <-chan sseEvent
}

// follow opens the live stream for an order over a real connection. The
// connection is closed when the test ends.
func follow(t *testing.T, server *httptest.Server, token string, orderID uuid.UUID, lastEventID string) stream {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/v1/orders/"+orderID.String()+"/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if lastEventID != "" {
		req.Header.Set("Last-Event-ID", lastEventID)
	}
	res, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = res.Body.Close() })

	events := make(chan sseEvent, 16)
	opened := stream{status: res.StatusCode, header: res.Header, events: events}
	if res.StatusCode != http.StatusOK {
		close(events)
		return opened
	}
	go func() {
		defer close(events)
		var current sseEvent
		scanner := bufio.NewScanner(res.Body)
		for scanner.Scan() {
			text := scanner.Text()
			switch {
			case strings.HasPrefix(text, "id: "):
				current.id = strings.TrimPrefix(text, "id: ")
			case strings.HasPrefix(text, "data: "):
				_ = json.Unmarshal([]byte(strings.TrimPrefix(text, "data: ")), &current.data)
			case text == "" && current.id != "":
				events <- current
				current = sseEvent{}
			}
		}
	}()
	return opened
}

func next(t *testing.T, events <-chan sseEvent, what string) sseEvent {
	t.Helper()
	select {
	case e, ok := <-events:
		if !ok {
			t.Fatalf("the stream ended while waiting for %s", what)
		}
		return e
	case <-time.After(5 * time.Second):
		t.Fatalf("no event within 5 s while waiting for %s", what)
		return sseEvent{}
	}
}

func TestFollowingAnOrderLive(t *testing.T) {
	m := newMarket(t)
	a := m.a
	server := httptest.NewServer(a.h)
	defer server.Close()
	o := m.placed()

	live := follow(t, server, m.customer, o.ID, "")
	if live.status != http.StatusOK || !strings.HasPrefix(live.header.Get("Content-Type"), "text/event-stream") || live.header.Get("Cache-Control") != "no-store" {
		t.Fatalf("stream: %d %v", live.status, live.header)
	}
	first := next(t, live.events, "the history so far")
	if first.data.ToStatus != "placed" || first.data.FromStatus != nil {
		t.Fatalf("first event = %+v, want the order being placed", first.data)
	}

	// Each step the store takes arrives without the customer asking.
	var accepted sseEvent
	for i, step := range vendorSteps[:3] {
		if _, res := m.act(o, "vendor", step.action); res.status != http.StatusOK {
			t.Fatalf("%s: %d", step.action, res.status)
		}
		e := next(t, live.events, step.status)
		if e.data.ToStatus != step.status || e.data.ActorRole != "vendor" {
			t.Fatalf("event = %+v, want %s by the vendor", e.data, step.status)
		}
		if i == 0 {
			accepted = e
		}
	}

	t.Run("a reconnecting client gets only what it missed", func(t *testing.T) {
		resumed := follow(t, server, m.customer, o.ID, accepted.id).events
		if e := next(t, resumed, "preparing"); e.data.ToStatus != "preparing" {
			t.Errorf("first event after resuming = %q, want preparing", e.data.ToStatus)
		}
		if e := next(t, resumed, "ready_for_pickup"); e.data.ToStatus != "ready_for_pickup" {
			t.Errorf("second event after resuming = %q, want ready_for_pickup", e.data.ToStatus)
		}
	})

	t.Run("the stream ends when the order does", func(t *testing.T) {
		for _, step := range vendorSteps[3:] {
			if _, res := m.act(o, "vendor", step.action); res.status != http.StatusOK {
				t.Fatalf("%s: %d", step.action, res.status)
			}
			if e := next(t, live.events, step.status); e.data.ToStatus != step.status {
				t.Fatalf("event = %q, want %q", e.data.ToStatus, step.status)
			}
		}
		select {
		case e, open := <-live.events:
			if open {
				t.Errorf("an event after delivery: %+v", e.data)
			}
		case <-time.After(5 * time.Second):
			t.Error("the stream stayed open after the order was delivered")
		}
		// Following a finished order replays its history and ends.
		replay := follow(t, server, m.customer, o.ID, "").events
		count := 0
		for range replay {
			count++
		}
		if count != 6 {
			t.Errorf("replay of a delivered order sent %d events, want 6", count)
		}
	})

	t.Run("a bad Last-Event-ID is refused", func(t *testing.T) {
		if got := follow(t, server, m.customer, o.ID, "yesterday").status; got != http.StatusBadRequest {
			t.Errorf("status %d, want 400", got)
		}
	})

	t.Run("one account can follow only so many orders at once", func(t *testing.T) {
		// The limit is on streams, whatever they follow: one order open in
		// six tabs counts as six.
		m.newcomer()
		watched := m.placed()
		for i := range orders.MaxStreamsPerUser {
			if got := follow(t, server, m.customer, watched.ID, "").status; got != http.StatusOK {
				t.Fatalf("stream %d: %d", i+1, got)
			}
		}
		if got := follow(t, server, m.customer, watched.ID, "").status; got != http.StatusTooManyRequests {
			t.Errorf("one more than the limit: %d, want 429", got)
		}
	})
}
