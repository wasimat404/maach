package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"maach/services/api/internal/orders"
	"maach/services/api/internal/platform/dbtest"
	"maach/services/api/internal/platform/httpx"
	"maach/services/api/internal/storefront"
)

// whereItWasTaken stands in for what a phone writes into a photograph: where
// and when it was taken. No copy the API keeps may contain it.
const whereItWasTaken = "GPS 22.5177N 88.3653E 12 Hindustan Park"

// photograph is a JPEG of the given size, with a block of metadata in it the
// way a camera writes one (an APP1 segment straight after the start marker).
func photograph(t *testing.T, width, height int) []byte {
	t.Helper()
	picture := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			picture.Set(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 120, A: 255}) //nolint:gosec // a gradient; wrapping is fine
		}
	}
	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, picture, &jpeg.Options{Quality: 80}); err != nil {
		t.Fatal(err)
	}
	payload := append([]byte("Exif\x00\x00"), whereItWasTaken...)
	segment := []byte{0xFF, 0xE1, 0, 0}
	binary.BigEndian.PutUint16(segment[2:], uint16(len(payload)+2)) //nolint:gosec // a few dozen bytes
	out := append([]byte{}, encoded.Bytes()[:2]...)                 // the start-of-image marker
	out = append(out, segment...)
	out = append(out, payload...)
	return append(out, encoded.Bytes()[2:]...)
}

// uploadFor asks for an upload URL for a photograph of an order's review.
func (a *app) uploadFor(token string, orderID uuid.UUID, size int) (orders.PhotoUpload, result) {
	a.t.Helper()
	res := a.call(http.MethodPost, "/v1/orders/"+orderID.String()+"/review/photos", token, map[string]any{"size_bytes": size})
	var upload orders.PhotoUpload
	if res.status == http.StatusCreated {
		res.into(a.t, &upload)
	}
	return upload, res
}

// put sends bytes to an upload URL as a browser does and returns the status.
func put(t *testing.T, url, contentType string, body []byte) int {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPut, url, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", contentType)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	return res.StatusCode
}

// uploaded uploads one file for an order's review and returns its key.
func (a *app) uploaded(token string, orderID uuid.UUID, file []byte) string {
	a.t.Helper()
	upload, res := a.uploadFor(token, orderID, len(file))
	if res.status != http.StatusCreated {
		a.t.Fatalf("upload url: %d %s", res.status, res.raw)
	}
	if status := put(a.t, upload.UploadURL, orders.PhotoContentType, file); status != http.StatusOK {
		a.t.Fatalf("upload: %d", status)
	}
	return upload.Key
}

// fetch reads what a link to a photograph serves.
func fetch(t *testing.T, url string) (body []byte, contentType string) {
	t.Helper()
	res, err := http.Get(url) //nolint:gosec,noctx // a presigned link to the test bucket
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET photograph: %d", res.StatusCode)
	}
	body, err = io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return body, res.Header.Get("Content-Type")
}

func (a *app) publicReviews(slug, query string) (httpx.Page[storefront.Review], result) {
	a.t.Helper()
	res := a.call(http.MethodGet, "/v1/vendors/"+slug+"/reviews?"+query, "", nil)
	var page httpx.Page[storefront.Review]
	if res.status == http.StatusOK {
		res.into(a.t, &page)
	}
	return page, res
}

func TestAReviewWithPhotographs(t *testing.T) {
	m := newMarket(t)
	a := m.a
	order := m.orderIn("delivered")
	first := a.uploaded(m.customer, order.ID, photograph(t, 640, 480))
	second := a.uploaded(m.customer, order.ID, photograph(t, 300, 400))
	if !strings.HasPrefix(first, "uploads/reviews/"+order.ID.String()+"/") {
		t.Fatalf("upload key = %q", first)
	}

	reviewed, res := a.review(m.customer, order.ID, map[string]any{
		"rating": 5, "fish_rating": 5, "delivery_rating": 3, "text": "Lovely ilish, the rider was late.",
		"photos": []string{first, second},
	})
	if res.status != http.StatusCreated {
		t.Fatalf("review: %d %s", res.status, res.raw)
	}
	r := reviewed.Review
	if r == nil || r.Rating != 5 || r.FishRating == nil || *r.FishRating != 5 || r.DeliveryRating == nil || *r.DeliveryRating != 3 || r.HiddenAt != nil {
		t.Fatalf("review = %+v", r)
	}
	if len(r.Photos) != 2 || r.Photos[0].Width != 640 || r.Photos[0].Height != 480 || r.Photos[1].Width != 300 || r.Photos[1].Height != 400 {
		t.Fatalf("photographs, in the order given, with their sizes: %+v", r.Photos)
	}

	t.Run("what is kept is the picture and nothing else", func(t *testing.T) {
		kept := dbtest.Keys(t, a.media, "reviews/")
		want := []string{
			fmt.Sprintf("reviews/%s/%s/1.jpg", m.store.ID, r.ID),
			fmt.Sprintf("reviews/%s/%s/2.jpg", m.store.ID, r.ID),
		}
		if fmt.Sprint(kept) != fmt.Sprint(want) {
			t.Fatalf("kept = %v, want %v", kept, want)
		}
		for i, photo := range r.Photos {
			body, contentType := fetch(t, photo.URL)
			if contentType != "image/jpeg" {
				t.Errorf("photograph %d is served as %q", i+1, contentType)
			}
			if bytes.Contains(body, []byte("Hindustan Park")) || bytes.Contains(body, []byte("Exif")) || bytes.Contains(body, []byte("GPS")) {
				t.Errorf("photograph %d still says where it was taken", i+1)
			}
			header, format, err := image.DecodeConfig(bytes.NewReader(body))
			if err != nil || format != "jpeg" || int32(header.Width) != photo.Width || int32(header.Height) != photo.Height { //nolint:gosec // test sizes
				t.Errorf("photograph %d: %v %s %dx%d", i+1, err, format, header.Width, header.Height)
			}
		}
	})

	t.Run("the customer's own files are gone", func(t *testing.T) {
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
			if res.status != http.StatusOK || got.Review == nil || len(got.Review.Photos) != 2 || got.Review.ID != r.ID {
				t.Errorf("%s: %d %+v", path, res.status, got.Review)
			}
		}
		// And in the customer's list of orders.
		list := a.orderPage("/v1/orders", m.customer)
		if len(list.Items) != 1 || list.Items[0].Review == nil || len(list.Items[0].Review.Photos) != 2 {
			t.Errorf("the order list: %+v", list.Items)
		}
	})

	t.Run("anyone can read it on the store's page, without who wrote it", func(t *testing.T) {
		page, res := a.publicReviews(m.store.Slug, "")
		if res.status != http.StatusOK || len(page.Items) != 1 || page.NextCursor != nil {
			t.Fatalf("public reviews: %d %s", res.status, res.raw)
		}
		got := page.Items[0]
		if got.ID != r.ID || got.Rating != 5 || *got.FishRating != 5 || *got.DeliveryRating != 3 || *got.Text != "Lovely ilish, the rider was late." || len(got.Photos) != 2 {
			t.Fatalf("public review = %+v", got)
		}
		for _, photo := range got.Photos {
			if photo.Key != "" || photo.URL == "" {
				t.Fatalf("a public photograph carries a link and not its key: %+v", photo)
			}
			fetch(t, photo.URL)
		}
		for _, private := range []string{"customer", "order_id", "phone", "uploads/", order.ID.String()} {
			if strings.Contains(string(res.raw), private) {
				t.Errorf("the public list mentions %q: %s", private, res.raw)
			}
		}
		if got := res.header.Get("Cache-Control"); got != "public, max-age=30" {
			t.Errorf("Cache-Control = %q", got)
		}
	})

	t.Run("ratings of the parts are optional, and so are photographs", func(t *testing.T) {
		m.newcomer()
		plain := m.orderIn("delivered")
		got, res := a.review(m.customer, plain.ID, map[string]any{"rating": 2, "delivery_rating": 1})
		if res.status != http.StatusCreated || got.Review.FishRating != nil || *got.Review.DeliveryRating != 1 || len(got.Review.Photos) != 0 || got.Review.Photos == nil {
			t.Fatalf("a plain review: %d %+v", res.status, got.Review)
		}
		page, _ := a.publicReviews(m.store.Slug, "")
		if len(page.Items) != 2 || page.Items[0].Rating != 2 || page.Items[0].Photos == nil {
			t.Fatalf("newest first, and shown at once: %+v", page.Items)
		}
	})
}

func TestPhotographsThatAreRefused(t *testing.T) {
	m := newMarket(t)
	a := m.a
	order := m.orderIn("delivered")
	good := a.uploaded(m.customer, order.ID, photograph(t, 200, 200))

	// A second customer with a delivered order of their own, and an upload for it.
	mine, myHome := m.customer, m.home
	m.newcomer()
	theirs, theirOrder := m.customer, m.orderIn("delivered")
	theirUpload := a.uploaded(theirs, theirOrder.ID, photograph(t, 200, 200))
	m.customer, m.home = mine, myHome

	refused := func(name string, photos []string) {
		t.Helper()
		_, res := a.review(m.customer, order.ID, map[string]any{"rating": 4, "photos": photos})
		if res.status != http.StatusUnprocessableEntity || res.errorBody(t).Fields["photos"] == "" {
			t.Fatalf("%s: %d %s, want 422 on photos", name, res.status, res.raw)
		}
	}

	var notAPhoto bytes.Buffer
	if err := png.Encode(&notAPhoto, image.NewRGBA(image.Rect(0, 0, 50, 50))); err != nil {
		t.Fatal(err)
	}
	refused("a file that is a PNG inside", []string{a.uploaded(m.customer, order.ID, notAPhoto.Bytes())})
	refused("a file that is not a picture", []string{a.uploaded(m.customer, order.ID, []byte("<script>alert(1)</script>"))})
	refused("a picture wider than the limit", []string{a.uploaded(m.customer, order.ID, photograph(t, 2049, 10))})
	refused("a picture taller than the limit", []string{a.uploaded(m.customer, order.ID, photograph(t, 10, 2049))})
	refused("a JPEG cut short", []string{a.uploaded(m.customer, order.ID, photograph(t, 400, 400)[:900])})
	refused("a key nobody was given", []string{"uploads/reviews/" + order.ID.String() + "/" + uuid.NewString() + ".jpg"})
	refused("another order's upload", []string{theirUpload})
	refused("a key that climbs out of the order's folder", []string{"uploads/reviews/" + order.ID.String() + "/../" + theirOrder.ID.String() + "/x.jpg"})
	refused("a store's document", []string{"vendors/" + m.store.ID.String() + "/trade_license/licence.pdf"})
	refused("one of the kept copies", []string{fmt.Sprintf("reviews/%s/%s/1.jpg", m.store.ID, uuid.NewString())})
	refused("the same photograph twice", []string{good, good})
	refused("a good one and a bad one", []string{good, a.uploaded(m.customer, order.ID, []byte("not a jpeg"))})

	four := []string{good}
	for range 3 {
		four = append(four, a.uploaded(m.customer, order.ID, photograph(t, 100, 100)))
	}
	if _, res := a.review(m.customer, order.ID, map[string]any{"rating": 4, "photos": four}); res.status != http.StatusUnprocessableEntity {
		t.Fatalf("four photographs: %d %s", res.status, res.raw)
	}
	for name, body := range map[string]map[string]any{
		"a fish rating of six":      {"rating": 4, "fish_rating": 6},
		"a delivery rating of zero": {"rating": 4, "delivery_rating": 0},
		"an empty key":              {"rating": 4, "photos": []string{""}},
	} {
		if _, res := a.review(m.customer, order.ID, body); res.status != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s", name, res.status, res.raw)
		}
	}

	t.Run("none of that left a review, a rating or a kept file", func(t *testing.T) {
		if n := a.count(`SELECT count(*) FROM reviews`); n != 0 {
			t.Fatalf("%d reviews exist", n)
		}
		if average, n := a.rating(m.store.ID); average != nil || n != 0 {
			t.Fatalf("rating = %v from %d", average, n)
		}
		if kept := dbtest.Keys(t, a.media, "reviews/"); len(kept) != 0 {
			t.Fatalf("kept files without a review: %v", kept)
		}
	})

	t.Run("the good upload can still be used", func(t *testing.T) {
		got, res := a.review(m.customer, order.ID, map[string]any{"rating": 4, "photos": []string{good}})
		if res.status != http.StatusCreated || len(got.Review.Photos) != 1 {
			t.Fatalf("review with the good upload: %d %s", res.status, res.raw)
		}
	})
}

func TestUploadURLsForReviewPhotographs(t *testing.T) {
	m := newMarket(t)
	a := m.a
	open := m.placed()
	delivered := m.orderIn("delivered")
	file := photograph(t, 320, 240)

	t.Run("only for a delivered order of one's own", func(t *testing.T) {
		_, res := a.uploadFor(m.customer, open.ID, len(file))
		wantCode(t, res, http.StatusConflict, "order_not_delivered")
		_, res = a.uploadFor(a.customer(), delivered.ID, len(file))
		wantCode(t, res, http.StatusNotFound, "not_found")
		_, res = a.uploadFor(m.vendor, delivered.ID, len(file))
		wantCode(t, res, http.StatusNotFound, "not_found")
		_, res = a.uploadFor(m.customer, uuid.New(), len(file))
		wantCode(t, res, http.StatusNotFound, "not_found")
		if res := a.call(http.MethodPost, "/v1/orders/"+delivered.ID.String()+"/review/photos", "", map[string]any{"size_bytes": 10}); res.status != http.StatusUnauthorized {
			t.Errorf("signed out: %d", res.status)
		}
	})

	t.Run("only for a size a photograph may be", func(t *testing.T) {
		for _, size := range []int{0, -1, orders.MaxPhotoBytes + 1} {
			if _, res := a.uploadFor(m.customer, delivered.ID, size); res.status != http.StatusUnprocessableEntity {
				t.Errorf("size %d: %d %s", size, res.status, res.raw)
			}
		}
		if _, res := a.uploadFor(m.customer, delivered.ID, orders.MaxPhotoBytes); res.status != http.StatusCreated {
			t.Errorf("the largest allowed: %d %s", res.status, res.raw)
		}
	})

	t.Run("the URL takes that file and no other", func(t *testing.T) {
		upload, res := a.uploadFor(m.customer, delivered.ID, len(file))
		if res.status != http.StatusCreated || !upload.ExpiresAt.After(a.now) {
			t.Fatalf("upload url: %d %s", res.status, res.raw)
		}
		if status := put(t, upload.UploadURL, "image/png", file); status == http.StatusOK {
			t.Error("the URL took another kind of file")
		}
		if status := put(t, upload.UploadURL, orders.PhotoContentType, append(append([]byte{}, file...), 0)); status == http.StatusOK {
			t.Error("the URL took a file of another size")
		}
		if status := put(t, upload.UploadURL, orders.PhotoContentType, file); status != http.StatusOK {
			t.Errorf("the URL refused the file it was made for: %d", status)
		}
	})

	t.Run("not once the order has been reviewed", func(t *testing.T) {
		if _, res := a.review(m.customer, delivered.ID, map[string]any{"rating": 5}); res.status != http.StatusCreated {
			t.Fatalf("review: %d %s", res.status, res.raw)
		}
		_, res := a.uploadFor(m.customer, delivered.ID, len(file))
		wantCode(t, res, http.StatusConflict, "already_reviewed")
	})

	t.Run("and only so many in an hour", func(t *testing.T) {
		m.newcomer()
		again := m.orderIn("delivered")
		for i := range 30 {
			if _, res := a.uploadFor(m.customer, again.ID, len(file)); res.status != http.StatusCreated {
				t.Fatalf("upload url %d: %d %s", i+1, res.status, res.raw)
			}
		}
		_, res := a.uploadFor(m.customer, again.ID, len(file))
		wantCode(t, res, http.StatusTooManyRequests, "rate_limited")
		if res.header.Get("Retry-After") == "" {
			t.Error("no Retry-After on the refusal")
		}
	})
}

func TestTwoReviewsOfOneOrderAtOnceKeepOneSetOfPhotographs(t *testing.T) {
	m := newMarket(t)
	a := m.a
	order := m.orderIn("delivered")
	keys := make([]string, 4)
	for i := range keys {
		keys[i] = a.uploaded(m.customer, order.ID, photograph(t, 240, 180))
	}

	var wg sync.WaitGroup
	statuses := make([]int, len(keys))
	for i, key := range keys {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, res := a.review(m.customer, order.ID, map[string]any{"rating": 5, "photos": []string{key}})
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
	if n := a.count(`SELECT count(*) FROM review_photos`); n != 1 {
		t.Fatalf("%d photograph rows", n)
	}
	// The losers wrote their copies before finding out; those are gone again.
	if kept := dbtest.Keys(t, a.media, "reviews/"); len(kept) != 1 {
		t.Fatalf("kept = %v, want the one review's one photograph", kept)
	}
}

func TestAStoresPublicReviews(t *testing.T) {
	m := newMarket(t)
	a := m.a

	t.Run("a store nobody has reviewed has an empty list", func(t *testing.T) {
		page, res := a.publicReviews(m.store.Slug, "")
		if res.status != http.StatusOK || page.Items == nil || len(page.Items) != 0 || page.NextCursor != nil {
			t.Fatalf("%d %s", res.status, res.raw)
		}
	})

	// Twelve reviews, ten minutes apart, the latest rated 1 and the earliest 5.
	ids := make([]uuid.UUID, 12)
	for i := range ids {
		m.newcomer()
		order := m.orderIn("delivered")
		a.now = a.now.Add(10 * time.Minute)
		got, res := a.review(m.customer, order.ID, map[string]any{"rating": 1 + (11-i)%5, "text": fmt.Sprintf("review %d", i+1)})
		if res.status != http.StatusCreated {
			t.Fatalf("review %d: %d %s", i+1, res.status, res.raw)
		}
		ids[i] = got.Review.ID
		// The rows are made by the database's clock; put them where this test's clock is.
		if _, err := a.pool.Exec(context.Background(), `UPDATE reviews SET created_at = $2 WHERE id = $1`, ids[i], a.now); err != nil {
			t.Fatal(err)
		}
	}
	a.clearStorefrontCache()

	t.Run("ten at a time, newest first", func(t *testing.T) {
		first, _ := a.publicReviews(m.store.Slug, "")
		if len(first.Items) != 10 || first.NextCursor == nil || *first.Items[0].Text != "review 12" || *first.Items[9].Text != "review 3" {
			t.Fatalf("first page: %d items, next %v", len(first.Items), first.NextCursor)
		}
		second, res := a.publicReviews(m.store.Slug, "cursor="+*first.NextCursor)
		if res.status != http.StatusOK || len(second.Items) != 2 || second.NextCursor != nil || *second.Items[1].Text != "review 1" {
			t.Fatalf("second page: %d %s", res.status, res.raw)
		}
		_, res = a.publicReviews(m.store.Slug, "cursor=not-a-cursor")
		wantCode(t, res, http.StatusBadRequest, "invalid_page")
	})

	t.Run("only the first page is kept in the cache", func(t *testing.T) {
		first, _ := a.publicReviews(m.store.Slug, "")
		a.publicReviews(m.store.Slug, "cursor="+*first.NextCursor)
		if keys := a.cacheKeys("*reviews:*"); len(keys) != 1 {
			t.Fatalf("review cache keys = %v, want the one entry", keys)
		}
	})

	t.Run("an admin takes a review down and puts it back", func(t *testing.T) {
		admin := a.adminToken()
		before, n := a.rating(m.store.ID)
		newest := ids[11] // rated 1
		path := "/v1/admin/reviews/" + newest.String()

		var hidden orders.ReviewResponse
		res := a.call(http.MethodPost, path+"/hide", admin, nil)
		if res.status != http.StatusOK {
			t.Fatalf("hide: %d %s", res.status, res.raw)
		}
		res.into(t, &hidden)
		if hidden.ID != newest || hidden.HiddenAt == nil || !hidden.HiddenAt.Equal(a.now) {
			t.Fatalf("hidden review = %+v", hidden)
		}
		// Shown at once, with no wait for the cache.
		page, _ := a.publicReviews(m.store.Slug, "")
		if len(page.Items) != 10 || *page.Items[0].Text != "review 11" {
			t.Fatalf("after hiding, the list opens with %q", *page.Items[0].Text)
		}
		after, count := a.rating(m.store.ID)
		if count != n-1 || *after <= *before {
			t.Fatalf("rating went from %v of %d to %v of %d; the hidden 1 should not count", *before, n, *after, count)
		}

		// Hiding again changes nothing, and keeps the first moment.
		a.now = a.now.Add(time.Minute)
		var again orders.ReviewResponse
		a.call(http.MethodPost, path+"/hide", admin, nil).into(t, &again)
		if !again.HiddenAt.Equal(*hidden.HiddenAt) {
			t.Errorf("hidden_at moved from %v to %v", hidden.HiddenAt, again.HiddenAt)
		}

		var back orders.ReviewResponse
		a.call(http.MethodPost, path+"/unhide", admin, nil).into(t, &back)
		restored, count := a.rating(m.store.ID)
		if back.HiddenAt != nil || count != n || *restored != *before {
			t.Fatalf("after unhiding: %+v, rating %v of %d", back, *restored, count)
		}
		page, _ = a.publicReviews(m.store.Slug, "")
		if *page.Items[0].Text != "review 12" {
			t.Fatalf("after unhiding, the list opens with %q", *page.Items[0].Text)
		}
	})

	t.Run("its author still sees a review that was taken down, marked", func(t *testing.T) {
		author := m.customer // the last newcomer wrote review 12
		a.call(http.MethodPost, "/v1/admin/reviews/"+ids[11].String()+"/hide", a.adminToken(), nil)
		list := a.orderPage("/v1/orders", author)
		if len(list.Items) != 1 || list.Items[0].Review == nil || list.Items[0].Review.HiddenAt == nil {
			t.Fatalf("the author's order: %+v", list.Items[0].Review)
		}
	})

	t.Run("only an admin, and only a review that exists", func(t *testing.T) {
		path := "/v1/admin/reviews/" + ids[0].String() + "/hide"
		for name, token := range map[string]string{"the store": m.vendor, "a customer": m.customer} {
			if res := a.call(http.MethodPost, path, token, nil); res.status != http.StatusForbidden {
				t.Errorf("%s hiding a review: %d", name, res.status)
			}
		}
		if res := a.call(http.MethodPost, path, "", nil); res.status != http.StatusUnauthorized {
			t.Errorf("signed out: %d", res.status)
		}
		for _, id := range []string{uuid.NewString(), "not-an-id"} {
			res := a.call(http.MethodPost, "/v1/admin/reviews/"+id+"/hide", a.adminToken(), nil)
			wantCode(t, res, http.StatusNotFound, "not_found")
		}
	})

	t.Run("a store that is not on MAACH has no reviews to read", func(t *testing.T) {
		_, res := a.publicReviews("no-such-shop", "")
		wantCode(t, res, http.StatusNotFound, "not_found")
		pending := a.registerStore(a.signIn(dbtest.RandomPhone(t), "vendor"), "Pending Fish")
		_, res = a.publicReviews(pending.Slug, "")
		wantCode(t, res, http.StatusNotFound, "not_found")
	})
}

// A review with photographs makes the API fetch, decode and write out each
// one before it knows whether the review will stand. A submission built to
// be refused at the last photograph costs all that and can be sent again, so
// how often one person may send any is limited, whatever becomes of them.
func TestPhotographSubmissionsAreLimitedWhetherOrNotTheySucceed(t *testing.T) {
	m := newMarket(t)
	a := m.a
	order := m.orderIn("delivered")
	real := a.uploaded(m.customer, order.ID, photograph(t, 200, 200))
	// Under the order's own prefix, so it passes for a key that was handed
	// out, and never uploaded.
	missing := strings.Replace(real, real[strings.LastIndex(real, "/")+1:], uuid.NewString()+".jpg", 1)
	wasted := map[string]any{"rating": 4, "photos": []string{real, missing}}

	for i := 1; i <= 20; i++ {
		if _, res := a.review(m.customer, order.ID, wasted); res.status != http.StatusUnprocessableEntity {
			t.Fatalf("submission %d: %d %s, want it refused for the photograph that is not there", i, res.status, res.raw)
		}
	}
	_, res := a.review(m.customer, order.ID, wasted)
	if res.status != http.StatusTooManyRequests || res.header.Get("Retry-After") == "" {
		t.Fatalf("submission 21: %d %s (Retry-After %q), want 429 and when to come back", res.status, res.raw, res.header.Get("Retry-After"))
	}

	t.Run("a report of a problem counts against the same allowance", func(t *testing.T) {
		picture := photograph(t, 200, 200)
		upload, res := a.issueUploadFor(m.customer, order.ID, len(picture))
		if res.status != http.StatusCreated {
			t.Fatalf("upload url for a report: %d %s", res.status, res.raw)
		}
		if status := put(t, upload.UploadURL, orders.PhotoContentType, picture); status != http.StatusOK {
			t.Fatalf("upload: %d", status)
		}
		_, res = a.report(m.customer, order.ID, map[string]any{"kind": "not_fresh", "note": "The gills were brown.", "photos": []string{upload.Key}})
		if res.status != http.StatusTooManyRequests {
			t.Fatalf("a report with a photograph, over the limit: %d %s", res.status, res.raw)
		}
	})

	t.Run("a review without photographs is not held up by it", func(t *testing.T) {
		if _, res := a.review(m.customer, order.ID, map[string]any{"rating": 4}); res.status != http.StatusCreated && res.status != http.StatusOK {
			t.Fatalf("a plain review after the limit: %d %s", res.status, res.raw)
		}
	})

	t.Run("and another customer is not affected", func(t *testing.T) {
		m.newcomer()
		theirs := m.orderIn("delivered")
		photo := a.uploaded(m.customer, theirs.ID, photograph(t, 200, 200))
		if _, res := a.review(m.customer, theirs.ID, map[string]any{"rating": 5, "photos": []string{photo}}); res.status != http.StatusCreated && res.status != http.StatusOK {
			t.Fatalf("another customer's review with a photograph: %d %s", res.status, res.raw)
		}
	})
}
