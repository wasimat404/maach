package main

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"maach/services/api/internal/addresses"
	"maach/services/api/internal/platform/dbtest"
	"maach/services/api/internal/platform/httpx"
)

// home is a valid address body at Gariahat. Tests copy and change it.
func home() map[string]any {
	return map[string]any{
		"label": "Home", "line1": "12 Hindustan Park", "city": "Kolkata", "pincode": "700029",
		"lat": 22.5177, "lng": 88.3653,
	}
}

func with(base map[string]any, changes map[string]any) map[string]any {
	for k, v := range changes {
		base[k] = v
	}
	return base
}

func (a *app) customer() string {
	a.t.Helper()
	return a.signIn(dbtest.RandomPhone(a.t), "customer")
}

func (a *app) addAddress(token string, body map[string]any) addresses.Response {
	a.t.Helper()
	res := a.call(http.MethodPost, "/v1/me/addresses", token, body)
	if res.status != http.StatusCreated {
		a.t.Fatalf("add address: %d %s", res.status, res.raw)
	}
	var created addresses.Response
	res.into(a.t, &created)
	return created
}

func (a *app) addressBook(token string) []addresses.Response {
	a.t.Helper()
	res := a.call(http.MethodGet, "/v1/me/addresses", token, nil)
	if res.status != http.StatusOK {
		a.t.Fatalf("list addresses: %d %s", res.status, res.raw)
	}
	var page httpx.Page[addresses.Response]
	res.into(a.t, &page)
	if page.NextCursor != nil {
		a.t.Fatalf("an address book is one page, got next_cursor %q", *page.NextCursor)
	}
	return page.Items
}

// defaults returns the labels of the addresses flagged as default.
func defaults(book []addresses.Response) []string {
	var labels []string
	for _, a := range book {
		if a.IsDefault {
			labels = append(labels, a.Label)
		}
	}
	return labels
}

func labels(book []addresses.Response) string {
	names := make([]string, 0, len(book))
	for _, a := range book {
		names = append(names, a.Label)
	}
	return strings.Join(names, ",")
}

func TestAddressBook(t *testing.T) {
	a := newApp(t)
	token := a.customer()

	if book := a.addressBook(token); len(book) != 0 {
		t.Fatalf("a new account has %d addresses", len(book))
	}

	first := a.addAddress(token, with(home(), map[string]any{
		"label": "  Home  ", "line1": " 12 Hindustan Park ", "line2": "  ", "landmark": " Opposite the tram depot ",
	}))
	if first.Label != "Home" || first.Line1 != "12 Hindustan Park" || first.Line2 != nil ||
		first.Landmark == nil || *first.Landmark != "Opposite the tram depot" {
		t.Fatalf("text was not tidied: %+v", first)
	}
	if first.Location.Lat != 22.5177 || first.Location.Lng != 88.3653 || first.Pincode != "700029" || first.City != "Kolkata" {
		t.Fatalf("address not stored as sent: %+v", first)
	}
	if !first.IsDefault {
		t.Fatal("the first address must become the default without being asked")
	}

	// A second address does not take the default unless it asks to.
	work := a.addAddress(token, with(home(), map[string]any{"label": "Work", "lat": 22.5760, "lng": 88.4337}))
	if work.IsDefault {
		t.Fatal("a second address took the default without asking")
	}
	parents := a.addAddress(token, with(home(), map[string]any{"label": "Parents", "is_default": true}))
	if !parents.IsDefault {
		t.Fatal("is_default on create was ignored")
	}

	book := a.addressBook(token)
	if got := labels(book); got != "Parents,Work,Home" {
		t.Fatalf("order = %s, want the default first and then newest first", got)
	}
	if got := defaults(book); len(got) != 1 || got[0] != "Parents" {
		t.Fatalf("defaults = %v, want only Parents", got)
	}
}

func TestAddressValidation(t *testing.T) {
	a := newApp(t)
	token := a.customer()

	tests := []struct {
		name   string
		change map[string]any
		field  string
	}{
		{"blank label", map[string]any{"label": "   "}, "label"},
		{"long label", map[string]any{"label": strings.Repeat("x", 31)}, "label"},
		{"blank line1", map[string]any{"line1": " "}, "line1"},
		{"long line2", map[string]any{"line2": strings.Repeat("x", 121)}, "line2"},
		{"blank city", map[string]any{"city": ""}, "city"},
		{"five-digit pincode", map[string]any{"pincode": "70002"}, "pincode"},
		{"pincode starting with zero", map[string]any{"pincode": "070029"}, "pincode"},
		{"latitude off the globe", map[string]any{"lat": 91}, "lat"},
		{"longitude off the globe", map[string]any{"lng": 181}, "lng"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := a.call(http.MethodPost, "/v1/me/addresses", token, with(home(), tt.change))
			if res.status != http.StatusUnprocessableEntity || res.errorBody(t).Fields[tt.field] == "" {
				t.Fatalf("got %d %s, want 422 with a message for %s", res.status, res.raw, tt.field)
			}
		})
	}

	t.Run("missing coordinates", func(t *testing.T) {
		body := home()
		delete(body, "lat")
		res := a.call(http.MethodPost, "/v1/me/addresses", token, body)
		if res.status != http.StatusUnprocessableEntity || res.errorBody(t).Fields["lat"] == "" {
			t.Fatalf("got %d %s", res.status, res.raw)
		}
	})

	t.Run("an address in Delhi is outside the service area", func(t *testing.T) {
		res := a.call(http.MethodPost, "/v1/me/addresses", token, with(home(), map[string]any{"lat": 28.6139, "lng": 77.2090}))
		if res.status != http.StatusUnprocessableEntity || res.errorBody(t).Code != "outside_service_area" {
			t.Fatalf("got %d %s, want 422 outside_service_area", res.status, res.raw)
		}
	})

	if book := a.addressBook(token); len(book) != 0 {
		t.Fatalf("invalid requests saved %d addresses", len(book))
	}
}

func TestUpdateAddress(t *testing.T) {
	a := newApp(t)
	token := a.customer()
	homeAddr := a.addAddress(token, with(home(), map[string]any{"line2": "Flat 3B", "landmark": "Near the park"}))
	work := a.addAddress(token, with(home(), map[string]any{"label": "Work"}))

	patch := func(id uuid.UUID, body map[string]any) (addresses.Response, result) {
		t.Helper()
		res := a.call(http.MethodPatch, "/v1/me/addresses/"+id.String(), token, body)
		var got addresses.Response
		if res.status == http.StatusOK {
			res.into(t, &got)
		}
		return got, res
	}

	t.Run("only the fields sent change", func(t *testing.T) {
		got, res := patch(homeAddr.ID, map[string]any{"label": " Flat ", "pincode": "700019"})
		if res.status != http.StatusOK {
			t.Fatalf("patch: %d %s", res.status, res.raw)
		}
		if got.Label != "Flat" || got.Pincode != "700019" {
			t.Fatalf("sent fields not applied: %+v", got)
		}
		if got.Line1 != homeAddr.Line1 || got.Line2 == nil || *got.Line2 != "Flat 3B" ||
			got.Landmark == nil || got.Location != homeAddr.Location || !got.IsDefault {
			t.Fatalf("fields that were not sent changed: %+v", got)
		}
	})

	t.Run("null clears an optional line, and so does blank text", func(t *testing.T) {
		got, res := patch(homeAddr.ID, map[string]any{"line2": nil, "landmark": "  "})
		if res.status != http.StatusOK || got.Line2 != nil || got.Landmark != nil {
			t.Fatalf("got %d %+v, want line2 and landmark cleared", res.status, got)
		}
	})

	t.Run("the pin moves as a pair", func(t *testing.T) {
		if _, res := patch(homeAddr.ID, map[string]any{"lat": 22.58}); res.status != http.StatusUnprocessableEntity || res.errorBody(t).Fields["lat"] == "" {
			t.Fatalf("lat alone: %d %s", res.status, res.raw)
		}
		if _, res := patch(homeAddr.ID, map[string]any{"lng": 88.40}); res.status != http.StatusUnprocessableEntity {
			t.Fatalf("lng alone: %d %s", res.status, res.raw)
		}
		got, res := patch(homeAddr.ID, map[string]any{"lat": 22.5760, "lng": 88.4337})
		if res.status != http.StatusOK || got.Location.Lat != 22.5760 || got.Location.Lng != 88.4337 {
			t.Fatalf("move: %d %+v", res.status, got)
		}
		if _, res := patch(homeAddr.ID, map[string]any{"lat": 28.6139, "lng": 77.2090}); res.errorBody(t).Code != "outside_service_area" {
			t.Fatalf("move to Delhi: %d %s", res.status, res.raw)
		}
	})

	t.Run("required text cannot be blanked", func(t *testing.T) {
		for _, field := range []string{"label", "line1", "city"} {
			if _, res := patch(homeAddr.ID, map[string]any{field: "  "}); res.status != http.StatusUnprocessableEntity || res.errorBody(t).Fields[field] == "" {
				t.Fatalf("blank %s: %d %s", field, res.status, res.raw)
			}
		}
	})

	t.Run("the default moves, it is never switched off", func(t *testing.T) {
		_, res := patch(homeAddr.ID, map[string]any{"is_default": false, "label": "Changed"})
		if res.status != http.StatusUnprocessableEntity || res.errorBody(t).Fields["is_default"] == "" {
			t.Fatalf("turning the default off: %d %s", res.status, res.raw)
		}
		// The refused request must not have applied its other field either.
		if book := a.addressBook(token); book[0].Label != "Flat" || !book[0].IsDefault {
			t.Fatalf("a refused change was partly applied: %+v", book[0])
		}

		// false on an address that is not the default changes nothing and is fine.
		if got, res := patch(work.ID, map[string]any{"is_default": false}); res.status != http.StatusOK || got.IsDefault {
			t.Fatalf("no-op false: %d %+v", res.status, got)
		}

		got, res := patch(work.ID, map[string]any{"is_default": true})
		if res.status != http.StatusOK || !got.IsDefault {
			t.Fatalf("make work the default: %d %+v", res.status, got)
		}
		if got := defaults(a.addressBook(token)); len(got) != 1 || got[0] != "Work" {
			t.Fatalf("defaults = %v, want only Work", got)
		}
	})

	t.Run("an unknown address is a 404 and leaves the default alone", func(t *testing.T) {
		if _, res := patch(uuid.New(), map[string]any{"is_default": true}); res.status != http.StatusNotFound {
			t.Fatalf("unknown id: %d %s", res.status, res.raw)
		}
		res := a.call(http.MethodPatch, "/v1/me/addresses/not-a-uuid", token, map[string]any{"label": "x"})
		if res.status != http.StatusNotFound {
			t.Fatalf("malformed id: %d %s", res.status, res.raw)
		}
		if got := defaults(a.addressBook(token)); len(got) != 1 || got[0] != "Work" {
			t.Fatalf("a failed request moved the default: %v", got)
		}
	})
}

func TestRemoveAddress(t *testing.T) {
	a := newApp(t)
	token := a.customer()
	oldest := a.addAddress(token, with(home(), map[string]any{"label": "Oldest"}))
	middle := a.addAddress(token, with(home(), map[string]any{"label": "Middle"}))
	newest := a.addAddress(token, with(home(), map[string]any{"label": "Newest"}))

	remove := func(id uuid.UUID) int {
		t.Helper()
		return a.call(http.MethodDelete, "/v1/me/addresses/"+id.String(), token, nil).status
	}

	// Removing an address that is not the default leaves the default where it is.
	if status := remove(middle.ID); status != http.StatusNoContent {
		t.Fatalf("remove: %d", status)
	}
	if book := a.addressBook(token); labels(book) != "Oldest,Newest" || !book[0].IsDefault {
		t.Fatalf("after removing Middle: %s, default %v", labels(book), defaults(book))
	}
	if status := remove(middle.ID); status != http.StatusNotFound {
		t.Fatalf("removing it twice: %d, want 404", status)
	}

	// Removing the default hands it to the newest address that is left.
	if status := remove(oldest.ID); status != http.StatusNoContent {
		t.Fatalf("remove the default: %d", status)
	}
	book := a.addressBook(token)
	if len(book) != 1 || book[0].ID != newest.ID || !book[0].IsDefault {
		t.Fatalf("after removing the default: %+v", book)
	}

	// The row is kept for the orders that will point at it.
	var deleted int
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := a.pool.QueryRow(ctx, `SELECT count(*) FROM addresses WHERE id = ANY($1) AND deleted_at IS NOT NULL AND NOT is_default`,
		[]uuid.UUID{oldest.ID, middle.ID}).Scan(&deleted); err != nil || deleted != 2 {
		t.Fatalf("soft-deleted rows = %d (%v), want 2", deleted, err)
	}

	if status := remove(newest.ID); status != http.StatusNoContent {
		t.Fatalf("remove the last address: %d", status)
	}
	if book := a.addressBook(token); len(book) != 0 {
		t.Fatalf("book after removing everything: %+v", book)
	}
	// And the account can start again.
	if again := a.addAddress(token, home()); !again.IsDefault {
		t.Fatal("the first address after emptying the book must be the default")
	}
}

func TestAddressLimit(t *testing.T) {
	a := newApp(t)
	token := a.customer()
	var last addresses.Response
	for range addresses.MaxPerUser {
		last = a.addAddress(token, home())
	}
	res := a.call(http.MethodPost, "/v1/me/addresses", token, home())
	if res.status != http.StatusConflict || res.errorBody(t).Code != "address_limit_reached" {
		t.Fatalf("eleventh address: %d %s", res.status, res.raw)
	}
	// Removed addresses do not count against the limit.
	if status := a.call(http.MethodDelete, "/v1/me/addresses/"+last.ID.String(), token, nil).status; status != http.StatusNoContent {
		t.Fatalf("remove: %d", status)
	}
	a.addAddress(token, home())
}

func TestAddressesArePrivate(t *testing.T) {
	a := newApp(t)
	owner, other := a.customer(), a.customer()
	mine := a.addAddress(owner, home())
	theirs := a.addAddress(other, with(home(), map[string]any{"label": "Theirs"}))

	if res := a.call(http.MethodGet, "/v1/me/addresses", "", nil); res.status != http.StatusUnauthorized {
		t.Fatalf("signed out: %d", res.status)
	}
	if book := a.addressBook(other); len(book) != 1 || book[0].ID != theirs.ID {
		t.Fatalf("another account's book: %+v", book)
	}
	path := "/v1/me/addresses/" + mine.ID.String()
	if res := a.call(http.MethodPatch, path, other, map[string]any{"label": "Stolen", "is_default": true}); res.status != http.StatusNotFound {
		t.Fatalf("patching someone else's address: %d %s", res.status, res.raw)
	}
	if res := a.call(http.MethodDelete, path, other, nil); res.status != http.StatusNotFound {
		t.Fatalf("deleting someone else's address: %d", res.status)
	}
	if book := a.addressBook(owner); len(book) != 1 || book[0].Label != "Home" || !book[0].IsDefault {
		t.Fatalf("the owner's address was changed: %+v", book)
	}
	// The failed attempt must not have cost the attacker's own book its default.
	if got := defaults(a.addressBook(other)); len(got) != 1 {
		t.Fatalf("other account's defaults = %v", got)
	}

	// A seller keeps addresses too: they buy fish like anyone else.
	vendor := a.signIn(dbtest.RandomPhone(t), "vendor")
	if got := a.addAddress(vendor, home()); !got.IsDefault {
		t.Fatal("a vendor account could not save an address")
	}
}

// Twenty requests race to add addresses to an account with room for ten, half
// of them asking to be the default. The cap must hold and exactly one default
// must come out of it.
func TestConcurrentAddressChanges(t *testing.T) {
	a := newApp(t)
	token := a.customer()

	const attempts = 2 * addresses.MaxPerUser
	statuses := make([]int, attempts)
	var wg sync.WaitGroup
	for i := range attempts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			statuses[i] = a.call(http.MethodPost, "/v1/me/addresses", token, with(home(), map[string]any{"is_default": i%2 == 0})).status
		}()
	}
	wg.Wait()

	var created, refused int
	for _, status := range statuses {
		switch status {
		case http.StatusCreated:
			created++
		case http.StatusConflict:
			refused++
		default:
			t.Errorf("unexpected status %d", status)
		}
	}
	if created != addresses.MaxPerUser || refused != attempts-addresses.MaxPerUser {
		t.Fatalf("created %d, refused %d; want %d and %d", created, refused, addresses.MaxPerUser, attempts-addresses.MaxPerUser)
	}
	book := a.addressBook(token)
	if len(book) != addresses.MaxPerUser || len(defaults(book)) != 1 {
		t.Fatalf("%d addresses with %d defaults", len(book), len(defaults(book)))
	}
}
