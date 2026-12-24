package main

import (
	"bytes"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"maach/services/api/internal/orders"
	"maach/services/api/internal/platform/dbtest"
)

// issueUploadFor asks for an upload URL for a photograph of a problem with an order.
func (a *app) issueUploadFor(token string, orderID uuid.UUID, size int) (orders.PhotoUpload, result) {
	a.t.Helper()
	res := a.call(http.MethodPost, "/v1/orders/"+orderID.String()+"/issue/photos", token, map[string]any{"size_bytes": size})
	var upload orders.PhotoUpload
	if res.status == http.StatusCreated {
		res.into(a.t, &upload)
	}
	return upload, res
}

// evidence uploads one file for a report on an order and returns its key.
func (a *app) evidence(token string, orderID uuid.UUID, file []byte) string {
	a.t.Helper()
	upload, res := a.issueUploadFor(token, orderID, len(file))
	if res.status != http.StatusCreated {
		a.t.Fatalf("upload url: %d %s", res.status, res.raw)
	}
	if status := put(a.t, upload.UploadURL, orders.PhotoContentType, file); status != http.StatusOK {
		a.t.Fatalf("upload: %d", status)
	}
	return upload.Key
}

// report says something was wrong with an order.
func (a *app) report(token string, orderID uuid.UUID, body map[string]any) (orders.Response, result) {
	a.t.Helper()
	res := a.call(http.MethodPost, "/v1/orders/"+orderID.String()+"/issue", token, body)
	var o orders.Response
	if res.status == http.StatusCreated {
		res.into(a.t, &o)
	}
	return o, res
}

// resolve answers the report on an order.
func (a *app) resolve(token string, orderID uuid.UUID, resolution string) (orders.Response, result) {
	a.t.Helper()
	res := a.call(http.MethodPost, "/v1/admin/orders/"+orderID.String()+"/issue/resolve", token, map[string]any{"resolution": resolution})
	var o orders.Response
	if res.status == http.StatusOK {
		res.into(a.t, &o)
	}
	return o, res
}

func TestReportingAProblemWithAnOrder(t *testing.T) {
	m := newMarket(t)
	a := m.a
	order := m.orderIn("delivered")
	other := m.orderIn("delivered") // a second order, with nothing wrong with it
	storeHad := len(a.notices(m.vendor, "").Items)
	customerHad := len(a.notices(m.customer, "").Items)

	first := a.evidence(m.customer, order.ID, photograph(t, 640, 480))
	second := a.evidence(m.customer, order.ID, photograph(t, 300, 400))
	if !strings.HasPrefix(first, "uploads/issues/"+order.ID.String()+"/") {
		t.Fatalf("upload key = %q", first)
	}

	reported, res := a.report(m.customer, order.ID, map[string]any{
		"kind": "not_fresh", "note": "  The gills were brown and it smelt.  ", "photos": []string{first, second},
	})
	if res.status != http.StatusCreated {
		t.Fatalf("report: %d %s", res.status, res.raw)
	}
	issue := reported.Issue
	if issue == nil || issue.Kind != "not_fresh" || issue.Status != "open" || issue.Resolution != nil || issue.ResolvedAt != nil ||
		issue.Note == nil || *issue.Note != "The gills were brown and it smelt." {
		t.Fatalf("issue = %+v", issue)
	}
	if len(issue.Photos) != 2 || issue.Photos[0].Width != 640 || issue.Photos[0].Height != 480 || issue.Photos[1].Width != 300 {
		t.Fatalf("photographs, in the order given, with their sizes: %+v", issue.Photos)
	}

	t.Run("what is kept is the picture and nothing else", func(t *testing.T) {
		kept := dbtest.Keys(t, a.media, "issues/")
		want := []string{
			fmt.Sprintf("issues/%s/%s/1.jpg", m.store.ID, issue.ID),
			fmt.Sprintf("issues/%s/%s/2.jpg", m.store.ID, issue.ID),
		}
		if fmt.Sprint(kept) != fmt.Sprint(want) {
			t.Fatalf("kept = %v, want %v", kept, want)
		}
		for i, photo := range issue.Photos {
			body, contentType := fetch(t, photo.URL)
			if contentType != "image/jpeg" {
				t.Errorf("photograph %d is served as %q", i+1, contentType)
			}
			if bytes.Contains(body, []byte("Hindustan Park")) || bytes.Contains(body, []byte("Exif")) {
				t.Errorf("photograph %d still says where it was taken", i+1)
			}
		}
		if left := dbtest.Keys(t, a.media, "uploads/"); len(left) != 0 {
			t.Fatalf("uploads left behind: %v", left)
		}
	})

	t.Run("the order shows it to all three parties", func(t *testing.T) {
		for who, path := range map[string]string{
			m.customer:     "/v1/orders/" + order.ID.String(),
			m.vendor:       "/v1/vendor/orders/" + order.ID.String(),
			a.adminToken(): "/v1/admin/orders/" + order.ID.String(),
		} {
			got, res := a.getOrder(path, who)
			if res.status != http.StatusOK || got.Issue == nil || got.Issue.ID != issue.ID || len(got.Issue.Photos) != 2 {
				t.Errorf("%s: %d %+v", path, res.status, got.Issue)
			}
		}
		if got, _ := a.getOrder("/v1/orders/"+other.ID.String(), m.customer); got.Issue != nil {
			t.Errorf("the order nothing was said about: %+v", got.Issue)
		}
	})

	t.Run("the store is told, and the customer is not told what they said", func(t *testing.T) {
		store := a.notices(m.vendor, "")
		if len(store.Items) != storeHad+1 {
			t.Fatalf("the store's inbox: %v", titles(store))
		}
		told := store.Items[0]
		if told.Kind != "issue_reported" || told.Title != "Problem reported with order "+order.Number ||
			!strings.Contains(told.Body, "the fish was not fresh") || !strings.Contains(string(told.Data), order.ID.String()) {
			t.Fatalf("what the store was told: %+v %s", told, told.Data)
		}
		// The customer's own words go to whoever settles it, not into a notification.
		if strings.Contains(told.Body, "gills") {
			t.Errorf("the notice quotes the customer: %q", told.Body)
		}
		if got := a.notices(m.customer, ""); len(got.Items) != customerHad {
			t.Fatalf("the customer's inbox: %v", titles(got))
		}
	})

	lists := map[string]string{m.customer: "/v1/orders", m.vendor: "/v1/vendor/orders", a.adminToken(): "/v1/admin/orders"}
	listed := func(state string) {
		t.Helper()
		for who, path := range lists {
			waiting := a.orderPage(path+"?issue="+state, who)
			if len(waiting.Items) != 1 || waiting.Items[0].ID != order.ID || waiting.Items[0].Issue == nil {
				t.Errorf("%s?issue=%s: %d orders", path, state, len(waiting.Items))
			}
		}
	}
	t.Run("each list of orders can be narrowed to the ones with a problem waiting", func(t *testing.T) {
		listed("open")
		for who, path := range lists {
			if answered := a.orderPage(path+"?issue=resolved", who); len(answered.Items) != 0 {
				t.Errorf("%s?issue=resolved: %d orders", path, len(answered.Items))
			}
			if all := a.orderPage(path, who); len(all.Items) != 2 {
				t.Errorf("%s: %d orders", path, len(all.Items))
			}
			wantCode(t, a.call(http.MethodGet, path+"?issue=closed", who, nil), http.StatusBadRequest, "invalid_issue")
		}
	})

	t.Run("only an admin answers it, and has to say something", func(t *testing.T) {
		_, res := a.resolve(m.customer, order.ID, "Refund me")
		if res.status != http.StatusForbidden {
			t.Errorf("the customer: %d %s", res.status, res.raw)
		}
		_, res = a.resolve(m.vendor, order.ID, "Nothing was wrong")
		if res.status != http.StatusForbidden {
			t.Errorf("the store: %d %s", res.status, res.raw)
		}
		for name, words := range map[string]string{"nothing": "", "only spaces": "   ", "too much": strings.Repeat("x", 401)} {
			if _, res := a.resolve(a.adminToken(), order.ID, words); res.status != http.StatusUnprocessableEntity {
				t.Errorf("%s: %d %s", name, res.status, res.raw)
			}
		}
		if got, _ := a.getOrder("/v1/orders/"+order.ID.String(), m.customer); got.Issue.Status != "open" {
			t.Fatalf("after refused answers: %+v", got.Issue)
		}
	})

	decision := "We are sorry. The shop will send fresh rohu tomorrow morning at no charge."
	t.Run("the answer closes it and reaches the customer in the admin's words", func(t *testing.T) {
		a.now = a.now.Add(40 * time.Minute)
		got, res := a.resolve(a.adminToken(), order.ID, "  "+decision+"  ")
		if res.status != http.StatusOK || got.Issue == nil || got.Issue.Status != "resolved" || got.Issue.Resolution == nil ||
			*got.Issue.Resolution != decision || got.Issue.ResolvedAt == nil || !got.Issue.ResolvedAt.Equal(a.now) {
			t.Fatalf("resolve: %d %s", res.status, res.raw)
		}
		inbox := a.notices(m.customer, "")
		if len(inbox.Items) != customerHad+1 {
			t.Fatalf("the customer's inbox: %v", titles(inbox))
		}
		if told := inbox.Items[0]; told.Kind != "issue_resolved" || told.Title != "About your report on order "+order.Number || told.Body != decision {
			t.Fatalf("what the customer was told: %+v", told)
		}
		if store := a.notices(m.vendor, ""); len(store.Items) != storeHad+1 {
			t.Fatalf("the store's inbox: %v", titles(store))
		}
		listed("resolved")
		for who, path := range lists {
			if waiting := a.orderPage(path+"?issue=open", who); len(waiting.Items) != 0 {
				t.Errorf("%s?issue=open: %d orders", path, len(waiting.Items))
			}
		}
	})

	t.Run("it is answered once, and reported once", func(t *testing.T) {
		_, res := a.resolve(a.adminToken(), order.ID, "On second thoughts, no.")
		wantCode(t, res, http.StatusConflict, "issue_resolved")
		if got, _ := a.getOrder("/v1/orders/"+order.ID.String(), m.customer); *got.Issue.Resolution != decision {
			t.Fatalf("the first answer no longer stands: %+v", got.Issue)
		}
		_, res = a.report(m.customer, order.ID, map[string]any{"kind": "missing_item"})
		wantCode(t, res, http.StatusConflict, "already_reported")
		_, res = a.issueUploadFor(m.customer, order.ID, 1000)
		wantCode(t, res, http.StatusConflict, "already_reported")
	})

	t.Run("an order nobody complained of has nothing to answer", func(t *testing.T) {
		_, res := a.resolve(a.adminToken(), other.ID, "All good")
		wantCode(t, res, http.StatusNotFound, "no_issue")
		_, res = a.resolve(a.adminToken(), uuid.New(), "All good")
		wantCode(t, res, http.StatusNotFound, "not_found")
	})
}

func TestWhenAProblemCanBeReported(t *testing.T) {
	m := newMarket(t)
	a := m.a
	file := photograph(t, 320, 240)

	t.Run("only with a delivered order of one's own", func(t *testing.T) {
		delivered := m.orderIn("delivered")
		// Each of these is someone else's order: one person may have only so
		// many unfinished at a time.
		mine, myHome := m.customer, m.home
		for _, status := range []string{"placed", "out_for_delivery", "cancelled", "declined"} {
			m.newcomer()
			o := m.orderIn(status)
			_, res := a.issueUploadFor(m.customer, o.ID, len(file))
			wantCode(t, res, http.StatusConflict, "order_not_delivered")
			_, res = a.report(m.customer, o.ID, map[string]any{"kind": "missing_item"})
			wantCode(t, res, http.StatusConflict, "order_not_delivered")
		}
		m.customer, m.home = mine, myHome
		stranger := a.customer()
		_, res := a.issueUploadFor(stranger, delivered.ID, len(file))
		wantCode(t, res, http.StatusNotFound, "not_found")
		_, res = a.report(stranger, delivered.ID, map[string]any{"kind": "missing_item"})
		wantCode(t, res, http.StatusNotFound, "not_found")
		// The store's owner is not the customer either.
		_, res = a.report(m.vendor, delivered.ID, map[string]any{"kind": "missing_item"})
		wantCode(t, res, http.StatusNotFound, "not_found")
		_, res = a.report(m.customer, uuid.New(), map[string]any{"kind": "missing_item"})
		wantCode(t, res, http.StatusNotFound, "not_found")
		if res := a.call(http.MethodPost, "/v1/orders/"+delivered.ID.String()+"/issue", "", map[string]any{"kind": "missing_item"}); res.status != http.StatusUnauthorized {
			t.Errorf("signed out: %d", res.status)
		}
		if n := a.count(`SELECT count(*) FROM order_issues`); n != 0 {
			t.Fatalf("%d reports exist", n)
		}
	})

	t.Run("for a day after it was delivered", func(t *testing.T) {
		before := a.now
		defer func() { a.now = before }()
		late, intime := m.orderIn("delivered"), m.orderIn("delivered")

		a.now = late.DeliveredAt.Add(orders.IssueWindow)
		_, res := a.issueUploadFor(m.customer, late.ID, len(file))
		wantCode(t, res, http.StatusConflict, "issue_window_closed")
		_, res = a.report(m.customer, late.ID, map[string]any{"kind": "missing_item"})
		wantCode(t, res, http.StatusConflict, "issue_window_closed")

		a.now = intime.DeliveredAt.Add(orders.IssueWindow - time.Nanosecond)
		if _, res := a.report(m.customer, intime.ID, map[string]any{"kind": "missing_item"}); res.status != http.StatusCreated {
			t.Fatalf("a moment before the day is up: %d %s", res.status, res.raw)
		}
	})

	t.Run("with a photograph where a photograph is the evidence", func(t *testing.T) {
		o := m.orderIn("delivered")
		for _, kind := range []string{"not_fresh", "wrong_item", "wrong_cut", "damaged"} {
			_, res := a.report(m.customer, o.ID, map[string]any{"kind": kind, "note": "See for yourself"})
			if res.status != http.StatusUnprocessableEntity || res.errorBody(t).Fields["photos"] == "" {
				t.Errorf("%s without a photograph: %d %s", kind, res.status, res.raw)
			}
		}
		for name, body := range map[string]map[string]any{
			"something else, unsaid":         {"kind": "other"},
			"something else, said in spaces": {"kind": "other", "note": "    "},
		} {
			_, res := a.report(m.customer, o.ID, body)
			if res.status != http.StatusUnprocessableEntity || res.errorBody(t).Fields["note"] == "" {
				t.Errorf("%s: %d %s", name, res.status, res.raw)
			}
		}
		for name, body := range map[string]map[string]any{
			"no kind":           {"note": "It was bad"},
			"a kind of our own": {"kind": "too_expensive"},
			"too many words":    {"kind": "other", "note": strings.Repeat("x", 1001)},
		} {
			if _, res := a.report(m.customer, o.ID, body); res.status != http.StatusUnprocessableEntity {
				t.Errorf("%s: %d %s", name, res.status, res.raw)
			}
		}
		if n := a.count(`SELECT count(*) FROM order_issues WHERE order_id = $1`, o.ID); n != 0 {
			t.Fatalf("%d reports exist", n)
		}
		// A short weight can be reported with nothing but the word for it.
		got, res := a.report(m.customer, o.ID, map[string]any{"kind": "short_weight"})
		if res.status != http.StatusCreated || got.Issue.Note != nil || len(got.Issue.Photos) != 0 {
			t.Fatalf("a short weight: %d %s", res.status, res.raw)
		}
	})

	t.Run("with photographs uploaded for this report and no other", func(t *testing.T) {
		o, another := m.orderIn("delivered"), m.orderIn("delivered")
		forItsReview := a.uploaded(m.customer, o.ID, file)
		forAnother := a.evidence(m.customer, another.ID, file)
		good := a.evidence(m.customer, o.ID, file)
		for name, photos := range map[string][]string{
			"a photograph uploaded for the order's review": {forItsReview},
			"another order's evidence":                     {forAnother},
			"a key nobody was given":                       {"uploads/issues/" + o.ID.String() + "/" + uuid.NewString() + ".jpg"},
			"a key that climbs out of the folder":          {"uploads/issues/" + o.ID.String() + "/../" + another.ID.String() + "/x.jpg"},
			"the same photograph twice":                    {good, good},
			"a file that is not a photograph":              {a.evidence(m.customer, o.ID, []byte("<script>alert(1)</script>"))},
		} {
			_, res := a.report(m.customer, o.ID, map[string]any{"kind": "damaged", "photos": photos})
			if res.status != http.StatusUnprocessableEntity || res.errorBody(t).Fields["photos"] == "" {
				t.Errorf("%s: %d %s, want 422 on photos", name, res.status, res.raw)
			}
		}
		if kept := dbtest.Keys(t, a.media, "issues/"); len(kept) != 0 {
			t.Fatalf("kept files without a report: %v", kept)
		}
		// And a review cannot borrow a report's upload.
		_, res := a.review(m.customer, o.ID, map[string]any{"rating": 2, "photos": []string{good}})
		if res.status != http.StatusUnprocessableEntity {
			t.Errorf("a review with a report's upload: %d %s", res.status, res.raw)
		}
		if got, res := a.report(m.customer, o.ID, map[string]any{"kind": "damaged", "photos": []string{good}}); res.status != http.StatusCreated || len(got.Issue.Photos) != 1 {
			t.Fatalf("the good upload: %d %s", res.status, res.raw)
		}
	})
}

// Two taps on "send" make one report, and the loser's photographs do not stay.
func TestAnOrderIsReportedOnce(t *testing.T) {
	m := newMarket(t)
	a := m.a
	order := m.orderIn("delivered")
	keys := make([]string, 4)
	for i := range keys {
		keys[i] = a.evidence(m.customer, order.ID, photograph(t, 240, 180))
	}
	storeHad := len(a.notices(m.vendor, "").Items)

	var wg sync.WaitGroup
	statuses := make([]int, len(keys))
	for i, key := range keys {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, res := a.report(m.customer, order.ID, map[string]any{"kind": "damaged", "photos": []string{key}})
			statuses[i] = res.status
		}()
	}
	wg.Wait()

	made := 0
	for _, status := range statuses {
		switch status {
		case http.StatusCreated:
			made++
		case http.StatusConflict:
		default:
			t.Errorf("a status of %d", status)
		}
	}
	if made != 1 {
		t.Fatalf("statuses = %v, want one 201 and the rest 409", statuses)
	}
	if n := a.count(`SELECT count(*) FROM order_issue_photos`); n != 1 {
		t.Fatalf("%d photograph rows", n)
	}
	if kept := dbtest.Keys(t, a.media, "issues/"); len(kept) != 1 {
		t.Fatalf("kept = %v, want the one report's one photograph", kept)
	}
	if store := a.notices(m.vendor, ""); len(store.Items) != storeHad+1 {
		t.Fatalf("the store was told %d times", len(store.Items)-storeHad)
	}
}

// Two admins answering at once: one answer stands and the customer hears once.
func TestAReportIsAnsweredOnce(t *testing.T) {
	m := newMarket(t)
	a := m.a
	order := m.orderIn("delivered")
	if _, res := a.report(m.customer, order.ID, map[string]any{"kind": "short_weight"}); res.status != http.StatusCreated {
		t.Fatalf("report: %d %s", res.status, res.raw)
	}
	customerHad := len(a.notices(m.customer, "").Items)
	admin := a.adminToken()

	var wg sync.WaitGroup
	statuses := make([]int, 4)
	for i := range statuses {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, res := a.resolve(admin, order.ID, fmt.Sprintf("Answer number %d", i))
			statuses[i] = res.status
		}()
	}
	wg.Wait()

	answered := 0
	for _, status := range statuses {
		switch status {
		case http.StatusOK:
			answered++
		case http.StatusConflict:
		default:
			t.Errorf("a status of %d", status)
		}
	}
	if answered != 1 {
		t.Fatalf("statuses = %v, want one 200 and the rest 409", statuses)
	}
	if inbox := a.notices(m.customer, ""); len(inbox.Items) != customerHad+1 {
		t.Fatalf("the customer heard %d times", len(inbox.Items)-customerHad)
	}
}
