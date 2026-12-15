package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"maach/services/api/internal/notifications"
	"maach/services/api/internal/orders"
)

// notices reads a page of an account's notifications.
func (a *app) notices(token, query string) notifications.ListResponse {
	a.t.Helper()
	res := a.call(http.MethodGet, "/v1/me/notifications"+query, token, nil)
	if res.status != http.StatusOK {
		a.t.Fatalf("inbox: %d %s", res.status, res.raw)
	}
	var page notifications.ListResponse
	res.into(a.t, &page)
	return page
}

// markRead posts to /v1/me/notifications/read and returns the unread count.
func (a *app) markRead(token string, body map[string]any) (int32, result) {
	a.t.Helper()
	res := a.call(http.MethodPost, "/v1/me/notifications/read", token, body)
	var out notifications.ReadResponse
	if res.status == http.StatusOK {
		res.into(a.t, &out)
	}
	return out.UnreadCount, res
}

func titles(page notifications.ListResponse) []string {
	out := make([]string, len(page.Items))
	for i, n := range page.Items {
		out[i] = n.Title
	}
	return out
}

func TestOrderStepsFillTheInboxes(t *testing.T) {
	m := newMarket(t)
	a := m.a

	o := m.placed()
	if page := a.notices(m.customer, ""); len(page.Items) != 0 || page.UnreadCount != 0 {
		t.Fatalf("the customer is told about their own order: %v", titles(page))
	}
	store := a.notices(m.vendor, "")
	if len(store.Items) != 1 || store.UnreadCount != 1 {
		t.Fatalf("the store's inbox after an order: %v", titles(store))
	}
	first := store.Items[0]
	var data struct {
		Audience    string    `json:"audience"`
		OrderID     uuid.UUID `json:"order_id"`
		OrderNumber string    `json:"order_number"`
		Status      string    `json:"status"`
	}
	if err := json.Unmarshal(first.Data, &data); err != nil {
		t.Fatal(err)
	}
	if first.Kind != orders.NoticePlaced || first.Title != "New order "+o.Number || first.ReadAt != nil ||
		data.Audience != orders.AudienceStore || data.OrderID != o.ID || data.OrderNumber != o.Number || data.Status != "placed" {
		t.Fatalf("the new-order notice: %+v %+v", first, data)
	}

	for _, step := range vendorSteps {
		if _, res := m.act(o, "vendor", step.action); res.status != http.StatusOK {
			t.Fatalf("%s: %d %s", step.action, res.status, res.raw)
		}
	}
	mine := a.notices(m.customer, "")
	want := []string{"Delivered", "On its way", "Order packed", "Your fish is being prepared", "Order accepted"}
	if fmt.Sprint(titles(mine)) != fmt.Sprint(want) || mine.UnreadCount != 5 {
		t.Fatalf("the customer's inbox, newest first: %v (%d unread), want %v", titles(mine), mine.UnreadCount, want)
	}
	if page := a.notices(m.vendor, ""); len(page.Items) != 1 {
		t.Errorf("the store is told about its own steps: %v", titles(page))
	}

	t.Run("a step that is refused tells nobody", func(t *testing.T) {
		if _, res := m.act(o, "vendor", "accept"); res.status != http.StatusConflict {
			t.Fatalf("accepting a delivered order: %d", res.status)
		}
		if _, res := m.act(o, "customer", "cancel"); res.status != http.StatusConflict {
			t.Fatalf("cancelling a delivered order: %d", res.status)
		}
		if n := a.count(`SELECT count(*) FROM notifications`); n != 6 {
			t.Errorf("%d notifications in all, want 6", n)
		}
	})

	t.Run("pages follow one another without gaps or repeats", func(t *testing.T) {
		var seen []string
		query := "?limit=2"
		for pages := 0; pages < 5; pages++ {
			page := a.notices(m.customer, query)
			seen = append(seen, titles(page)...)
			if page.NextCursor == nil {
				break
			}
			if len(page.Items) != 2 {
				t.Fatalf("a page with a next page holds %d, want 2", len(page.Items))
			}
			query = "?limit=2&cursor=" + *page.NextCursor
		}
		if fmt.Sprint(seen) != fmt.Sprint(want) {
			t.Errorf("paged through %v, want %v", seen, want)
		}
		if res := a.call(http.MethodGet, "/v1/me/notifications?cursor=nonsense", m.customer, nil); res.status != http.StatusBadRequest {
			t.Errorf("a made-up cursor: %d, want 400", res.status)
		}
	})

	t.Run("reading some by id", func(t *testing.T) {
		a.now = a.now.Add(5 * time.Minute)
		unread, res := a.markRead(m.customer, map[string]any{"ids": []uuid.UUID{mine.Items[0].ID, mine.Items[2].ID}})
		if res.status != http.StatusOK || unread != 3 {
			t.Fatalf("mark two read: %d, %d unread: %s", res.status, unread, res.raw)
		}
		after := a.notices(m.customer, "")
		for i, n := range after.Items {
			read := i == 0 || i == 2
			if (n.ReadAt != nil) != read {
				t.Errorf("notification %d read = %v, want %v", i, n.ReadAt != nil, read)
			}
			if read && !n.ReadAt.Equal(a.now) {
				t.Errorf("read_at = %v, want %v", n.ReadAt, a.now)
			}
		}
		// Again, and with ids that are not theirs: nothing more changes.
		readAt := *after.Items[0].ReadAt
		a.now = a.now.Add(time.Minute)
		unread, _ = a.markRead(m.customer, map[string]any{"ids": []uuid.UUID{mine.Items[0].ID, first.ID, uuid.New()}})
		if unread != 3 {
			t.Errorf("%d unread after marking the same one again, want 3", unread)
		}
		if again := a.notices(m.customer, ""); !again.Items[0].ReadAt.Equal(readAt) {
			t.Errorf("read_at moved from %v to %v", readAt, again.Items[0].ReadAt)
		}
		if page := a.notices(m.vendor, ""); page.UnreadCount != 1 {
			t.Errorf("the customer marked the store's notification read")
		}
	})

	t.Run("reading everything up to a moment leaves what came after", func(t *testing.T) {
		upTo := mine.Items[1].CreatedAt // "On its way"; "Delivered" came after it
		unread, res := a.markRead(m.customer, map[string]any{"up_to": upTo})
		if res.status != http.StatusOK || unread != 0 {
			// "Delivered" was read by id above, so nothing is left.
			t.Fatalf("mark up to: %d, %d unread", res.status, unread)
		}
		// A new order's steps arrive unread, and an old moment does not touch them.
		second := m.orderIn("accepted")
		unread, _ = a.markRead(m.customer, map[string]any{"up_to": upTo})
		if unread != 1 {
			t.Errorf("%d unread after marking up to an earlier moment, want the 1 from order %s", unread, second.Number)
		}
	})

	t.Run("requests that are refused", func(t *testing.T) {
		tooMany := make([]uuid.UUID, 101)
		for i := range tooMany {
			tooMany[i] = uuid.New()
		}
		for name, body := range map[string]map[string]any{
			"neither ids nor a moment": {},
			"both":                     {"ids": []uuid.UUID{uuid.New()}, "up_to": time.Now()},
			"101 ids":                  {"ids": tooMany},
		} {
			if _, res := a.markRead(m.customer, body); res.status != http.StatusUnprocessableEntity {
				t.Errorf("%s: %d, want 422: %s", name, res.status, res.raw)
			}
		}
		if _, res := a.markRead(m.customer, map[string]any{"ids": []string{"not-an-id"}}); res.status != http.StatusBadRequest {
			t.Errorf("an id that is not one: %d, want 400", res.status)
		}
		if res := a.call(http.MethodGet, "/v1/me/notifications", "", nil); res.status != http.StatusUnauthorized {
			t.Errorf("inbox without a token: %d, want 401", res.status)
		}
		if _, res := a.markRead("", map[string]any{"up_to": time.Now()}); res.status != http.StatusUnauthorized {
			t.Errorf("marking read without a token: %d, want 401", res.status)
		}
	})
}

func TestBothSidesHearWhatNeitherDid(t *testing.T) {
	m := newMarket(t)
	a := m.a
	newest := func(token string) notifications.Response {
		t.Helper()
		page := a.notices(token, "?limit=1")
		if len(page.Items) != 1 {
			t.Fatalf("an empty inbox")
		}
		return page.Items[0]
	}

	t.Run("an order nobody answered", func(t *testing.T) {
		o := m.placed()
		a.now = a.now.Add(orders.VendorTimeout + time.Second)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if n, err := a.orders.DeclineUnanswered(ctx, 100); err != nil || n != 1 {
			t.Fatalf("sweep: %d %v", n, err)
		}
		if n := newest(m.customer); n.Kind != orders.NoticeDeclined || n.Title != "Order closed" {
			t.Errorf("the customer hears: %+v", n)
		}
		if n := newest(m.vendor); n.Kind != orders.NoticeDeclined || n.Title != "Order "+o.Number+" timed out" {
			t.Errorf("the store hears: %+v", n)
		}
	})

	t.Run("an order an admin cancelled", func(t *testing.T) {
		a.now = tuesdayMorning.Add(time.Hour)
		o := m.orderIn("preparing")
		if _, res := m.act(o, "admin", "cancel"); res.status != http.StatusOK {
			t.Fatalf("admin cancel: %d %s", res.status, res.raw)
		}
		if n := newest(m.customer); n.Kind != orders.NoticeCancelled || n.Body != "Order "+o.Number+" was cancelled by MAACH support: Reported by the customer" {
			t.Errorf("the customer hears: %+v", n)
		}
		if n := newest(m.vendor); n.Kind != orders.NoticeCancelled || n.Body != "MAACH support cancelled it: Reported by the customer" {
			t.Errorf("the store hears: %+v", n)
		}
	})

	t.Run("an order the customer cancelled reaches the store only", func(t *testing.T) {
		before := a.notices(m.customer, "").UnreadCount
		o := m.placed()
		if _, res := m.act(o, "customer", "cancel"); res.status != http.StatusOK {
			t.Fatalf("cancel: %d %s", res.status, res.raw)
		}
		if n := newest(m.vendor); n.Title != "Order "+o.Number+" cancelled" {
			t.Errorf("the store hears: %+v", n)
		}
		if after := a.notices(m.customer, "").UnreadCount; after != before {
			t.Errorf("the customer was told about their own cancellation")
		}
	})
}
