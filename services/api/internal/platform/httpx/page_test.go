package httpx_test

import (
	"errors"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"maach/services/api/internal/platform/httpx"
)

func TestPageLimit(t *testing.T) {
	cases := map[string]int{"": httpx.DefaultPageLimit, "limit=1": 1, "limit=100": 100}
	for query, want := range cases {
		got, err := httpx.PageLimit(httptest.NewRequest("GET", "/?"+query, nil))
		if err != nil || got != want {
			t.Errorf("?%s: got (%d, %v), want %d", query, got, err, want)
		}
	}
	for _, query := range []string{"limit=0", "limit=101", "limit=-5", "limit=ten", "limit=1.5"} {
		if _, err := httpx.PageLimit(httptest.NewRequest("GET", "/?"+query, nil)); !errors.Is(err, httpx.ErrBadPageParams) {
			t.Errorf("?%s: err = %v, want ErrBadPageParams", query, err)
		}
	}
}

func TestCursorRoundTrip(t *testing.T) {
	want := httpx.Cursor{CreatedAt: time.Date(2026, 12, 15, 6, 30, 0, 123456000, time.UTC), ID: uuid.New()}
	r := httptest.NewRequest("GET", "/?limit=5&cursor="+want.Encode(), nil)
	limit, got, err := httpx.PageParams(r)
	if err != nil || limit != 5 || got == nil {
		t.Fatalf("PageParams = (%d, %v, %v)", limit, got, err)
	}
	if !got.CreatedAt.Equal(want.CreatedAt) || got.ID != want.ID {
		t.Fatalf("cursor = %+v, want %+v", got, want)
	}

	// Lists with another ordering carry their own position type.
	type bySlug struct {
		Slug string `json:"s"`
	}
	var pos bySlug
	if err := httpx.DecodeCursor(httpx.EncodeCursor(bySlug{Slug: "ilish"}), &pos); err != nil || pos.Slug != "ilish" {
		t.Fatalf("custom position = (%+v, %v)", pos, err)
	}
}

func TestPageParamsRejectsForeignCursors(t *testing.T) {
	// Not base64, base64 of non-JSON, and a well-formed cursor with no position.
	for _, cursor := range []string{"!!!", "bm90LWpzb24", "e30"} {
		_, _, err := httpx.PageParams(httptest.NewRequest("GET", "/?cursor="+cursor, nil))
		if !errors.Is(err, httpx.ErrBadPageParams) {
			t.Errorf("cursor %q: err = %v, want ErrBadPageParams", cursor, err)
		}
	}
}
