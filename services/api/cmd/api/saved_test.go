package main

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"maach/services/api/internal/saved"
)

func (a *app) saved(token string) saved.Response {
	a.t.Helper()
	res := a.call(http.MethodGet, "/v1/me/saved", token, nil)
	if res.status != http.StatusOK {
		a.t.Fatalf("saved: %d %s", res.status, res.raw)
	}
	var lists saved.Response
	res.into(a.t, &lists)
	return lists
}

func savedFish(lists saved.Response) string {
	slugs := make([]string, len(lists.Fish))
	for i, f := range lists.Fish {
		slugs[i] = f.Slug
	}
	return strings.Join(slugs, " ")
}

func savedShops(lists saved.Response) string {
	names := make([]string, len(lists.Shops))
	for i, s := range lists.Shops {
		names[i] = s.Name
	}
	return strings.Join(names, ", ")
}

func TestAWishListOfFish(t *testing.T) {
	a := newApp(t)
	me := a.customer()
	path := func(slug string) string { return "/v1/me/saved/fish/" + a.fishID(slug).String() }

	if lists := a.saved(me); len(lists.Fish) != 0 || len(lists.Shops) != 0 || lists.Fish == nil || lists.Shops == nil {
		t.Fatalf("a new account's lists = %+v, want two empty lists", lists)
	}

	for _, slug := range []string{"ilish", "pabda", "golda-chingri"} {
		if res := a.call(http.MethodPut, path(slug), me, nil); res.status != http.StatusNoContent {
			t.Fatalf("save %s: %d %s", slug, res.status, res.raw)
		}
	}
	lists := a.saved(me)
	if got := savedFish(lists); got != "golda-chingri pabda ilish" {
		t.Fatalf("saved fish = %q, want the newest first", got)
	}
	if first := lists.Fish[0]; first.Names["bn"] == "" || first.Category != "prawn" || first.Habitat == "" {
		t.Errorf("a saved fish is the catalogue's entry, whole: %+v", first)
	}

	t.Run("saving again changes nothing, and neither does its place in the list", func(t *testing.T) {
		if res := a.call(http.MethodPut, path("ilish"), me, nil); res.status != http.StatusNoContent {
			t.Fatalf("save again: %d %s", res.status, res.raw)
		}
		if got := savedFish(a.saved(me)); got != "golda-chingri pabda ilish" {
			t.Fatalf("saved fish = %q", got)
		}
	})

	t.Run("removing, and removing what is not there", func(t *testing.T) {
		for range 2 {
			if res := a.call(http.MethodDelete, path("pabda"), me, nil); res.status != http.StatusNoContent {
				t.Fatalf("unsave: %d %s", res.status, res.raw)
			}
		}
		if got := savedFish(a.saved(me)); got != "golda-chingri ilish" {
			t.Fatalf("saved fish = %q", got)
		}
	})

	t.Run("a list is its owner's alone", func(t *testing.T) {
		someoneElse := a.customer()
		if lists := a.saved(someoneElse); len(lists.Fish) != 0 {
			t.Fatalf("another account sees %q", savedFish(lists))
		}
		// Nothing in the address says whose list it is, so there is no one
		// else's list to reach for: their delete is of their own, empty one.
		if res := a.call(http.MethodDelete, path("ilish"), someoneElse, nil); res.status != http.StatusNoContent {
			t.Fatalf("their unsave: %d", res.status)
		}
		if got := savedFish(a.saved(me)); got != "golda-chingri ilish" {
			t.Fatalf("my list after someone else's delete = %q", got)
		}
	})

	t.Run("what cannot be saved", func(t *testing.T) {
		for name, target := range map[string]string{
			"a fish that does not exist": "/v1/me/saved/fish/" + uuid.NewString(),
			"an id that is not one":      "/v1/me/saved/fish/ilish",
		} {
			wantCode(t, a.call(http.MethodPut, target, me, nil), http.StatusNotFound, "not_found")
			if res := a.call(http.MethodDelete, target, me, nil); name == "an id that is not one" && res.status != http.StatusNotFound {
				t.Errorf("%s: delete answered %d", name, res.status)
			}
		}
		if res := a.call(http.MethodPut, path("rohu"), "", nil); res.status != http.StatusUnauthorized {
			t.Errorf("without a token: %d", res.status)
		}
		if res := a.call(http.MethodGet, "/v1/me/saved", "", nil); res.status != http.StatusUnauthorized {
			t.Errorf("reading without a token: %d", res.status)
		}
	})

	t.Run("a fish the catalogue retires leaves the list, and returns with it", func(t *testing.T) {
		retire := func(active bool) {
			t.Helper()
			if _, err := a.pool.Exec(context.Background(), `UPDATE fish SET is_active = $1 WHERE slug = 'ilish'`, active); err != nil {
				t.Fatal(err)
			}
		}
		retire(false)
		if got := savedFish(a.saved(me)); got != "golda-chingri" {
			t.Fatalf("with ilish retired: %q", got)
		}
		wantCode(t, a.call(http.MethodPut, path("ilish"), a.customer(), nil), http.StatusNotFound, "not_found")
		retire(true)
		if got := savedFish(a.saved(me)); got != "golda-chingri ilish" {
			t.Fatalf("with ilish back: %q", got)
		}
	})
}

func TestFavouriteShops(t *testing.T) {
	a := newApp(t)
	a.now = tuesdayMorning
	me := a.customer()
	_, gariahatShop := a.openShop("Gariahat Fish Centre", gariahat, 5000)
	_, lake := a.openShop("Lake Market", north(800), 5000)
	path := func(id uuid.UUID) string { return "/v1/me/saved/shops/" + id.String() }

	for _, shop := range []uuid.UUID{gariahatShop.ID, lake.ID, lake.ID} {
		if res := a.call(http.MethodPut, path(shop), me, nil); res.status != http.StatusNoContent {
			t.Fatalf("save: %d %s", res.status, res.raw)
		}
	}
	lists := a.saved(me)
	if got := savedShops(lists); got != "Lake Market, Gariahat Fish Centre" {
		t.Fatalf("favourites = %q, want the newest first, each once", got)
	}
	if first := lists.Shops[0]; first.Slug != "lake-market" || first.RatingCount != 0 || first.RatingAvg != nil {
		t.Errorf("a favourite = %+v", first)
	}
	// What a customer may know of a shop, and no more.
	if raw := string(a.call(http.MethodGet, "/v1/me/saved", me, nil).raw); strings.Contains(raw, "phone") || strings.Contains(raw, "owner") {
		t.Errorf("the list carries more than a shop's public face: %s", raw)
	}

	t.Run("only an approved shop can be a favourite", func(t *testing.T) {
		owner := a.signIn("+919830011223", "vendor")
		pending := a.registerStore(owner, "Not Yet Open")
		wantCode(t, a.call(http.MethodPut, path(pending.ID), me, nil), http.StatusNotFound, "not_found")
		wantCode(t, a.call(http.MethodPut, path(uuid.New()), me, nil), http.StatusNotFound, "not_found")
	})

	t.Run("a shop that is suspended leaves the list without being forgotten", func(t *testing.T) {
		admin := a.adminToken()
		act := func(action string) {
			t.Helper()
			res := a.call(http.MethodPost, fmt.Sprintf("/v1/admin/vendors/%s/%s", lake.ID, action), admin, nil)
			if res.status != http.StatusOK {
				t.Fatalf("%s: %d %s", action, res.status, res.raw)
			}
		}
		act("suspend")
		if got := savedShops(a.saved(me)); got != "Gariahat Fish Centre" {
			t.Fatalf("with Lake Market suspended: %q", got)
		}
		act("approve")
		if got := savedShops(a.saved(me)); got != "Lake Market, Gariahat Fish Centre" {
			t.Fatalf("with Lake Market back: %q", got)
		}
	})

	t.Run("removing", func(t *testing.T) {
		if res := a.call(http.MethodDelete, path(lake.ID), me, nil); res.status != http.StatusNoContent {
			t.Fatalf("unsave: %d", res.status)
		}
		if got := savedShops(a.saved(me)); got != "Gariahat Fish Centre" {
			t.Fatalf("favourites = %q", got)
		}
	})
}

// The list has a size. Requests sent together must not each find room for
// one more.
func TestASavedListHoldsOnlySoMany(t *testing.T) {
	a := newApp(t)
	me := a.customer()
	ctx := context.Background()

	// The catalogue is smaller than the limit, so it is filled out with fish
	// made for the purpose.
	if _, err := a.pool.Exec(ctx, `
		INSERT INTO fish (slug, names, category, habitat)
		SELECT 'extra-' || n, jsonb_build_object('en', 'Extra ' || n), 'sea', 'sea'
		  FROM generate_series(1, $1) AS n`, saved.MaxPerKind+10); err != nil {
		t.Fatal(err)
	}
	var ids []uuid.UUID
	rows, err := a.pool.Query(ctx, `SELECT id FROM fish WHERE slug LIKE 'extra-%' ORDER BY slug`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}

	put := func(id uuid.UUID) result { return a.call(http.MethodPut, "/v1/me/saved/fish/"+id.String(), me, nil) }
	for _, id := range ids[:saved.MaxPerKind-1] {
		if res := put(id); res.status != http.StatusNoContent {
			t.Fatalf("save: %d %s", res.status, res.raw)
		}
	}

	// One place left, ten requests for it at once.
	statuses := make([]int, 10)
	var wg sync.WaitGroup
	for i, id := range ids[saved.MaxPerKind-1 : saved.MaxPerKind+9] {
		wg.Add(1)
		go func() {
			defer wg.Done()
			statuses[i] = put(id).status
		}()
	}
	wg.Wait()
	taken := 0
	for _, status := range statuses {
		switch status {
		case http.StatusNoContent:
			taken++
		case http.StatusConflict:
		default:
			t.Errorf("unexpected status %d", status)
		}
	}
	if taken != 1 || a.count(`SELECT count(*) FROM saved_fish`) != saved.MaxPerKind {
		t.Fatalf("%d of ten took the last place; the list holds %d", taken, a.count(`SELECT count(*) FROM saved_fish`))
	}

	wantCode(t, put(ids[saved.MaxPerKind+9]), http.StatusConflict, "saved_limit_reached")

	t.Run("saving again what is already there still succeeds on a full list", func(t *testing.T) {
		if res := put(ids[0]); res.status != http.StatusNoContent {
			t.Fatalf("got %d %s", res.status, res.raw)
		}
	})

	t.Run("removing one makes room", func(t *testing.T) {
		if res := a.call(http.MethodDelete, "/v1/me/saved/fish/"+ids[0].String(), me, nil); res.status != http.StatusNoContent {
			t.Fatalf("unsave: %d", res.status)
		}
		if res := put(ids[saved.MaxPerKind+9]); res.status != http.StatusNoContent {
			t.Fatalf("after making room: %d %s", res.status, res.raw)
		}
	})
}
