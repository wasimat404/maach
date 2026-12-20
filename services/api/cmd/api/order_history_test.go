package main

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"maach/services/api/internal/orders"
	"maach/services/api/internal/platform/httpx"
	"maach/services/api/internal/vendors"
)

// orderNumbers lists a page's orders by number, in the order they came.
func orderNumbers(page httpx.Page[orders.Response]) string {
	numbers := make([]string, len(page.Items))
	for i, o := range page.Items {
		numbers[i] = o.Number
	}
	return strings.Join(numbers, " ")
}

func (a *app) orderPage(path, token string) httpx.Page[orders.Response] {
	a.t.Helper()
	res := a.call(http.MethodGet, path, token, nil)
	if res.status != http.StatusOK {
		a.t.Fatalf("GET %s: %d %s", path, res.status, res.raw)
	}
	var page httpx.Page[orders.Response]
	res.into(a.t, &page)
	return page
}

// madeAt moves an order to the moment it is to have been made at. Lists are
// ordered and narrowed by that moment, which the database stamps itself.
func (a *app) madeAt(o orders.Response, at time.Time) {
	a.t.Helper()
	if _, err := a.pool.Exec(context.Background(), `UPDATE orders SET created_at = $2 WHERE id = $1`, o.ID, at); err != nil {
		a.t.Fatal(err)
	}
}

func TestOrderListsCanBeNarrowed(t *testing.T) {
	m := newMarket(t)
	a := m.a
	admin := a.adminToken()
	ist := func(day, hour, minute int) time.Time {
		return time.Date(2026, time.December, day, hour, minute, 0, 0, vendors.IST)
	}

	// Five orders over three days, oldest first, each ending somewhere else.
	step := func(o orders.Response, role, action string) orders.Response {
		t.Helper()
		o, res := m.act(o, role, action)
		if res.status != http.StatusOK {
			t.Fatalf("%s: %d %s", action, res.status, res.raw)
		}
		return o
	}
	delivered := m.orderIn("delivered")
	declined := step(m.placed(), "vendor", "decline")
	cancelled := step(m.placed(), "customer", "cancel")
	preparing := m.orderIn("preparing")
	waiting := m.placed()
	a.madeAt(delivered, ist(13, 23, 59)) // the last minute of the 13th in India
	a.madeAt(declined, ist(14, 0, 0))    // the first moment of the 14th
	a.madeAt(cancelled, ist(14, 18, 30))
	a.madeAt(preparing, ist(15, 9, 0))
	a.madeAt(waiting, ist(15, 9, 5))

	lists := map[string]struct{ path, token string }{
		"the customer's":       {"/v1/orders", m.customer},
		"the store's":          {"/v1/vendor/orders", m.vendor},
		"the admin's":          {"/v1/admin/orders", admin},
		"the admin's, a store": {"/v1/admin/orders?vendor_id=" + m.store.ID.String(), admin},
	}
	n := func(os ...orders.Response) string {
		numbers := make([]string, len(os))
		for i, o := range os {
			numbers[i] = o.Number
		}
		return strings.Join(numbers, " ")
	}
	for name, l := range lists {
		get := func(query string) string {
			sep := "?"
			if strings.Contains(l.path, "?") {
				sep = "&"
			}
			if query == "" {
				sep = ""
			}
			return orderNumbers(a.orderPage(l.path+sep+query, l.token))
		}
		for query, want := range map[string]string{
			"":                                      n(waiting, preparing, cancelled, declined, delivered),
			"status=delivered":                      n(delivered),
			"status=declined,cancelled":             n(cancelled, declined),
			"status=declined&status=cancelled":      n(cancelled, declined),
			"status=delivered,delivered,":           n(delivered),
			"status=out_for_delivery":               "",
			"from=2026-12-14":                       n(waiting, preparing, cancelled, declined),
			"to=2026-12-13":                         n(delivered),
			"from=2026-12-14&to=2026-12-14":         n(cancelled, declined),
			"from=2026-12-13&to=2026-12-15":         n(waiting, preparing, cancelled, declined, delivered),
			"from=2026-12-16":                       "",
			"to=2026-12-12":                         "",
			"status=placed,preparing&to=2026-12-14": "",
			"status=delivered,cancelled&from=2026-12-14&to=2026-12-15": n(cancelled),
		} {
			if got := get(query); got != want {
				t.Errorf("%s list, %q: %q, want %q", name, query, got, want)
			}
		}

		t.Run(name+" list pages within what it was narrowed to", func(t *testing.T) {
			query := "status=delivered,declined,cancelled&from=2026-12-13&limit=1"
			sep := "?"
			if strings.Contains(l.path, "?") {
				sep = "&"
			}
			var seen []string
			cursor := ""
			for range 4 {
				page := a.orderPage(l.path+sep+query+cursor, l.token)
				seen = append(seen, orderNumbers(page))
				if page.NextCursor == nil {
					break
				}
				cursor = "&cursor=" + *page.NextCursor
			}
			if got := strings.Join(seen, " "); got != n(cancelled, declined, delivered) {
				t.Errorf("pages = %q, want %q", got, n(cancelled, declined, delivered))
			}
		})

		for query, code := range map[string]string{
			"status=lost":                   "invalid_status",
			"status=delivered,lost":         "invalid_status",
			"status=Delivered":              "invalid_status",
			"from=15-12-2026":               "invalid_date",
			"to=2026-12-32":                 "invalid_date",
			"from=2026-12-15T00:00:00Z":     "invalid_date",
			"from=2026-12-15&to=2026-12-14": "invalid_date",
		} {
			sep := "?"
			if strings.Contains(l.path, "?") {
				sep = "&"
			}
			res := a.call(http.MethodGet, l.path+sep+query, l.token, nil)
			if res.status != http.StatusBadRequest || res.errorBody(t).Code != code {
				t.Errorf("%s list, %q: %d %s, want 400 %s", name, query, res.status, res.raw, code)
			}
		}
	}

	t.Run("narrowing does not widen whose orders are listed", func(t *testing.T) {
		stranger := a.customer()
		if got := orderNumbers(a.orderPage("/v1/orders?status=delivered&from=2026-12-01", stranger)); got != "" {
			t.Errorf("another customer sees %q", got)
		}
		neighbour, _ := a.openShop("Lake Market Machher Dokan", gariahat, 5000)
		if got := orderNumbers(a.orderPage("/v1/vendor/orders?status=delivered&from=2026-12-01", neighbour)); got != "" {
			t.Errorf("another store sees %q", got)
		}
	})
}

// A customer finds an order by part of its number or of a fish in it, and
// every line says which fish it is of.
func TestCustomerSearchesTheirOrders(t *testing.T) {
	m := newMarket(t)
	a := m.a
	ilish := a.addItem(m.vendor, a.listing("ilish"))
	// A store may call a fish what it likes; the line keeps that name.
	riverKatla := a.addItem(m.vendor, with(a.listing("katla"), map[string]any{"names_override": map[string]string{"en": "River Katla 100%", "bn": "কাতলা"}}))

	order := func(lines ...map[string]any) orders.Response {
		t.Helper()
		o, res := a.order(m.customer, uuid.NewString(), m.cod(lines...))
		if res.status != http.StatusCreated {
			t.Fatalf("order: %d %s", res.status, res.raw)
		}
		return o
	}
	rohuOnly := order(line(m.rohu, "whole", 1000))
	both := order(line(m.rohu, "whole", 500), line(ilish, "whole", 500))
	katla := order(line(riverKatla, "whole", 500))

	search := func(q string) string {
		t.Helper()
		return orderNumbers(a.orderPage("/v1/orders?q="+url.QueryEscape(q), m.customer))
	}
	n := func(os ...orders.Response) string {
		numbers := make([]string, len(os))
		for i, o := range os {
			numbers[i] = o.Number
		}
		return strings.Join(numbers, " ")
	}

	t.Run("by a fish, in either language and any case", func(t *testing.T) {
		for q, want := range map[string]string{
			"ilish": n(both),
			"ILI":   n(both),
			"ইলিশ":  n(both),
			"rohu":  n(both, rohuOnly),
			"shark": "",
		} {
			if got := search(q); got != want {
				t.Errorf("q=%q: %q, want %q", q, got, want)
			}
		}
	})

	t.Run("by number, with or without the hash", func(t *testing.T) {
		for _, q := range []string{both.Number, "#" + both.Number, "  " + strings.ToLower(both.Number) + " "} {
			if got := search(q); got != n(both) {
				t.Errorf("q=%q: %q, want %q", q, got, n(both))
			}
		}
	})

	t.Run("what is typed is matched as written, not as a pattern", func(t *testing.T) {
		// "%" and "_" mean themselves: only the katla is called "100%".
		for q, want := range map[string]string{"100%": n(katla), "%": n(katla), "_": "", `\`: ""} {
			if got := search(q); got != want {
				t.Errorf("q=%q: %q, want %q", q, got, want)
			}
		}
	})

	t.Run("an empty search is no search, and narrowing still applies", func(t *testing.T) {
		if got := search("  "); got != n(katla, both, rohuOnly) {
			t.Errorf("empty: %q", got)
		}
		if got := orderNumbers(a.orderPage("/v1/orders?q=rohu&status=delivered", m.customer)); got != "" {
			t.Errorf("rohu, delivered: %q, want none", got)
		}
	})

	t.Run("too long to be a number or a name", func(t *testing.T) {
		res := a.call(http.MethodGet, "/v1/orders?q="+strings.Repeat("a", 61), m.customer, nil)
		if res.status != http.StatusBadRequest || res.errorBody(t).Code != "invalid_query" {
			t.Errorf("%d %s", res.status, res.raw)
		}
	})

	t.Run("only their own orders", func(t *testing.T) {
		if got := orderNumbers(a.orderPage("/v1/orders?q=rohu", a.customer())); got != "" {
			t.Errorf("another customer finds %q", got)
		}
	})

	t.Run("each line names its fish", func(t *testing.T) {
		page := a.orderPage("/v1/orders?q="+both.Number, m.customer)
		got := make([]string, 0, 2)
		for _, item := range page.Items[0].Items {
			got = append(got, item.Fish.Slug+"/"+item.Fish.Category)
		}
		if strings.Join(got, " ") != "rohu/freshwater ilish/freshwater" {
			t.Errorf("fish = %v", got)
		}
		if listed := page.Items[0].Items[0]; katla.Items[0].Fish.Slug != "katla" || katla.Items[0].Names["en"] != "River Katla 100%" || listed.Fish.Names["en"] != "Rohu" {
			t.Errorf("a line keeps the store's name beside the catalogue's fish: %+v / %+v", katla.Items[0], listed)
		}
	})

	t.Run("a priced cart names its fish too", func(t *testing.T) {
		res := a.call(http.MethodPost, "/v1/cart/price", m.customer, m.cart(line(ilish, "whole", 500)))
		if res.status != http.StatusOK || !strings.Contains(string(res.raw), `"slug":"ilish"`) {
			t.Errorf("%d %s", res.status, res.raw)
		}
	})
}
