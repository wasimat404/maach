package main

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"maach/services/api/internal/orders"
)

// review posts a review of an order as the given account.
func (a *app) review(token string, orderID uuid.UUID, body map[string]any) (orders.Response, result) {
	a.t.Helper()
	res := a.call(http.MethodPost, "/v1/orders/"+orderID.String()+"/review", token, body)
	var o orders.Response
	if res.status == http.StatusCreated {
		res.into(a.t, &o)
	}
	return o, res
}

// rating reads a store's rating as the vendors row holds it. The public store
// page shows the same numbers but is cached for a while.
func (a *app) rating(vendorID uuid.UUID) (average *float64, reviews int) {
	a.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err := a.pool.QueryRow(ctx, `SELECT rating_avg::float8, rating_count FROM vendors WHERE id = $1`, vendorID).Scan(&average, &reviews)
	if err != nil {
		a.t.Fatal(err)
	}
	return average, reviews
}

func TestReviewingADeliveredOrder(t *testing.T) {
	m := newMarket(t)
	a := m.a
	if average, n := a.rating(m.store.ID); average != nil || n != 0 {
		t.Fatalf("a new store's rating = %v from %d reviews, want none", average, n)
	}

	first := m.orderIn("delivered")
	if first.Review != nil {
		t.Fatalf("a fresh order already has a review: %+v", first.Review)
	}
	a.now = a.now.Add(time.Hour)
	reviewed, res := a.review(m.customer, first.ID, map[string]any{"rating": 4, "text": "  Fresh, and cut the way we asked.  "})
	if res.status != http.StatusCreated {
		t.Fatalf("review: %d %s", res.status, res.raw)
	}
	if reviewed.ID != first.ID || reviewed.Review == nil || reviewed.Review.Rating != 4 ||
		reviewed.Review.Text == nil || *reviewed.Review.Text != "Fresh, and cut the way we asked." {
		t.Fatalf("the order comes back with its review, trimmed: %+v", reviewed.Review)
	}
	if average, n := a.rating(m.store.ID); average == nil || *average != 4 || n != 1 {
		t.Errorf("after one review of 4: %v from %d", average, n)
	}

	t.Run("the review is on the order wherever it is read", func(t *testing.T) {
		read, _ := a.getOrder("/v1/orders/"+first.ID.String(), m.customer)
		store, _ := a.getOrder("/v1/vendor/orders/"+first.ID.String(), m.vendor)
		for who, o := range map[string]orders.Response{"customer": read, "store": store} {
			if o.Review == nil || o.Review.Rating != 4 {
				t.Errorf("as read by the %s: %+v", who, o.Review)
			}
		}
		res := a.call(http.MethodGet, "/v1/orders", m.customer, nil)
		var page struct{ Items []orders.Response }
		res.into(t, &page)
		if len(page.Items) != 1 || page.Items[0].Review == nil {
			t.Errorf("in the customer's list: %s", res.raw)
		}
	})

	t.Run("the rating is the mean of every review, to two places", func(t *testing.T) {
		for _, stars := range []int{5, 4} {
			if _, res := a.review(m.customer, m.orderIn("delivered").ID, map[string]any{"rating": stars}); res.status != http.StatusCreated {
				t.Fatalf("review: %d %s", res.status, res.raw)
			}
		}
		// 4, 5 and 4: 4.333...
		if average, n := a.rating(m.store.ID); average == nil || *average != 4.33 || n != 3 {
			t.Errorf("rating = %v from %d, want 4.33 from 3", average, n)
		}
	})

	t.Run("words are optional, and only spaces are no words", func(t *testing.T) {
		for _, body := range []map[string]any{{"rating": 5}, {"rating": 5, "text": "   "}} {
			o, res := a.review(m.customer, m.orderIn("delivered").ID, body)
			if res.status != http.StatusCreated || o.Review == nil || o.Review.Text != nil {
				t.Errorf("%v: %d %+v", body, res.status, o.Review)
			}
		}
	})
}

func TestReviewsThatAreRefused(t *testing.T) {
	m := newMarket(t)
	a := m.a
	delivered := m.orderIn("delivered")
	five := map[string]any{"rating": 5}

	t.Run("an order that has not been delivered", func(t *testing.T) {
		// These are other people's orders; the customer whose order was
		// delivered is put back afterwards for the cases below.
		reviewer, reviewersHome := m.customer, m.home
		defer func() { m.customer, m.home = reviewer, reviewersHome }()
		for _, status := range []string{"placed", "accepted", "out_for_delivery"} {
			m.newcomer()
			_, res := a.review(m.customer, m.orderIn(status).ID, five)
			wantCode(t, res, http.StatusConflict, "order_not_delivered")
		}
		cancelled := m.placed()
		if _, res := m.act(cancelled, "customer", "cancel"); res.status != http.StatusOK {
			t.Fatalf("cancel: %d", res.status)
		}
		_, res := a.review(m.customer, cancelled.ID, five)
		wantCode(t, res, http.StatusConflict, "order_not_delivered")
	})

	t.Run("someone else's order, or none", func(t *testing.T) {
		for who, token := range map[string]string{"another customer": a.customer(), "the store": m.vendor} {
			if _, res := a.review(token, delivered.ID, five); res.status != http.StatusNotFound {
				t.Errorf("%s: %d, want 404", who, res.status)
			}
		}
		if _, res := a.review(m.customer, uuid.New(), five); res.status != http.StatusNotFound {
			t.Errorf("an order that does not exist: %d, want 404", res.status)
		}
		if _, res := a.review("", delivered.ID, five); res.status != http.StatusUnauthorized {
			t.Errorf("without a token: %d, want 401", res.status)
		}
	})

	t.Run("a rating outside one to five, or too many words", func(t *testing.T) {
		for field, body := range map[string]map[string]any{
			"rating": {"text": "Good"},
			"text":   {"rating": 5, "text": strings.Repeat("ম", orders.MaxReviewLength+1)},
		} {
			_, res := a.review(m.customer, delivered.ID, body)
			if detail := wantCode(t, res, http.StatusUnprocessableEntity, "validation_failed"); detail.Fields[field] == "" {
				t.Errorf("no message for %s: %s", field, res.raw)
			}
		}
		for _, stars := range []int{0, 6, -1} {
			_, res := a.review(m.customer, delivered.ID, map[string]any{"rating": stars})
			wantCode(t, res, http.StatusUnprocessableEntity, "validation_failed")
		}
		// A rating is a whole number; anything else is not a readable request.
		if _, res := a.review(m.customer, delivered.ID, map[string]any{"rating": 4.5}); res.status != http.StatusBadRequest {
			t.Errorf("half a star: %d, want 400: %s", res.status, res.raw)
		}
		// A thousand letters of Bengali is a thousand characters, not three thousand bytes.
		if _, res := a.review(m.customer, m.orderIn("delivered").ID, map[string]any{"rating": 5, "text": strings.Repeat("ম", orders.MaxReviewLength)}); res.status != http.StatusCreated {
			t.Errorf("exactly 1000 characters: %d %s", res.status, res.raw)
		}
	})

	t.Run("nothing above left a review on the delivered order", func(t *testing.T) {
		if n := a.count(`SELECT count(*) FROM reviews WHERE order_id = $1`, delivered.ID); n != 0 {
			t.Fatalf("%d reviews, want 0", n)
		}
	})

	t.Run("a second review of the same order", func(t *testing.T) {
		if _, res := a.review(m.customer, delivered.ID, map[string]any{"rating": 2}); res.status != http.StatusCreated {
			t.Fatalf("first review: %d %s", res.status, res.raw)
		}
		before, n := a.rating(m.store.ID)
		_, res := a.review(m.customer, delivered.ID, five)
		wantCode(t, res, http.StatusConflict, "already_reviewed")
		if after, m := a.rating(m.store.ID); *after != *before || m != n {
			t.Errorf("the refused review moved the rating from %v/%d to %v/%d", *before, n, *after, m)
		}
	})
}

func TestReviewsAtTheSameMoment(t *testing.T) {
	m := newMarket(t)
	a := m.a

	t.Run("one order reviewed five times at once is reviewed once", func(t *testing.T) {
		o := m.orderIn("delivered")
		statuses := make([]int, 5)
		var wg sync.WaitGroup
		for i := range statuses {
			wg.Add(1)
			go func() {
				defer wg.Done()
				res := a.call(http.MethodPost, "/v1/orders/"+o.ID.String()+"/review", m.customer, map[string]any{"rating": 3})
				statuses[i] = res.status
			}()
		}
		wg.Wait()
		created := 0
		for _, status := range statuses {
			switch status {
			case http.StatusCreated:
				created++
			case http.StatusConflict:
			default:
				t.Errorf("status %d, want 201 or 409", status)
			}
		}
		if created != 1 {
			t.Errorf("%d reviews were accepted, want 1: %v", created, statuses)
		}
	})

	t.Run("eight orders reviewed at once all count towards the rating", func(t *testing.T) {
		stars := []int{1, 2, 3, 4, 5, 5, 4, 3}
		ids := make([]uuid.UUID, len(stars))
		for i := range stars {
			ids[i] = m.orderIn("delivered").ID
		}
		var wg sync.WaitGroup
		for i, rating := range stars {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if res := a.call(http.MethodPost, "/v1/orders/"+ids[i].String()+"/review", m.customer, map[string]any{"rating": rating}); res.status != http.StatusCreated {
					t.Errorf("review %d: %d %s", i, res.status, res.raw)
				}
			}()
		}
		wg.Wait()
		// With the 3 from above: nine reviews adding up to 30.
		if average, n := a.rating(m.store.ID); average == nil || *average != 3.33 || n != 9 {
			t.Errorf("rating = %v from %d, want 3.33 from 9", average, n)
		}
	})
}

func TestAReviewShowsOnTheStoresPageAtOnce(t *testing.T) {
	m := newMarket(t)
	a := m.a
	page := func() (average *float64, reviews int) {
		t.Helper()
		res := a.call(http.MethodGet, "/v1/vendors/"+m.store.Slug, "", nil)
		var body struct {
			Shop struct {
				RatingAvg   *float64 `json:"rating_avg"`
				RatingCount int      `json:"rating_count"`
			} `json:"shop"`
		}
		res.into(t, &body)
		return body.Shop.RatingAvg, body.Shop.RatingCount
	}

	o := m.orderIn("delivered")
	// Reading the page puts it in the cache, where it would stay for a while.
	if average, n := page(); average != nil || n != 0 {
		t.Fatalf("before any review: %v from %d", average, n)
	}
	if _, res := a.review(m.customer, o.ID, map[string]any{"rating": 5}); res.status != http.StatusCreated {
		t.Fatalf("review: %d %s", res.status, res.raw)
	}
	if average, n := page(); average == nil || *average != 5 || n != 1 {
		t.Errorf("straight after a review of 5: %v from %d", average, n)
	}
}
