package main

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"maach/services/api/internal/catalog"
	"maach/services/api/internal/platform/dbtest"
	"maach/services/api/internal/platform/httpx"
)

// fishSlugs calls GET /v1/fish with the given query string and returns the
// slugs in the order the API gave them.
func (a *app) fishSlugs(query string) []string {
	a.t.Helper()
	res := a.call(http.MethodGet, "/v1/fish?"+query, "", nil)
	if res.status != http.StatusOK {
		a.t.Fatalf("GET /v1/fish?%s: %d %s", query, res.status, res.raw)
	}
	var page httpx.Page[catalog.FishResponse]
	res.into(a.t, &page)
	slugs := make([]string, len(page.Items))
	for i, f := range page.Items {
		slugs[i] = f.Slug
	}
	return slugs
}

func TestCutTypesAreListedInDisplayOrder(t *testing.T) {
	a := newApp(t)
	res := a.call(http.MethodGet, "/v1/cut-types", "", nil)
	if res.status != http.StatusOK {
		t.Fatalf("status %d: %s", res.status, res.raw)
	}
	var body struct {
		Items []catalog.CutTypeResponse `json:"items"`
	}
	res.into(t, &body)

	var codes []string
	for _, c := range body.Items {
		codes = append(codes, c.Code)
		if c.Names["en"] == "" || c.Names["bn"] == "" {
			t.Errorf("cut %s is missing a name: %v", c.Code, c.Names)
		}
	}
	// The request validators accept exactly these codes; a cut added by
	// migration without updating catalog.CutCodesOneOf fails here.
	want := []string{"whole", "cleaned", "bengali_cut", "curry_cut", "steaks", "fillet"}
	if !slices.Equal(codes, want) {
		t.Fatalf("codes = %v, want %v", codes, want)
	}
	slices.Sort(codes)
	known := strings.Fields(catalog.CutCodesOneOf)
	slices.Sort(known)
	if !slices.Equal(codes, known) {
		t.Fatalf("seeded cuts %v differ from catalog.CutCodesOneOf %v", codes, known)
	}
	if got := res.header.Get("Cache-Control"); got != "public, max-age=300" {
		t.Errorf("Cache-Control = %q", got)
	}
}

func TestFishCatalogueIsPublicAlphabeticalAndPaged(t *testing.T) {
	a := newApp(t)

	// No token: the catalogue is browsable signed out.
	var all []string
	cursor := ""
	for pages := 0; ; pages++ {
		if pages > 10 {
			t.Fatal("pagination does not terminate")
		}
		res := a.call(http.MethodGet, "/v1/fish?limit=20&cursor="+cursor, "", nil)
		if res.status != http.StatusOK {
			t.Fatalf("page %d: %d %s", pages, res.status, res.raw)
		}
		if got := res.header.Get("Cache-Control"); got != "public, max-age=60" {
			t.Errorf("Cache-Control = %q", got)
		}
		var page httpx.Page[catalog.FishResponse]
		res.into(t, &page)
		for _, f := range page.Items {
			all = append(all, f.Slug)
			if f.Names["en"] == "" || f.Names["bn"] == "" {
				t.Errorf("%s is missing a name: %v", f.Slug, f.Names)
			}
		}
		if page.NextCursor == nil {
			break
		}
		if len(page.Items) != 20 {
			t.Fatalf("a page with a next_cursor has %d items, want a full page", len(page.Items))
		}
		cursor = *page.NextCursor
	}

	if len(all) != 45 {
		t.Errorf("catalogue has %d fish, want the 45 seeded", len(all))
	}
	if !slices.IsSorted(all) {
		t.Errorf("catalogue is not in slug order: %v", all)
	}
	if deduped := slices.Compact(slices.Clone(all)); len(deduped) != len(all) {
		t.Errorf("a fish appeared on two pages: %v", all)
	}
	for _, staple := range []string{"rohu", "katla", "ilish", "pabda", "tangra", "bhetki", "pomfret", "tiger-prawn", "golda-chingri", "crab"} {
		if !slices.Contains(all, staple) {
			t.Errorf("seed is missing %s", staple)
		}
	}

	t.Run("category filter", func(t *testing.T) {
		crabs := a.fishSlugs("category=crab")
		if !slices.Equal(crabs, []string{"crab", "sea-crab"}) {
			t.Errorf("crabs = %v", crabs)
		}
	})

	t.Run("bad parameters", func(t *testing.T) {
		for query, code := range map[string]string{
			"limit=0":         "invalid_page",
			"limit=101":       "invalid_page",
			"cursor=!!!":      "invalid_page",
			"cursor=e30":      "invalid_page",
			"category=mammal": "invalid_category",
			"q=r":             "query_too_short",
			"q=%20%20":        "query_too_short",
		} {
			res := a.call(http.MethodGet, "/v1/fish?"+query, "", nil)
			if res.status != http.StatusBadRequest || res.errorBody(t).Code != code {
				t.Errorf("?%s: %d %s, want 400 %s", query, res.status, res.raw, code)
			}
		}
	})
}

// Search has to work the way people actually type fish names in Kolkata:
// Bengali script, the English trade name, loose transliteration and typos.
func TestFishSearch(t *testing.T) {
	a := newApp(t)

	first := map[string]string{
		"ilish":      "ilish",
		"ILISH":      "ilish",
		"hilsa":      "ilish", // alias
		"ilsh":       "ilish", // dropped letter
		"elish":      "ilish", // alias spelling
		"ইলিশ":       "ilish",
		"রুই":        "rohu",
		"rui":        "rohu",
		"pomfrt":     "pomfret",
		"hilsha":     "ilish",  // 0.57 against "hilsa": just above the similarity floor
		"tangda":     "tangra", // also one letter from "bangda", an alias of mackerel
		"barramundi": "bhetki",
		"bombay duk": "lote",
		"tiger":      "tiger-prawn",
		"rohu":       "rohu", // not charapona, whose alias is "baby rohu"
		"koi":        "koi",
		"chin":       "chingri-shutki", // a prefix of a name, alphabetical among equals
		"কাঁকড়া":    "crab",
		"  rohu  ":   "rohu",

		// A word that only says it is a fish is not searched for.
		"rui mach":   "rohu",
		"koi fish":   "koi", // "fish" alone used to find surmai ("seer fish") and topse ("mango fish")
		"aar mach":   "aar",
		"ইলিশ মাছ":   "ilish",
		"Rohu Fish":  "rohu",
		"seer fish":  "surmai", // still found by the rest of its alias
		"tuna fish":  "tuna",
		"machli koi": "koi",

		// Spellings too far from the name to be caught as typos; each is an alias.
		"pomplet":      "pomfret",
		"paplet":       "pomfret",
		"pamplet":      "pomfret", //nolint:misspell // a spelling people type; as near to parshe's "pashe" as to "pamphlet", so the alias decides
		"पापलेट":       "pomfret",
		"इलिश":         "ilish",
		"rahu":         "rohu",
		"pafda":        "pabda",
		"magoor":       "magur",
		"bowal":        "boal",
		"chetol":       "chitol",
		"pashe":        "parshe",
		"kekda":        "crab",
		"makrel":       "mackerel",
		"bangra":       "mackerel", // one letter from tangra as well; the alias decides
		"toona":        "tuna",
		"tiger shrimp": "tiger-prawn",
		"small prawn":  "kucho-chingri",
	}
	for query, want := range first {
		got := a.fishSlugs("q=" + url.QueryEscape(query))
		if len(got) == 0 || got[0] != want {
			t.Errorf("q=%q: first result %v, want %s", query, got, want)
		}
	}

	t.Run("a shared word finds the whole family", func(t *testing.T) {
		got := a.fishSlugs("q=chingri")
		for _, want := range []string{"golda-chingri", "chapra-chingri", "harina-chingri", "kucho-chingri", "tiger-prawn", "chingri-shutki"} {
			if !slices.Contains(got, want) {
				t.Errorf("q=chingri is missing %s: %v", want, got)
			}
		}
		if slices.Contains(got, "rohu") || slices.Contains(got, "crab") {
			t.Errorf("q=chingri returned unrelated fish: %v", got)
		}
		// The Hindi-influenced spelling finds the same family.
		if misspelt := a.fishSlugs("q=chingdi"); !slices.Contains(misspelt, "golda-chingri") || !slices.Contains(misspelt, "tiger-prawn") {
			t.Errorf("q=chingdi = %v", misspelt)
		}
	})

	t.Run("nonsense and near misses find nothing", func(t *testing.T) {
		// "macher" ("of fish", as in macher jhol) is the closest false friend
		// in the catalogue: 0.43 against mackerel, just below the floor.
		for _, query := range []string{"xyzzy", "qqqq", "12345", "macher"} {
			if got := a.fishSlugs("q=" + query); len(got) != 0 {
				t.Errorf("q=%s returned %v", query, got)
			}
		}
	})

	t.Run("wildcards are literal", func(t *testing.T) {
		for _, query := range []string{"%25%25", "__", `%5C%25`} {
			if got := a.fishSlugs("q=" + query); len(got) != 0 {
				t.Errorf("q=%s matched %d fish, want none", query, len(got))
			}
		}
	})

	t.Run("search respects limit and category and is not paged", func(t *testing.T) {
		res := a.call(http.MethodGet, "/v1/fish?q=chingri&limit=2", "", nil)
		var page httpx.Page[catalog.FishResponse]
		res.into(t, &page)
		if len(page.Items) != 2 || page.NextCursor != nil {
			t.Errorf("limit=2: %d items, next_cursor %v", len(page.Items), page.NextCursor)
		}
		if got := a.fishSlugs("q=chingri&category=dried"); !slices.Equal(got, []string{"chingri-shutki"}) {
			t.Errorf("dried chingri = %v", got)
		}
	})
}

func TestAdminManagesTheCatalogue(t *testing.T) {
	a := newApp(t)
	admin := a.adminToken()

	res := a.call(http.MethodPost, "/v1/admin/fish", admin, map[string]any{
		"names":    map[string]string{"en": "  Lyata  ", "bn": "ল্যাটা"},
		"aliases":  []string{"Latha", "latha", " Spotted  Snakehead "},
		"category": "freshwater",
	})
	if res.status != http.StatusCreated {
		t.Fatalf("create: %d %s", res.status, res.raw)
	}
	var created catalog.AdminFishResponse
	res.into(t, &created)
	// No habitat was given, so it gets the usual one for a freshwater fish.
	if created.Slug != "lyata" || created.Names["en"] != "Lyata" || !created.IsActive || created.Habitat != "pond" {
		t.Fatalf("created = %+v", created)
	}
	if !slices.Equal(created.Aliases, []string{"latha", "spotted snakehead"}) {
		t.Errorf("aliases = %v, want them lower-cased, tidied and de-duplicated", created.Aliases)
	}
	if got := a.fishSlugs("q=snakehead"); !slices.Contains(got, "lyata") {
		t.Errorf("a new fish is not searchable by its alias: %v", got)
	}

	path := fmt.Sprintf("/v1/admin/fish/%s", created.ID)

	t.Run("a fish's habitat can be given and changed", func(t *testing.T) {
		res := a.call(http.MethodPost, "/v1/admin/fish", admin, map[string]any{
			"names": map[string]string{"en": "Ayre"}, "category": "freshwater", "habitat": "river",
		})
		var ayre catalog.AdminFishResponse
		res.into(t, &ayre)
		if res.status != http.StatusCreated || ayre.Habitat != "river" {
			t.Fatalf("create with a habitat: %d %+v", res.status, ayre)
		}
		res = a.call(http.MethodPatch, fmt.Sprintf("/v1/admin/fish/%s", ayre.ID), admin, map[string]any{"habitat": "estuary"})
		res.into(t, &ayre)
		if res.status != http.StatusOK || ayre.Habitat != "estuary" || ayre.Category != "freshwater" {
			t.Fatalf("patch habitat: %d %+v", res.status, ayre)
		}
		res = a.call(http.MethodPatch, fmt.Sprintf("/v1/admin/fish/%s", ayre.ID), admin, map[string]any{"habitat": "lake"})
		if res.status != http.StatusUnprocessableEntity {
			t.Errorf("a habitat that is not one: %d %s", res.status, res.raw)
		}
	})

	t.Run("every seeded fish has a habitat that suits its category", func(t *testing.T) {
		rows, err := a.pool.Query(context.Background(), `SELECT slug, category, habitat FROM fish WHERE slug NOT IN ('lyata', 'ayre')`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		count := 0
		for rows.Next() {
			var slug, category, habitat string
			if err := rows.Scan(&slug, &category, &habitat); err != nil {
				t.Fatal(err)
			}
			count++
			// A sea fish is from the sea or the estuaries; nothing from the sea is a pond or river fish.
			if category == "sea" && habitat != "sea" && habitat != "estuary" {
				t.Errorf("%s is a sea fish from the %s", slug, habitat)
			}
		}
		for slug, want := range map[string]string{"rohu": "pond", "ilish": "river", "bhetki": "estuary", "pomfret": "sea", "tiger-prawn": "estuary", "golda-chingri": "pond"} {
			var got string
			if err := a.pool.QueryRow(context.Background(), `SELECT habitat FROM fish WHERE slug = $1`, slug).Scan(&got); err != nil || got != want {
				t.Errorf("%s: habitat %q (%v), want %q", slug, got, err, want)
			}
		}
		if count < 40 {
			t.Errorf("only %d seeded fish were checked", count)
		}
	})

	t.Run("partial update keeps what was not sent", func(t *testing.T) {
		res := a.call(http.MethodPatch, path, admin, map[string]any{"category": "sea"})
		var got catalog.AdminFishResponse
		res.into(t, &got)
		if res.status != http.StatusOK || got.Category != "sea" || got.Names["bn"] != "ল্যাটা" || len(got.Aliases) != 2 {
			t.Fatalf("patch category: %d %+v", res.status, got)
		}

		res = a.call(http.MethodPatch, path, admin, map[string]any{"aliases": []string{}})
		res.into(t, &got)
		if res.status != http.StatusOK || len(got.Aliases) != 0 || got.Category != "sea" {
			t.Fatalf("clear aliases: %d %+v", res.status, got)
		}
		if got := a.fishSlugs("q=snakehead"); slices.Contains(got, "lyata") {
			t.Errorf("a removed alias still matches: %v", got)
		}

		res = a.call(http.MethodPatch, path, admin, map[string]any{"names": map[string]string{"en": "Lata"}})
		res.into(t, &got)
		if res.status != http.StatusOK || got.Names["en"] != "Lata" || got.Slug != "lyata" {
			t.Fatalf("rename: %d %+v (the slug must not move)", res.status, got)
		}
	})

	t.Run("retiring a fish hides it from the public catalogue only", func(t *testing.T) {
		res := a.call(http.MethodPatch, path, admin, map[string]any{"is_active": false})
		if res.status != http.StatusOK {
			t.Fatalf("retire: %d %s", res.status, res.raw)
		}
		if got := a.fishSlugs("q=lata"); slices.Contains(got, "lyata") {
			t.Errorf("a retired fish is still in public search: %v", got)
		}
		if got := a.fishSlugs("category=sea&limit=100"); slices.Contains(got, "lyata") {
			t.Errorf("a retired fish is still in the public listing: %v", got)
		}
		res = a.call(http.MethodGet, "/v1/admin/fish?q=lata", admin, nil)
		var page httpx.Page[catalog.AdminFishResponse]
		res.into(t, &page)
		if res.status != http.StatusOK || len(page.Items) == 0 || page.Items[0].Slug != "lyata" || page.Items[0].IsActive {
			t.Fatalf("admin search: %d %+v", res.status, page.Items)
		}
	})

	t.Run("rejections", func(t *testing.T) {
		cases := []struct {
			name   string
			body   map[string]any
			status int
			code   string
			field  string
		}{
			{"slug in use", map[string]any{"names": map[string]string{"en": "Rohu"}, "category": "freshwater"}, 409, "slug_taken", ""},
			{"explicit slug in use", map[string]any{"slug": "ilish", "names": map[string]string{"en": "Other"}, "category": "sea"}, 409, "slug_taken", ""},
			{"malformed slug", map[string]any{"slug": "Not A Slug", "names": map[string]string{"en": "X fish"}, "category": "sea"}, 422, "validation_failed", "slug"},
			{"no english name", map[string]any{"names": map[string]string{"bn": "মাছ"}, "category": "sea"}, 422, "validation_failed", "names"},
			{"unsupported locale", map[string]any{"names": map[string]string{"en": "Fish", "ta": "மீன்"}, "category": "sea"}, 422, "validation_failed", "names"},
			{"name with nothing to make a slug from", map[string]any{"names": map[string]string{"en": "মাছ"}, "category": "sea"}, 422, "validation_failed", "slug"},
			{"unknown category", map[string]any{"names": map[string]string{"en": "Whale"}, "category": "mammal"}, 422, "validation_failed", "category"},
			{"missing names", map[string]any{"category": "sea"}, 422, "validation_failed", "names"},
		}
		for _, tt := range cases {
			res := a.call(http.MethodPost, "/v1/admin/fish", admin, tt.body)
			if res.status != tt.status {
				t.Errorf("%s: status %d, want %d: %s", tt.name, res.status, tt.status, res.raw)
				continue
			}
			detail := res.errorBody(t)
			if detail.Code != tt.code || (tt.field != "" && detail.Fields[tt.field] == "") {
				t.Errorf("%s: %+v, want code %s field %q", tt.name, detail, tt.code, tt.field)
			}
		}

		many := make([]string, 21)
		for i := range many {
			many[i] = fmt.Sprintf("alias %d", i)
		}
		res := a.call(http.MethodPost, "/v1/admin/fish", admin, map[string]any{
			"names": map[string]string{"en": "Many Names"}, "category": "sea", "aliases": many,
		})
		if res.status != http.StatusUnprocessableEntity || res.errorBody(t).Fields["aliases"] == "" {
			t.Errorf("21 aliases: %d %s", res.status, res.raw)
		}

		if res := a.call(http.MethodPatch, "/v1/admin/fish/not-an-id", admin, map[string]any{"is_active": false}); res.status != http.StatusNotFound {
			t.Errorf("patch with a malformed id: %d", res.status)
		}
		if res := a.call(http.MethodPatch, "/v1/admin/fish/7f2c1a52-0d7c-4d0e-9a53-2f0c5d1b7e11", admin, map[string]any{"is_active": false}); res.status != http.StatusNotFound {
			t.Errorf("patch of an unknown fish: %d", res.status)
		}
	})

	t.Run("only admins may edit", func(t *testing.T) {
		vendor := a.signIn(dbtest.RandomPhone(t), "vendor")
		customer := a.signIn(dbtest.RandomPhone(t), "customer")
		body := map[string]any{"names": map[string]string{"en": "Sneaky"}, "category": "sea"}
		for name, token := range map[string]string{"vendor": vendor, "customer": customer} {
			if res := a.call(http.MethodPost, "/v1/admin/fish", token, body); res.status != http.StatusForbidden {
				t.Errorf("%s create: %d", name, res.status)
			}
			if res := a.call(http.MethodPatch, path, token, map[string]any{"is_active": true}); res.status != http.StatusForbidden {
				t.Errorf("%s patch: %d", name, res.status)
			}
			if res := a.call(http.MethodGet, "/v1/admin/fish", token, nil); res.status != http.StatusForbidden {
				t.Errorf("%s admin list: %d", name, res.status)
			}
		}
		if res := a.call(http.MethodPost, "/v1/admin/fish", "", body); res.status != http.StatusUnauthorized {
			t.Errorf("anonymous create: %d", res.status)
		}
	})
}

// A customer using the app in Hindi reads the catalogue in Hindi and finds
// fish by typing, or saying, their Hindi names.
func TestTheCatalogueSpeaksHindi(t *testing.T) {
	a := newApp(t)

	res := a.call(http.MethodGet, "/v1/fish?limit=100", "", nil)
	var page httpx.Page[catalog.FishResponse]
	res.into(t, &page)
	if len(page.Items) < 40 {
		t.Fatalf("only %d fish in the catalogue", len(page.Items))
	}
	for _, f := range page.Items {
		if f.Names["hi"] == "" || f.Names["bn"] == "" || f.Names["en"] == "" {
			t.Errorf("%s is missing a name: %v", f.Slug, f.Names)
		}
	}

	res = a.call(http.MethodGet, "/v1/cut-types", "", nil)
	var cuts struct {
		Items []struct {
			Code  string            `json:"code"`
			Names map[string]string `json:"names"`
		} `json:"items"`
	}
	res.into(t, &cuts)
	for _, c := range cuts.Items {
		if c.Names["hi"] == "" {
			t.Errorf("cut %s has no Hindi name: %v", c.Code, c.Names)
		}
	}

	for query, want := range map[string]string{
		"हिल्सा":       "ilish",
		"रोहू":         "rohu",
		"बांगड़ा":      "mackerel",
		"गोल्डा झींगा": "golda-chingri",
		"केकड़ा":       "crab",
	} {
		if got := a.fishSlugs("q=" + url.QueryEscape(query)); len(got) == 0 || got[0] != want {
			t.Errorf("searching %q found %v, want %s first", query, got, want)
		}
	}

	t.Run("a store may name its own fish in Hindi too", func(t *testing.T) {
		token, _ := a.approvedStore("Hindi Fish")
		item := a.addItem(token, with(a.listing("ilish"), map[string]any{
			"names_override": map[string]string{"en": "Padma Ilish", "bn": "পদ্মার ইলিশ", "hi": "पद्मा हिल्सा"},
		}))
		if item.NamesOverride["hi"] != "पद्मा हिल्सा" {
			t.Fatalf("names_override = %v", item.NamesOverride)
		}
		_, res := a.patchItem(token, item.ID, map[string]any{"names_override": map[string]string{"en": "Padma Ilish", "ta": "இலிஷ்"}})
		if res.status != http.StatusUnprocessableEntity || res.errorBody(t).Fields["names_override"] == "" {
			t.Fatalf("a Tamil name: %d %s, want 422", res.status, res.raw)
		}
	})
}
