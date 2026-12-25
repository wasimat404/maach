package db_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	checkViolation    = "23514"
	uniqueViolation   = "23505"
	notNullViolation  = "23502"
	fkViolation       = "23503"
	restrictViolation = "23001"
)

func wantPgError(t *testing.T, err error, code, what string) {
	t.Helper()
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		t.Fatalf("%s: got err %v, want Postgres error %s", what, err, code)
	}
	if pgErr.Code != code {
		t.Fatalf("%s: got Postgres error %s (%s), want %s", what, pgErr.Code, pgErr.Message, code)
	}
}

func insertUser(ctx context.Context, t *testing.T, pool *pgxpool.Pool, phone, role string) string {
	t.Helper()
	var id string
	if err := pool.QueryRow(ctx,
		`INSERT INTO users (phone, role) VALUES ($1, $2) RETURNING id`, phone, role).Scan(&id); err != nil {
		t.Fatalf("insert user %s: %v", phone, err)
	}
	return id
}

func TestUsersConstraints(t *testing.T) {
	ctx := testContext(t)
	pool := openMigrated(t)

	id := insertUser(ctx, t, pool, "+919830012345", "customer")

	t.Run("defaults", func(t *testing.T) {
		var role, status, locale string
		if err := pool.QueryRow(ctx,
			`INSERT INTO users (phone) VALUES ('+919830099999') RETURNING role, status, locale`).
			Scan(&role, &status, &locale); err != nil {
			t.Fatalf("insert: %v", err)
		}
		if role != "customer" || status != "active" || locale != "en" {
			t.Fatalf("defaults = (%s, %s, %s), want (customer, active, en)", role, status, locale)
		}
	})

	t.Run("phone must be an Indian E.164 mobile", func(t *testing.T) {
		for _, phone := range []string{"9830012345", "+9198300123", "+915830012345", "+14155550100", "+91 9830012345"} {
			_, err := pool.Exec(ctx, `INSERT INTO users (phone) VALUES ($1)`, phone)
			wantPgError(t, err, checkViolation, "phone "+phone)
		}
	})

	t.Run("phone, email and google_sub are unique", func(t *testing.T) {
		_, err := pool.Exec(ctx, `INSERT INTO users (phone) VALUES ('+919830012345')`)
		wantPgError(t, err, uniqueViolation, "duplicate phone")

		if _, err := pool.Exec(ctx,
			`INSERT INTO users (google_sub, email) VALUES ('sub-1', 'a@example.com')`); err != nil {
			t.Fatalf("insert google user: %v", err)
		}
		_, err = pool.Exec(ctx, `INSERT INTO users (google_sub, email) VALUES ('sub-1', 'b@example.com')`)
		wantPgError(t, err, uniqueViolation, "duplicate google_sub")
		_, err = pool.Exec(ctx, `INSERT INTO users (google_sub, email) VALUES ('sub-2', 'a@example.com')`)
		wantPgError(t, err, uniqueViolation, "duplicate email")
	})

	t.Run("email is stored lowercase", func(t *testing.T) {
		_, err := pool.Exec(ctx, `INSERT INTO users (google_sub, email) VALUES ('sub-3', 'Mixed@Example.com')`)
		wantPgError(t, err, checkViolation, "mixed-case email")
	})

	t.Run("a user needs a phone or a google identity", func(t *testing.T) {
		_, err := pool.Exec(ctx, `INSERT INTO users (name) VALUES ('nobody')`)
		wantPgError(t, err, checkViolation, "no identity")
	})

	t.Run("role and status are closed sets", func(t *testing.T) {
		_, err := pool.Exec(ctx, `INSERT INTO users (phone, role) VALUES ('+919830011111', 'superuser')`)
		wantPgError(t, err, checkViolation, "bad role")
		_, err = pool.Exec(ctx, `INSERT INTO users (phone, status) VALUES ('+919830011112', 'banned')`)
		wantPgError(t, err, checkViolation, "bad status")
	})

	t.Run("updated_at advances on update and created_at does not", func(t *testing.T) {
		var created1, updated1, created2, updated2 time.Time
		if err := pool.QueryRow(ctx, `SELECT created_at, updated_at FROM users WHERE id = $1`, id).
			Scan(&created1, &updated1); err != nil {
			t.Fatalf("select: %v", err)
		}
		if err := pool.QueryRow(ctx,
			`UPDATE users SET name = 'Anita' WHERE id = $1 RETURNING created_at, updated_at`, id).
			Scan(&created2, &updated2); err != nil {
			t.Fatalf("update: %v", err)
		}
		if !created2.Equal(created1) {
			t.Errorf("created_at changed: %v -> %v", created1, created2)
		}
		if !updated2.After(updated1) {
			t.Errorf("updated_at did not advance: %v -> %v", updated1, updated2)
		}
	})
}

func TestSessionsConstraints(t *testing.T) {
	ctx := testContext(t)
	pool := openMigrated(t)
	userID := insertUser(ctx, t, pool, "+919830012345", "customer")

	if _, err := pool.Exec(ctx,
		`INSERT INTO sessions (user_id, refresh_token_hash, ip, expires_at)
		 VALUES ($1, 'hash-1', '203.0.113.9', now() + interval '30 days')`, userID); err != nil {
		t.Fatalf("insert session: %v", err)
	}

	_, err := pool.Exec(ctx,
		`INSERT INTO sessions (user_id, refresh_token_hash, expires_at)
		 VALUES ($1, 'hash-1', now() + interval '30 days')`, userID)
	wantPgError(t, err, uniqueViolation, "duplicate refresh token hash")

	_, err = pool.Exec(ctx,
		`INSERT INTO sessions (user_id, refresh_token_hash, expires_at)
		 VALUES (gen_random_uuid(), 'hash-2', now() + interval '30 days')`)
	wantPgError(t, err, fkViolation, "session for unknown user")

	if _, err := pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID); err != nil {
		t.Fatalf("delete user: %v", err)
	}
	var remaining int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM sessions`).Scan(&remaining); err != nil {
		t.Fatalf("count sessions: %v", err)
	}
	if remaining != 0 {
		t.Fatalf("sessions left after deleting the user: %d", remaining)
	}
}

const insertAddress = `
INSERT INTO addresses (user_id, label, line1, city, pincode, location, is_default)
VALUES ($1, 'Home', '12 Lake Road', 'Kolkata', $2, ST_SetSRID(ST_MakePoint($3, $4), 4326)::geography, $5)
RETURNING id`

func TestAddressesConstraints(t *testing.T) {
	ctx := testContext(t)
	pool := openMigrated(t)
	userID := insertUser(ctx, t, pool, "+919830012345", "customer")

	var firstDefault string
	if err := pool.QueryRow(ctx, insertAddress, userID, "700029", 88.3639, 22.5126, true).Scan(&firstDefault); err != nil {
		t.Fatalf("insert default address: %v", err)
	}

	t.Run("pincode is six digits and does not start with zero", func(t *testing.T) {
		for _, pin := range []string{"70002", "7000291", "070002", "70002A"} {
			_, err := pool.Exec(ctx, insertAddress, userID, pin, 88.36, 22.51, false)
			wantPgError(t, err, checkViolation, "pincode "+pin)
		}
	})

	t.Run("location is required", func(t *testing.T) {
		_, err := pool.Exec(ctx,
			`INSERT INTO addresses (user_id, label, line1, city, pincode) VALUES ($1, 'Work', 'x', 'Kolkata', '700001')`, userID)
		wantPgError(t, err, "23502", "null location")
	})

	t.Run("one live default per user", func(t *testing.T) {
		_, err := pool.Exec(ctx, insertAddress, userID, "700019", 88.3653, 22.5354, true)
		wantPgError(t, err, uniqueViolation, "second default")

		if _, err := pool.Exec(ctx, insertAddress, userID, "700019", 88.3653, 22.5354, false); err != nil {
			t.Fatalf("non-default address should be allowed: %v", err)
		}

		// Soft-deleting the default frees the slot.
		if _, err := pool.Exec(ctx, `UPDATE addresses SET deleted_at = now() WHERE id = $1`, firstDefault); err != nil {
			t.Fatalf("soft delete: %v", err)
		}
		if _, err := pool.Exec(ctx, insertAddress, userID, "700019", 88.3653, 22.5354, true); err != nil {
			t.Fatalf("new default after soft delete should be allowed: %v", err)
		}
	})
}

const insertVendor = `
INSERT INTO vendors (owner_user_id, name, slug, phone, line1, city, pincode, location, delivery_radius_m)
VALUES ($1, 'Gariahat Fish Stall', $2, '+919830055555', 'Gariahat Market', 'Kolkata', '700019',
        ST_SetSRID(ST_MakePoint(88.3653, 22.5177), 4326)::geography, $3)
RETURNING id`

func TestVendorsConstraints(t *testing.T) {
	ctx := testContext(t)
	pool := openMigrated(t)
	ownerID := insertUser(ctx, t, pool, "+919830012345", "vendor")

	var vendorID string
	if err := pool.QueryRow(ctx, insertVendor, ownerID, "gariahat-fish-stall", 5000).Scan(&vendorID); err != nil {
		t.Fatalf("insert vendor: %v", err)
	}

	t.Run("defaults match the handoff", func(t *testing.T) {
		var (
			status                              string
			accepting, vacation, cod            bool
			radius, minOrder, fee, bps, ratings int
			freeAbove                           *int
			ratingAvg                           *float64
		)
		if err := pool.QueryRow(ctx, `
			SELECT status, accepting_orders, vacation_mode, cod_enabled, delivery_radius_m,
			       min_order_paise, delivery_fee_paise, commission_bps, rating_count,
			       free_delivery_above_paise, rating_avg::float8
			  FROM vendors WHERE id = $1`, vendorID).
			Scan(&status, &accepting, &vacation, &cod, &radius, &minOrder, &fee, &bps, &ratings, &freeAbove, &ratingAvg); err != nil {
			t.Fatalf("select: %v", err)
		}
		if status != "draft" || accepting || vacation || !cod {
			t.Errorf("status/flags = (%s, accepting=%v, vacation=%v, cod=%v), want (draft, false, false, true)", status, accepting, vacation, cod)
		}
		if radius != 5000 || minOrder != 0 || fee != 0 || bps != 1000 || ratings != 0 {
			t.Errorf("numbers = (radius=%d, min=%d, fee=%d, bps=%d, ratings=%d), want (5000, 0, 0, 1000, 0)", radius, minOrder, fee, bps, ratings)
		}
		if freeAbove != nil || ratingAvg != nil {
			t.Errorf("free_delivery_above_paise and rating_avg should start NULL")
		}
	})

	t.Run("one store per owner", func(t *testing.T) {
		_, err := pool.Exec(ctx, insertVendor, ownerID, "second-stall", 5000)
		wantPgError(t, err, uniqueViolation, "second vendor for the same owner")
	})

	other := insertUser(ctx, t, pool, "+919830012346", "vendor")

	t.Run("slug is unique and url-safe", func(t *testing.T) {
		_, err := pool.Exec(ctx, insertVendor, other, "gariahat-fish-stall", 5000)
		wantPgError(t, err, uniqueViolation, "duplicate slug")
		for _, slug := range []string{"Gariahat", "has space", "trailing-", "-leading", "double--dash", ""} {
			_, err := pool.Exec(ctx, insertVendor, other, slug, 5000)
			wantPgError(t, err, checkViolation, "slug "+slug)
		}
	})

	t.Run("delivery radius is bounded", func(t *testing.T) {
		for _, radius := range []int{0, -1, 50001} {
			_, err := pool.Exec(ctx, insertVendor, other, "bounded-radius", radius)
			wantPgError(t, err, checkViolation, "radius")
		}
	})

	t.Run("status, money and commission are constrained", func(t *testing.T) {
		for _, set := range []string{
			`status = 'live'`,
			`min_order_paise = -1`,
			`delivery_fee_paise = -1`,
			`free_delivery_above_paise = -1`,
			`commission_bps = 10001`,
			`commission_bps = -1`,
			`rating_avg = 5.5`,
			`rating_count = -1`,
		} {
			_, err := pool.Exec(ctx, `UPDATE vendors SET `+set+` WHERE id = $1`, vendorID)
			wantPgError(t, err, checkViolation, set)
		}
	})

	t.Run("an owner with a store cannot be deleted", func(t *testing.T) {
		_, err := pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, ownerID)
		wantPgError(t, err, fkViolation, "delete owner")
	})

	// The core eligibility rule from handoff section 1, exercised on the real
	// schema: an address is covered when it lies within the vendor's own radius.
	t.Run("delivery circle covers near addresses only", func(t *testing.T) {
		customer := insertUser(ctx, t, pool, "+919830012347", "customer")
		var near, far string
		// Ballygunge Phari, about 1.4 km from the stall.
		if err := pool.QueryRow(ctx, insertAddress, customer, "700019", 88.3653, 22.5300, false).Scan(&near); err != nil {
			t.Fatalf("insert near address: %v", err)
		}
		// Salt Lake Sector V, about 9 km away.
		if err := pool.QueryRow(ctx, insertAddress, customer, "700091", 88.4337, 22.5760, false).Scan(&far); err != nil {
			t.Fatalf("insert far address: %v", err)
		}

		covered := func(addressID string) bool {
			var ok bool
			if err := pool.QueryRow(ctx, `
				SELECT ST_DWithin(v.location, a.location, v.delivery_radius_m)
				  FROM vendors v, addresses a
				 WHERE v.id = $1 AND a.id = $2`, vendorID, addressID).Scan(&ok); err != nil {
				t.Fatalf("coverage query: %v", err)
			}
			return ok
		}
		if !covered(near) {
			t.Error("address 1.4 km away should be inside a 5 km delivery circle")
		}
		if covered(far) {
			t.Error("address 9 km away should be outside a 5 km delivery circle")
		}
	})
}

func TestVendorDocumentsConstraints(t *testing.T) {
	t.Parallel()
	pool := openMigrated(t)
	ctx := context.Background()
	owner := insertUser(ctx, t, pool, "+919830000041", "vendor")
	admin := insertUser(ctx, t, pool, "+919830000042", "admin")

	var vendorID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO vendors (owner_user_id, name, slug, phone, line1, city, pincode, location)
		VALUES ($1, 'Doc Fish', 'doc-fish', '+919830000041', 'Stall 1', 'Kolkata', '700019',
		        'SRID=4326;POINT(88.3653 22.5177)')
		RETURNING id`, owner).Scan(&vendorID); err != nil {
		t.Fatal(err)
	}

	insert := func(kind, key, contentType string, size int) error {
		_, err := pool.Exec(ctx, `
			INSERT INTO vendor_documents (vendor_id, kind, s3_key, content_type, size_bytes)
			VALUES ($1, $2, $3, $4, $5)`, vendorID, kind, key, contentType, size)
		return err
	}

	if err := insert("trade_license", "k/1.pdf", "application/pdf", 1000); err != nil {
		t.Fatalf("valid document rejected: %v", err)
	}
	var status string
	if err := pool.QueryRow(ctx, `SELECT status FROM vendor_documents WHERE s3_key = 'k/1.pdf'`).Scan(&status); err != nil || status != "pending" {
		t.Fatalf("default status = %q, %v", status, err)
	}

	wantPgError(t, insert("trade_license", "k/2.pdf", "application/pdf", 1000), "23505", "second document of the same kind")
	wantPgError(t, insert("fssai", "k/1.pdf", "application/pdf", 1000), "23505", "reused object key")
	wantPgError(t, insert("passport", "k/3.pdf", "application/pdf", 1000), "23514", "unknown kind")
	wantPgError(t, insert("gst", "k/4.html", "text/html", 1000), "23514", "unsupported content type")
	wantPgError(t, insert("gst", "k/5.pdf", "application/pdf", 0), "23514", "empty file")
	wantPgError(t, insert("gst", "k/6.pdf", "application/pdf", 10485761), "23514", "file over 10 MiB")
	if err := insert("gst", "k/7.pdf", "application/pdf", 10485760); err != nil {
		t.Fatalf("10 MiB file rejected: %v", err)
	}

	_, err := pool.Exec(ctx, `UPDATE vendor_documents SET status = 'approved' WHERE s3_key = 'k/1.pdf'`)
	wantPgError(t, err, "23514", "reviewed status without a review time")
	_, err = pool.Exec(ctx, `UPDATE vendor_documents SET reviewed_at = now() WHERE s3_key = 'k/1.pdf'`)
	wantPgError(t, err, "23514", "review time on a pending document")
	if _, err := pool.Exec(ctx, `
		UPDATE vendor_documents SET status = 'approved', reviewed_by = $1, reviewed_at = now()
		 WHERE s3_key = 'k/1.pdf'`, admin); err != nil {
		t.Fatalf("recording a review: %v", err)
	}

	_, err = pool.Exec(ctx, `DELETE FROM vendors WHERE id = $1`, vendorID)
	wantPgError(t, err, "23503", "deleting a vendor that has documents")
}

func newVendor(ctx context.Context, t *testing.T, pool *pgxpool.Pool, phone, slug string) string {
	t.Helper()
	owner := insertUser(ctx, t, pool, phone, "vendor")
	var id string
	if err := pool.QueryRow(ctx, `
		INSERT INTO vendors (owner_user_id, name, slug, phone, line1, city, pincode, location)
		VALUES ($1, $2, $2, $3, 'Stall 1', 'Kolkata', '700019', 'SRID=4326;POINT(88.3653 22.5177)')
		RETURNING id`, owner, slug, phone).Scan(&id); err != nil {
		t.Fatalf("insert vendor %s: %v", slug, err)
	}
	return id
}

func TestVendorHoursConstraints(t *testing.T) {
	t.Parallel()
	pool := openMigrated(t)
	ctx := context.Background()
	vendorID := newVendor(ctx, t, pool, "+919830000051", "hours-fish")

	insert := func(weekday int, opens, closes any, closed bool) error {
		_, err := pool.Exec(ctx, `
			INSERT INTO vendor_hours (vendor_id, weekday, opens, closes, closed)
			VALUES ($1, $2, $3::time, $4::time, $5)`, vendorID, weekday, opens, closes, closed)
		return err
	}

	if err := insert(1, "06:00", "13:00", false); err != nil {
		t.Fatalf("an ordinary open day was rejected: %v", err)
	}
	if err := insert(2, nil, nil, true); err != nil {
		t.Fatalf("a closed day without times was rejected: %v", err)
	}
	if err := insert(3, "06:00", "13:00", true); err != nil {
		t.Fatalf("a closed day keeping its times was rejected: %v", err)
	}

	wantPgError(t, insert(1, "15:00", "20:00", false), uniqueViolation, "second interval on the same weekday")
	wantPgError(t, insert(7, "06:00", "13:00", false), checkViolation, "weekday 7")
	wantPgError(t, insert(-1, "06:00", "13:00", false), checkViolation, "weekday -1")
	wantPgError(t, insert(4, nil, nil, false), checkViolation, "open day with no times")
	wantPgError(t, insert(4, "06:00", nil, false), checkViolation, "open day with no closing time")
	wantPgError(t, insert(4, "13:00", "06:00", false), checkViolation, "closing before opening")
	wantPgError(t, insert(4, "06:00", "06:00", false), checkViolation, "zero-length day")
	wantPgError(t, insert(4, "13:00", "06:00", true), checkViolation, "closed day with times the wrong way round")
}

func TestCatalogueConstraints(t *testing.T) {
	t.Parallel()
	pool := openMigrated(t)
	ctx := context.Background()

	insertFrom := func(slug, names, category string, habitat any) error {
		_, err := pool.Exec(ctx, `INSERT INTO fish (slug, names, category, habitat) VALUES ($1, $2::jsonb, $3, $4)`, slug, names, category, habitat)
		return err
	}
	insert := func(slug, names, category string) error { return insertFrom(slug, names, category, "sea") }
	if err := insert("test-fish", `{"en": "Test Fish", "bn": "পরীক্ষা"}`, "sea"); err != nil {
		t.Fatalf("a valid fish was rejected: %v", err)
	}
	wantPgError(t, insert("test-fish", `{"en": "Again"}`, "sea"), uniqueViolation, "duplicate slug")
	wantPgError(t, insert("Bad Slug", `{"en": "X"}`, "sea"), checkViolation, "slug with spaces and capitals")
	wantPgError(t, insert("no-english", `{"bn": "মাছ"}`, "sea"), checkViolation, "names without en")
	wantPgError(t, insert("blank-english", `{"en": "  "}`, "sea"), checkViolation, "blank en name")
	wantPgError(t, insert("array-names", `["Rohu"]`, "sea"), checkViolation, "names that are not an object")
	wantPgError(t, insert("null-names", `null`, "sea"), checkViolation, "JSON null names")
	wantPgError(t, insert("whale", `{"en": "Whale"}`, "mammal"), checkViolation, "unknown category")
	wantPgError(t, insertFrom("lake-fish", `{"en": "Lake Fish"}`, "freshwater", "lake"), checkViolation, "unknown habitat")
	wantPgError(t, insertFrom("nowhere-fish", `{"en": "Nowhere Fish"}`, "freshwater", nil), notNullViolation, "no habitat")

	t.Run("search text follows names and aliases", func(t *testing.T) {
		var text string
		if err := pool.QueryRow(ctx, `
			UPDATE fish SET aliases = '{"Trial Fish", sample}' WHERE slug = 'test-fish' RETURNING search_text`).Scan(&text); err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"test fish", "পরীক্ষা", "trial fish", "sample"} {
			if !strings.Contains(text, want) {
				t.Errorf("search_text %q does not contain %q", text, want)
			}
		}
		if text != strings.ToLower(text) {
			t.Errorf("search_text is not lower case: %q", text)
		}
		_, err := pool.Exec(ctx, `UPDATE fish SET search_text = 'x' WHERE slug = 'test-fish'`)
		wantPgError(t, err, "428C9", "writing the generated column directly")
	})

	t.Run("the seed is complete and well formed", func(t *testing.T) {
		var fish, missingBengali, cuts int
		if err := pool.QueryRow(ctx, `
			SELECT (SELECT count(*) FROM fish WHERE slug <> 'test-fish'),
			       (SELECT count(*) FROM fish WHERE names ->> 'bn' IS NULL AND slug <> 'test-fish'),
			       (SELECT count(*) FROM cut_types)`).Scan(&fish, &missingBengali, &cuts); err != nil {
			t.Fatal(err)
		}
		if fish != 45 || missingBengali != 0 || cuts != 6 {
			t.Errorf("seed: %d fish, %d without a Bengali name, %d cuts; want 45, 0, 6", fish, missingBengali, cuts)
		}
	})

	_, err := pool.Exec(ctx, `INSERT INTO cut_types (code, names, sort) VALUES ('Butterfly Cut', '{"en": "Butterfly"}', 70)`)
	wantPgError(t, err, checkViolation, "cut code that is not snake_case")
}

func TestVendorItemsConstraints(t *testing.T) {
	t.Parallel()
	pool := openMigrated(t)
	ctx := context.Background()
	vendorID := newVendor(ctx, t, pool, "+919830000061", "items-fish")
	otherVendor := newVendor(ctx, t, pool, "+919830000062", "other-items-fish")

	fishID := func(slug string) string {
		var id string
		if err := pool.QueryRow(ctx, `SELECT id FROM fish WHERE slug = $1`, slug).Scan(&id); err != nil {
			t.Fatalf("fish %s: %v", slug, err)
		}
		return id
	}
	rohu, katla, ilish := fishID("rohu"), fishID("katla"), fishID("ilish")

	var itemID, status string
	if err := pool.QueryRow(ctx, `
		INSERT INTO vendor_items (vendor_id, fish_id, price_per_kg_paise) VALUES ($1, $2, 32000)
		RETURNING id, status`, vendorID, rohu).Scan(&itemID, &status); err != nil {
		t.Fatalf("minimal item rejected: %v", err)
	}
	if status != "out_of_stock" {
		t.Errorf("default status = %s, want out_of_stock (no stock, nothing on sale)", status)
	}

	exec := func(sql string, args ...any) error {
		_, err := pool.Exec(ctx, sql, args...)
		return err
	}
	update := func(set string) error {
		return exec(`UPDATE vendor_items SET `+set+` WHERE id = $1`, itemID)
	}

	t.Run("in_stock needs at least one minimum order", func(t *testing.T) {
		wantPgError(t, update(`status = 'in_stock'`), checkViolation, "in_stock with no stock")
		wantPgError(t, update(`status = 'in_stock', stock_grams = 499`), checkViolation, "in_stock one gram short")
		if err := update(`status = 'in_stock', stock_grams = 500`); err != nil {
			t.Fatalf("in_stock with exactly one minimum order rejected: %v", err)
		}
		wantPgError(t, update(`stock_grams = 0`), checkViolation, "draining an in_stock item without changing status")
		wantPgError(t, update(`min_order_grams = 501`), checkViolation, "raising the minimum above the stock")
		if err := update(`stock_grams = 0, status = 'sold_out'`); err != nil {
			t.Fatalf("selling out rejected: %v", err)
		}
	})

	t.Run("value ranges", func(t *testing.T) {
		wantPgError(t, update(`price_per_kg_paise = 0`), checkViolation, "free fish")
		wantPgError(t, update(`stock_grams = -1`), checkViolation, "negative stock")
		wantPgError(t, update(`min_order_grams = 0`), checkViolation, "zero minimum order")
		wantPgError(t, update(`step_grams = 0`), checkViolation, "zero step")
		wantPgError(t, update(`status = 'discontinued'`), checkViolation, "unknown status")
		wantPgError(t, update(`sku = 'has space'`), checkViolation, "sku with a space")
		wantPgError(t, update(`wholesale_price_per_kg_paise = 28000`), checkViolation, "wholesale price without a minimum")
		wantPgError(t, update(`wholesale_min_kg = 10`), checkViolation, "wholesale minimum without a price")
		if err := update(`wholesale_price_per_kg_paise = 28000, wholesale_min_kg = 10`); err != nil {
			t.Fatalf("complete wholesale terms rejected: %v", err)
		}
	})

	t.Run("names_override is absent or a proper name", func(t *testing.T) {
		if err := update(`names_override = NULL`); err != nil {
			t.Fatalf("no override rejected: %v", err)
		}
		if err := update(`names_override = '{"en": "Padma Ilish"}'`); err != nil {
			t.Fatalf("valid override rejected: %v", err)
		}
		wantPgError(t, update(`names_override = '{"bn": "ইলিশ"}'`), checkViolation, "override without en")
		wantPgError(t, update(`names_override = '{}'`), checkViolation, "empty override")
		wantPgError(t, update(`names_override = 'null'`), checkViolation, "JSON null override")
	})

	t.Run("one live listing per fish per store", func(t *testing.T) {
		insert := func(vendor, fish string, sku any) error {
			return exec(`INSERT INTO vendor_items (vendor_id, fish_id, price_per_kg_paise, sku) VALUES ($1, $2, 1000, $3)`, vendor, fish, sku)
		}
		wantPgError(t, insert(vendorID, rohu, nil), uniqueViolation, "second rohu in the same store")
		if err := insert(otherVendor, rohu, "RH-1"); err != nil {
			t.Fatalf("rohu in another store rejected: %v", err)
		}
		if err := insert(vendorID, katla, "RH-1"); err != nil {
			t.Fatalf("the same sku in a different store rejected: %v", err)
		}
		wantPgError(t, insert(vendorID, ilish, "RH-1"), uniqueViolation, "the same sku twice in one store")

		// A removed listing frees both the fish and the sku.
		if err := exec(`UPDATE vendor_items SET deleted_at = now(), status = 'hidden' WHERE vendor_id = $1 AND fish_id = $2`, vendorID, katla); err != nil {
			t.Fatal(err)
		}
		if err := insert(vendorID, katla, "RH-1"); err != nil {
			t.Fatalf("relisting a removed fish with its old sku rejected: %v", err)
		}
	})

	t.Run("cuts", func(t *testing.T) {
		addCut := func(code string, surcharge int) error {
			return exec(`INSERT INTO vendor_item_cuts (vendor_item_id, cut_code, surcharge_per_kg_paise) VALUES ($1, $2, $3)`, itemID, code, surcharge)
		}
		if err := addCut("whole", 0); err != nil {
			t.Fatalf("valid cut rejected: %v", err)
		}
		wantPgError(t, addCut("whole", 500), uniqueViolation, "the same cut twice")
		wantPgError(t, addCut("minced", 0), fkViolation, "a cut that is not in cut_types")
		wantPgError(t, addCut("fillet", -1), checkViolation, "negative surcharge")
		wantPgError(t, exec(`DELETE FROM cut_types WHERE code = 'whole'`), fkViolation, "deleting a cut type in use")
	})

	t.Run("referenced rows cannot be deleted", func(t *testing.T) {
		wantPgError(t, exec(`DELETE FROM fish WHERE id = $1`, rohu), fkViolation, "deleting a listed fish")
		wantPgError(t, exec(`DELETE FROM vendors WHERE id = $1`, vendorID), fkViolation, "deleting a vendor with listings")
	})
}

func TestOrdersConstraints(t *testing.T) {
	t.Parallel()
	pool := openMigrated(t)
	ctx := context.Background()
	vendorID := newVendor(ctx, t, pool, "+919830000071", "orders-fish")
	customer := insertUser(ctx, t, pool, "+919830000072", "customer")
	neighbour := insertUser(ctx, t, pool, "+919830000073", "customer")

	var addressID, itemID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO addresses (user_id, label, line1, city, pincode, location)
		VALUES ($1, 'Home', '12 Hindustan Park', 'Kolkata', '700029', ST_SetSRID(ST_MakePoint(88.3653, 22.5177), 4326))
		RETURNING id`, customer).Scan(&addressID); err != nil {
		t.Fatalf("address: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO vendor_items (vendor_id, fish_id, price_per_kg_paise)
		SELECT $1, id, 32000 FROM fish WHERE slug = 'rohu'
		RETURNING id`, vendorID).Scan(&itemID); err != nil {
		t.Fatalf("item: %v", err)
	}

	// order inserts a Rs 320 cash order with the given overrides, which are
	// "column" => SQL literal.
	order := func(who, key string, overrides map[string]string) (string, error) {
		cols := map[string]string{
			"status": "'placed'", "payment_method": "'cod'", "payment_status": "'cod_due'",
			"subtotal_paise": "32000", "cutting_paise": "0", "delivery_fee_paise": "0", "total_paise": "32000",
			"commission_bps": "1000",
		}
		for k, v := range overrides {
			cols[k] = v
		}
		names, values := "", ""
		for k, v := range cols {
			names += ", " + k
			values += ", " + v
		}
		var id string
		err := pool.QueryRow(ctx, `
			INSERT INTO orders (customer_id, vendor_id, address_id, address_snapshot, delivery_location,
			                    idempotency_key, request_hash`+names+`)
			SELECT $1, $2, a.id, '{"line1": "12 Hindustan Park"}', a.location, $4, sha256('x')`+values+`
			  FROM addresses a WHERE a.id = $3
			RETURNING id`, who, vendorID, addressID, key).Scan(&id)
		return id, err
	}

	first, err := order(customer, "key-00000001", nil)
	if err != nil {
		t.Fatalf("a plain cash order rejected: %v", err)
	}
	var number string
	if err := pool.QueryRow(ctx, `SELECT number FROM orders WHERE id = $1`, first).Scan(&number); err != nil || number != "FC-20001" {
		t.Errorf("first order number = %q (%v), want FC-20001", number, err)
	}

	t.Run("an idempotency key is unique per customer, not across them", func(t *testing.T) {
		_, err := order(customer, "key-00000001", nil)
		wantPgError(t, err, uniqueViolation, "the same customer reusing a key")
		if _, err := order(neighbour, "key-00000001", nil); err != nil {
			t.Errorf("another customer using the same key rejected: %v", err)
		}
		_, err = order(customer, "short", nil)
		wantPgError(t, err, checkViolation, "a seven-character key")
	})

	t.Run("the total is the sum of its parts", func(t *testing.T) {
		_, err := order(customer, "key-00000002", map[string]string{"total_paise": "31999"})
		wantPgError(t, err, checkViolation, "a total one paisa short")
		_, err = order(customer, "key-00000003", map[string]string{"delivery_fee_paise": "3000"})
		wantPgError(t, err, checkViolation, "a fee the total leaves out")
		if _, err := order(customer, "key-00000004", map[string]string{"delivery_fee_paise": "3000", "cutting_paise": "2000", "total_paise": "37000"}); err != nil {
			t.Errorf("fish + cutting + delivery rejected: %v", err)
		}
		_, err = order(customer, "key-00000005", map[string]string{"subtotal_paise": "0", "total_paise": "0"})
		wantPgError(t, err, checkViolation, "an order for nothing")
	})

	t.Run("statuses and methods come from the lists", func(t *testing.T) {
		for column, value := range map[string]string{"status": "'lost'", "payment_method": "'barter'", "payment_status": "'maybe'"} {
			_, err := order(customer, "key-00000006", map[string]string{column: value})
			wantPgError(t, err, checkViolation, column+" = "+value)
		}
	})

	t.Run("the commission rate is a share, and every order has one", func(t *testing.T) {
		for _, rate := range []string{"-1", "10001"} {
			_, err := order(customer, "key-00000007", map[string]string{"commission_bps": rate})
			wantPgError(t, err, checkViolation, "commission_bps = "+rate)
		}
		_, err := order(customer, "key-00000007", map[string]string{"commission_bps": "NULL"})
		wantPgError(t, err, notNullViolation, "an order with no commission rate")
		for i, rate := range []string{"0", "10000"} {
			if _, err := order(customer, fmt.Sprintf("key-0000001%d", i), map[string]string{"commission_bps": rate}); err != nil {
				t.Errorf("a rate of %s rejected: %v", rate, err)
			}
		}
	})

	t.Run("cash is collected once per order, never for more than the bill, and short only with a reason", func(t *testing.T) {
		collect := func(orderID string, columns map[string]string) error {
			cols := map[string]string{
				"due_paise": "32000", "collected_paise": "32000", "commission_paise": "3200",
				"collector_role": "'vendor'", "collected_by": "'" + customer + "'", "note": "NULL", "collected_at": "now()",
			}
			for k, v := range columns {
				cols[k] = v
			}
			names, values := "", ""
			for k, v := range cols {
				names += ", " + k
				values += ", " + v
			}
			_, err := pool.Exec(ctx, `INSERT INTO cash_collections (order_id, vendor_id`+names+`) VALUES ($1, $2`+values+`)`, orderID, vendorID)
			return err
		}
		for what, columns := range map[string]map[string]string{
			"more than the bill":              {"collected_paise": "32001"},
			"short with no reason":            {"collected_paise": "30000", "commission_paise": "3000"},
			"short with an empty reason":      {"collected_paise": "30000", "commission_paise": "3000", "note": "''"},
			"commission above what was taken": {"collected_paise": "100", "commission_paise": "101", "note": "'paid Re 1'"},
			"a negative amount":               {"collected_paise": "-1", "commission_paise": "0", "note": "'x'"},
			"a bill of nothing":               {"due_paise": "0", "collected_paise": "0", "commission_paise": "0"},
			"a collector that is nobody":      {"collector_role": "'customer'"},
			"the system with a person":        {"collector_role": "'system'"},
			"a person with no account":        {"collected_by": "NULL"},
		} {
			wantPgError(t, collect(first, columns), checkViolation, what)
		}
		if err := collect(first, map[string]string{"collected_paise": "30000", "commission_paise": "3000", "note": "'60 g under'"}); err != nil {
			t.Fatalf("a short collection with its reason rejected: %v", err)
		}
		wantPgError(t, collect(first, nil), uniqueViolation, "a second collection for the same order")
		if _, err := pool.Exec(ctx, `UPDATE orders SET payment_status = 'cod_short' WHERE id = $1`, first); err != nil {
			t.Errorf("payment status cod_short rejected: %v", err)
		}
		for _, change := range []string{`UPDATE cash_collections SET collected_paise = 32000`, `DELETE FROM cash_collections`} {
			_, err := pool.Exec(ctx, change)
			wantPgError(t, err, "23001", change)
		}
	})

	exec := func(sql string, args ...any) error {
		_, err := pool.Exec(ctx, sql, args...)
		return err
	}
	line := func(number int, cut string) error {
		return exec(`
			INSERT INTO order_items (order_id, line_number, vendor_item_id, fish_name_snapshot, cut_code, quantity_grams,
			                         price_per_kg_paise, cut_surcharge_per_kg_paise, line_total_paise)
			VALUES ($1, $2, $3, '{"en": "Rohu"}', $4, 1000, 32000, 0, 32000)`, first, number, itemID, cut)
	}

	t.Run("one line per fish per cut, numbered from one", func(t *testing.T) {
		if err := line(1, "whole"); err != nil {
			t.Fatalf("a line rejected: %v", err)
		}
		wantPgError(t, line(2, "whole"), uniqueViolation, "the same fish in the same cut twice")
		wantPgError(t, line(1, "bengali_cut"), uniqueViolation, "two lines with the same number")
		if err := line(2, "bengali_cut"); err != nil {
			t.Errorf("the same fish in another cut rejected: %v", err)
		}
		wantPgError(t, line(3, "butterfly"), fkViolation, "a cut that does not exist")
		wantPgError(t, line(0, "curry_cut"), checkViolation, "line number zero")
		wantPgError(t, line(31, "curry_cut"), checkViolation, "a thirty-first line")
	})

	t.Run("an event by the system has no user, and one by a person has", func(t *testing.T) {
		event := func(role string, user any) error {
			return exec(`INSERT INTO order_events (order_id, from_status, to_status, actor_user_id, actor_role)
			             VALUES ($1, 'placed', 'declined', $2, $3)`, first, user, role)
		}
		if err := event("system", nil); err != nil {
			t.Errorf("a system event rejected: %v", err)
		}
		if err := event("customer", customer); err != nil {
			t.Errorf("a customer event rejected: %v", err)
		}
		wantPgError(t, event("system", customer), checkViolation, "a system event with a user")
		wantPgError(t, event("vendor", nil), checkViolation, "a vendor event with no user")
		wantPgError(t, event("courier", customer), checkViolation, "an unknown role")
	})

	t.Run("history cannot be rewritten", func(t *testing.T) {
		wantPgError(t, exec(`UPDATE order_events SET note = 'never happened' WHERE order_id = $1`, first),
			restrictViolation, "editing an event")
	})

	t.Run("orders and what they point at cannot be deleted from under them", func(t *testing.T) {
		wantPgError(t, exec(`DELETE FROM orders WHERE id = $1`, first), fkViolation, "deleting an order with lines")
		wantPgError(t, exec(`DELETE FROM vendor_items WHERE id = $1`, itemID), fkViolation, "deleting a listing an order holds")
		wantPgError(t, exec(`DELETE FROM addresses WHERE id = $1`, addressID), fkViolation, "deleting an address an order went to")
	})
}

func TestReviewsConstraints(t *testing.T) {
	t.Parallel()
	pool := openMigrated(t)
	ctx := context.Background()
	vendorID := newVendor(ctx, t, pool, "+919830000081", "reviews-fish")
	customer := insertUser(ctx, t, pool, "+919830000082", "customer")

	var orderID string
	if err := pool.QueryRow(ctx, `
		WITH home AS (
			INSERT INTO addresses (user_id, label, line1, city, pincode, location)
			VALUES ($1, 'Home', '12 Hindustan Park', 'Kolkata', '700029', ST_SetSRID(ST_MakePoint(88.3653, 22.5177), 4326))
			RETURNING id, location)
		INSERT INTO orders (customer_id, vendor_id, address_id, address_snapshot, delivery_location, status,
		                    payment_method, payment_status, subtotal_paise, cutting_paise, delivery_fee_paise,
		                    total_paise, commission_bps, idempotency_key, request_hash)
		SELECT $1, $2, home.id, '{"line1": "12 Hindustan Park"}', home.location, 'delivered',
		       'cod', 'paid', 32000, 0, 0, 32000, 1000, 'key-00000001', sha256('x')
		  FROM home
		RETURNING id`, customer, vendorID).Scan(&orderID); err != nil {
		t.Fatalf("order: %v", err)
	}

	review := func(rating int, text any) error {
		_, err := pool.Exec(ctx, `INSERT INTO reviews (order_id, customer_id, vendor_id, rating, text)
		                          VALUES ($1, $2, $3, $4, $5)`, orderID, customer, vendorID, rating, text)
		return err
	}

	wantPgError(t, review(0, nil), checkViolation, "no stars")
	wantPgError(t, review(6, nil), checkViolation, "six stars")
	wantPgError(t, review(5, "   "), checkViolation, "words that are only spaces")
	wantPgError(t, review(5, strings.Repeat("ম", 1001)), checkViolation, "1001 characters")
	if err := review(5, strings.Repeat("ম", 1000)); err != nil {
		t.Fatalf("a five-star review of 1000 characters rejected: %v", err)
	}
	wantPgError(t, review(4, nil), uniqueViolation, "a second review of the same order")

	_, err := pool.Exec(ctx, `DELETE FROM orders WHERE id = $1`, orderID)
	wantPgError(t, err, fkViolation, "deleting a reviewed order")
}

func TestNotificationsConstraints(t *testing.T) {
	t.Parallel()
	pool := openMigrated(t)
	ctx := context.Background()
	user := insertUser(ctx, t, pool, "+919830000091", "customer")

	notify := func(kind, title, body, data string) error {
		_, err := pool.Exec(ctx, `INSERT INTO notifications (user_id, kind, title, body, data) VALUES ($1, $2, $3, $4, $5::jsonb)`,
			user, kind, title, body, data)
		return err
	}
	if err := notify("order_accepted", "Order accepted", "Gariahat Fish Centre has accepted order FC-20491.", `{"order_id": "x"}`); err != nil {
		t.Fatalf("a plain notification rejected: %v", err)
	}
	wantPgError(t, notify("Order Accepted", "t", "b", `{}`), checkViolation, "a kind that is not snake_case")
	wantPgError(t, notify("order_accepted", "  ", "b", `{}`), checkViolation, "a blank title")
	wantPgError(t, notify("order_accepted", strings.Repeat("ক", 101), "b", `{}`), checkViolation, "a 101-character title")
	wantPgError(t, notify("order_accepted", "t", strings.Repeat("ক", 401), `{}`), checkViolation, "a 401-character body")
	wantPgError(t, notify("order_accepted", "t", "b", `[]`), checkViolation, "data that is not an object")

	// A person's notifications go when the person does.
	if _, err := pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, user); err != nil {
		t.Fatalf("delete user: %v", err)
	}
	var left int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM notifications`).Scan(&left); err != nil || left != 0 {
		t.Errorf("%d notifications outlived their owner (%v)", left, err)
	}
}

func TestPushSubscriptionsConstraints(t *testing.T) {
	t.Parallel()
	pool := openMigrated(t)
	ctx := context.Background()
	user := insertUser(ctx, t, pool, "+919830000092", "customer")
	other := insertUser(ctx, t, pool, "+919830000093", "customer")

	// The keys as a browser gives them: 65 and 16 bytes in unpadded base64url.
	p256dh, auth := strings.Repeat("A", 87), strings.Repeat("A", 22)
	subscribe := func(who, endpoint, p256dh, auth string, agent *string) error {
		_, err := pool.Exec(ctx, `INSERT INTO push_subscriptions (user_id, endpoint, p256dh, auth, user_agent) VALUES ($1, $2, $3, $4, $5)`,
			who, endpoint, p256dh, auth, agent)
		return err
	}
	const endpoint = "https://fcm.googleapis.com/fcm/send/abc"
	if err := subscribe(user, endpoint, p256dh, auth, nil); err != nil {
		t.Fatalf("a plain subscription rejected: %v", err)
	}
	wantPgError(t, subscribe(other, endpoint, p256dh, auth, nil), uniqueViolation, "one browser subscribed for two people")
	wantPgError(t, subscribe(user, "http://fcm.googleapis.com/fcm/send/abd", p256dh, auth, nil), checkViolation, "an endpoint that is not https")
	wantPgError(t, subscribe(user, "https://fcm.googleapis.com/"+strings.Repeat("a", 2048), p256dh, auth, nil), checkViolation, "an endpoint over 2048 characters")
	wantPgError(t, subscribe(user, endpoint+"1", p256dh+"=", auth, nil), checkViolation, "a padded p256dh")
	wantPgError(t, subscribe(user, endpoint+"2", p256dh, auth[:21], nil), checkViolation, "a short auth secret")
	long := strings.Repeat("a", 401)
	wantPgError(t, subscribe(user, endpoint+"3", p256dh, auth, &long), checkViolation, "a 401-character user agent")

	// A person's subscriptions go when the person does.
	if _, err := pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, user); err != nil {
		t.Fatalf("delete user: %v", err)
	}
	var left int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM push_subscriptions`).Scan(&left); err != nil || left != 0 {
		t.Errorf("%d subscriptions outlived their owner (%v)", left, err)
	}
}
