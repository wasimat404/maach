package main

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"maach/services/api/internal/platform/dbtest"
)

type presigned struct {
	Key       string            `json:"key"`
	UploadURL string            `json:"upload_url"`
	Method    string            `json:"method"`
	Headers   map[string]string `json:"headers"`
	ExpiresIn int               `json:"expires_in"`
}

type document struct {
	ID           string `json:"id"`
	Kind         string `json:"kind"`
	ContentType  string `json:"content_type"`
	SizeBytes    int    `json:"size_bytes"`
	Status       string `json:"status"`
	URL          string `json:"url"`
	URLExpiresIn int    `json:"url_expires_in"`
}

func (a *app) presign(token, kind, contentType string, size int) presigned {
	a.t.Helper()
	res := a.call(http.MethodPost, "/v1/vendor/documents/presign", token,
		map[string]any{"kind": kind, "content_type": contentType, "size_bytes": size})
	if res.status != http.StatusOK {
		a.t.Fatalf("presign %s: %d %s", kind, res.status, res.raw)
	}
	var p presigned
	res.into(a.t, &p)
	return p
}

// s3Do talks to the bucket the way a browser would: over HTTP, with only what
// the presign response gave it.
func s3Do(t *testing.T, method, url string, headers map[string]string, body []byte) (int, []byte) {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), method, url, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	got, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, got
}

// upload presigns, uploads and attaches one document, and returns it.
func (a *app) upload(token, kind, contentType string, content []byte) document {
	a.t.Helper()
	p := a.presign(token, kind, contentType, len(content))
	if status, body := s3Do(a.t, p.Method, p.UploadURL, p.Headers, content); status != http.StatusOK {
		a.t.Fatalf("upload %s: %d %s", kind, status, body)
	}
	res := a.call(http.MethodPost, "/v1/vendor/documents", token, map[string]string{"kind": kind, "key": p.Key})
	if res.status != http.StatusCreated {
		a.t.Fatalf("attach %s: %d %s", kind, res.status, res.raw)
	}
	var doc document
	res.into(a.t, &doc)
	return doc
}

func (a *app) adminDocuments(adminToken, vendorID string) []document {
	a.t.Helper()
	res := a.call(http.MethodGet, "/v1/admin/vendors/"+vendorID+"/documents", adminToken, nil)
	if res.status != http.StatusOK {
		a.t.Fatalf("admin documents: %d %s", res.status, res.raw)
	}
	if got := res.header.Get("Cache-Control"); got != "no-store" {
		a.t.Errorf("document links must not be cached: Cache-Control = %q", got)
	}
	var page struct {
		Items []document `json:"items"`
	}
	res.into(a.t, &page)
	return page.Items
}

func TestVendorDocumentUploadAndAdminReview(t *testing.T) {
	a := newApp(t)
	vendorToken := a.signIn(dbtest.RandomPhone(t), "vendor")
	adminToken := a.adminToken()
	store := a.registerStore(vendorToken, "Lake Market Fish")
	licence := []byte("%PDF-1.7 trade licence of Lake Market Fish")

	p := a.presign(vendorToken, "trade_license", "application/pdf", len(licence))
	wantPrefix := "uploads/" + store.ID.String() + "/trade_license/"
	if !strings.HasPrefix(p.Key, wantPrefix) || !strings.HasSuffix(p.Key, ".pdf") {
		t.Fatalf("key = %q, want %s<random>.pdf", p.Key, wantPrefix)
	}
	if p.Method != http.MethodPut || p.Headers["Content-Type"] != "application/pdf" || p.ExpiresIn != 300 {
		t.Fatalf("presign response = %+v", p)
	}

	// Nothing is on file until the upload has happened and been attached.
	res := a.call(http.MethodPost, "/v1/vendor/documents", vendorToken, map[string]string{"kind": "trade_license", "key": p.Key})
	if res.status != http.StatusUnprocessableEntity || res.errorBody(t).Fields["key"] == "" {
		t.Fatalf("attach before upload: %d %s", res.status, res.raw)
	}
	if docs := a.adminDocuments(adminToken, store.ID.String()); len(docs) != 0 {
		t.Fatalf("documents before upload = %+v", docs)
	}

	if status, body := s3Do(t, p.Method, p.UploadURL, p.Headers, licence); status != http.StatusOK {
		t.Fatalf("upload: %d %s", status, body)
	}
	res = a.call(http.MethodPost, "/v1/vendor/documents", vendorToken, map[string]string{"kind": "trade_license", "key": p.Key})
	if res.status != http.StatusCreated {
		t.Fatalf("attach: %d %s", res.status, res.raw)
	}
	var attached document
	res.into(t, &attached)
	if attached.Kind != "trade_license" || attached.ContentType != "application/pdf" || attached.SizeBytes != len(licence) || attached.Status != "pending" {
		t.Fatalf("attached = %+v", attached)
	}
	if strings.Contains(string(res.raw), "vendors/") || strings.Contains(string(res.raw), "uploads/") {
		t.Errorf("the object key leaked into the response: %s", res.raw)
	}

	// What is on file is a copy under a key no upload URL was ever issued
	// for. The URL the browser used stays good for five minutes; a file PUT
	// to it now, of the same type and size as S3 insists, changes nothing an
	// admin will be shown.
	var filedUnder string
	if err := a.pool.QueryRow(context.Background(),
		`SELECT s3_key FROM vendor_documents WHERE id = $1`, attached.ID).Scan(&filedUnder); err != nil {
		t.Fatal(err)
	}
	if want := "vendors/" + store.ID.String() + "/trade_license/"; !strings.HasPrefix(filedUnder, want) {
		t.Fatalf("filed under %q, want a key under %s", filedUnder, want)
	}
	forged := bytes.Repeat([]byte("x"), len(licence))
	if status, body := s3Do(t, p.Method, p.UploadURL, p.Headers, forged); status != http.StatusOK {
		t.Fatalf("second PUT to the upload URL: %d %s", status, body)
	}

	// Attaching the same upload again (a retried request) changes nothing.
	res = a.call(http.MethodPost, "/v1/vendor/documents", vendorToken, map[string]string{"kind": "trade_license", "key": p.Key})
	if res.status != http.StatusCreated {
		t.Fatalf("attach retry: %d %s", res.status, res.raw)
	}

	a.upload(vendorToken, "id_proof", "image/png", []byte("\x89PNG id card"))

	docs := a.adminDocuments(adminToken, store.ID.String())
	if len(docs) != 2 || docs[0].Kind != "id_proof" || docs[1].Kind != "trade_license" {
		t.Fatalf("admin documents = %+v", docs)
	}
	if docs[1].ID != attached.ID || docs[1].URLExpiresIn != 300 {
		t.Fatalf("trade licence = %+v", docs[1])
	}
	status, body := s3Do(t, http.MethodGet, docs[1].URL, nil, nil)
	if status != http.StatusOK || !bytes.Equal(body, licence) {
		t.Fatalf("admin download: %d %q", status, body)
	}

	// The admin's access to identity documents is on the record.
	viewed := a.logs.FilterMessage("vendor documents viewed").All()
	if len(viewed) == 0 {
		t.Fatal("viewing documents was not logged")
	}
	fields := viewed[len(viewed)-1].ContextMap()
	if fields["vendor_id"] != store.ID.String() || fields["admin_user_id"] == "" {
		t.Errorf("audit log fields = %v", fields)
	}
}

func TestReplacingADocumentSendsItBackToReview(t *testing.T) {
	a := newApp(t)
	vendorToken := a.signIn(dbtest.RandomPhone(t), "vendor")
	adminToken := a.adminToken()
	store := a.registerStore(vendorToken, "Maniktala Fresh")

	first := a.upload(vendorToken, "fssai", "application/pdf", []byte("%PDF first licence"))
	oldURL := a.adminDocuments(adminToken, store.ID.String())[0].URL

	// Stand in for a completed review, which has no endpoint yet.
	ctx := context.Background()
	if _, err := a.pool.Exec(ctx,
		`UPDATE vendor_documents SET status = 'approved', reviewed_at = now() WHERE id = $1`, first.ID); err != nil {
		t.Fatal(err)
	}

	second := a.upload(vendorToken, "fssai", "image/jpeg", []byte("\xff\xd8 renewed licence"))
	if second.ID != first.ID || second.Status != "pending" || second.ContentType != "image/jpeg" {
		t.Fatalf("replacement = %+v, want the same document back in review", second)
	}

	docs := a.adminDocuments(adminToken, store.ID.String())
	if len(docs) != 1 || docs[0].ContentType != "image/jpeg" {
		t.Fatalf("documents after replacement = %+v", docs)
	}
	if status, body := s3Do(t, http.MethodGet, docs[0].URL, nil, nil); status != http.StatusOK || !bytes.Equal(body, []byte("\xff\xd8 renewed licence")) {
		t.Fatalf("download of replacement: %d %q", status, body)
	}
	// The superseded file is gone from the bucket, not just unlinked.
	if status, _ := s3Do(t, http.MethodGet, oldURL, nil, nil); status != http.StatusNotFound {
		t.Errorf("old file: got %d, want 404", status)
	}
}

// Once an admin has decided on a store, its documents are the record of what
// was decided on, and the owner can no longer swap them.
func TestDocumentsAreLockedOnceAStoreIsReviewed(t *testing.T) {
	a := newApp(t)
	vendorToken := a.signIn(dbtest.RandomPhone(t), "vendor")
	adminToken := a.adminToken()
	store := a.registerStore(vendorToken, "Sealdah Fish")
	licence := []byte("%PDF the licence the store was approved on")
	a.upload(vendorToken, "trade_license", "application/pdf", licence)

	// An upload URL from before the decision must be of no use after it.
	early := a.presign(vendorToken, "trade_license", "application/pdf", 9)
	if status, _ := s3Do(t, early.Method, early.UploadURL, early.Headers, []byte("%PDF fake")); status != http.StatusOK {
		t.Fatalf("upload: %d", status)
	}

	decide := func(action string) {
		t.Helper()
		res := a.call(http.MethodPost, "/v1/admin/vendors/"+store.ID.String()+"/"+action, adminToken, nil)
		if res.status != http.StatusOK {
			t.Fatalf("%s: %d %s", action, res.status, res.raw)
		}
	}
	locked := func(when string) {
		t.Helper()
		res := a.call(http.MethodPost, "/v1/vendor/documents/presign", vendorToken,
			map[string]any{"kind": "trade_license", "content_type": "application/pdf", "size_bytes": 9})
		wantCode(t, res, http.StatusConflict, "documents_locked")
		res = a.call(http.MethodPost, "/v1/vendor/documents", vendorToken, map[string]string{"kind": "trade_license", "key": early.Key})
		wantCode(t, res, http.StatusConflict, "documents_locked")

		docs := a.adminDocuments(adminToken, store.ID.String())
		if len(docs) != 1 || docs[0].Status != "pending" {
			t.Fatalf("%s: documents = %+v, want the one that was reviewed", when, docs)
		}
		if status, body := s3Do(t, http.MethodGet, docs[0].URL, nil, nil); status != http.StatusOK || !bytes.Equal(body, licence) {
			t.Fatalf("%s: the file on record is %d %q", when, status, body)
		}
	}

	decide("approve")
	locked("approved")
	decide("suspend")
	locked("suspended")
}

// A store that was turned down fixes its papers and sends them again.
func TestARejectedStoreMayUploadAgain(t *testing.T) {
	a := newApp(t)
	vendorToken := a.signIn(dbtest.RandomPhone(t), "vendor")
	adminToken := a.adminToken()
	store := a.registerStore(vendorToken, "Second Try Fish")
	a.upload(vendorToken, "fssai", "application/pdf", []byte("%PDF expired licence"))

	res := a.call(http.MethodPost, "/v1/admin/vendors/"+store.ID.String()+"/reject", adminToken, map[string]string{"reason": "The licence has expired"})
	if res.status != http.StatusOK {
		t.Fatalf("reject: %d %s", res.status, res.raw)
	}
	renewed := a.upload(vendorToken, "fssai", "application/pdf", []byte("%PDF renewed licence"))
	if renewed.Status != "pending" {
		t.Fatalf("the renewed licence = %+v", renewed)
	}
}

func TestVendorsCannotAttachEachOthersUploads(t *testing.T) {
	a := newApp(t)
	adminToken := a.adminToken()
	aliceToken := a.signIn(dbtest.RandomPhone(t), "vendor")
	bobToken := a.signIn(dbtest.RandomPhone(t), "vendor")
	alice := a.registerStore(aliceToken, "Alice Fish")
	bob := a.registerStore(bobToken, "Bob Fish")

	content := []byte("%PDF alice bank proof")
	p := a.presign(aliceToken, "bank_proof", "application/pdf", len(content))
	if status, _ := s3Do(t, p.Method, p.UploadURL, p.Headers, content); status != http.StatusOK {
		t.Fatalf("upload: %d", status)
	}

	for name, body := range map[string]map[string]string{
		"another store's key":       {"kind": "bank_proof", "key": p.Key},
		"path traversal":            {"kind": "bank_proof", "key": "uploads/" + bob.ID.String() + "/bank_proof/../../" + alice.ID.String() + "/bank_proof/x.pdf"},
		"bare prefix":               {"kind": "bank_proof", "key": "uploads/" + bob.ID.String() + "/bank_proof/"},
		"nested under own prefix":   {"kind": "bank_proof", "key": "uploads/" + bob.ID.String() + "/bank_proof/a/b.pdf"},
		"a key of the kept kind":    {"kind": "bank_proof", "key": "vendors/" + bob.ID.String() + "/bank_proof/x.pdf"},
		"someone else's key prefix": {"kind": "bank_proof", "key": strings.Replace(p.Key, alice.ID.String(), bob.ID.String()+"x", 1)},
	} {
		res := a.call(http.MethodPost, "/v1/vendor/documents", bobToken, body)
		if res.status != http.StatusUnprocessableEntity || res.errorBody(t).Fields["key"] == "" {
			t.Errorf("%s: got %d %s, want 422 on key", name, res.status, res.raw)
		}
	}

	// Alice cannot file her own upload under a different kind either.
	res := a.call(http.MethodPost, "/v1/vendor/documents", aliceToken, map[string]string{"kind": "gst", "key": p.Key})
	if res.status != http.StatusUnprocessableEntity {
		t.Errorf("kind mismatch: got %d %s", res.status, res.raw)
	}

	if docs := a.adminDocuments(adminToken, bob.ID.String()); len(docs) != 0 {
		t.Errorf("bob ended up with documents: %+v", docs)
	}
	if docs := a.adminDocuments(adminToken, alice.ID.String()); len(docs) != 0 {
		t.Errorf("alice has documents she never attached: %+v", docs)
	}
}

func TestDocumentEndpointGuardsAndValidation(t *testing.T) {
	a := newApp(t)
	adminToken := a.adminToken()
	customerToken := a.signIn(dbtest.RandomPhone(t), "customer")
	newVendorToken := a.signIn(dbtest.RandomPhone(t), "vendor")
	vendorToken := a.signIn(dbtest.RandomPhone(t), "vendor")
	store := a.registerStore(vendorToken, "Guarded Fish")

	valid := map[string]any{"kind": "gst", "content_type": "application/pdf", "size_bytes": 1000}
	guards := []struct {
		name, method, path, token string
		body                      any
		want                      int
		code                      string
	}{
		{"presign without a token", http.MethodPost, "/v1/vendor/documents/presign", "", valid, 401, "unauthorized"},
		{"presign as a customer", http.MethodPost, "/v1/vendor/documents/presign", customerToken, valid, 403, "forbidden"},
		{"presign as an admin", http.MethodPost, "/v1/vendor/documents/presign", adminToken, valid, 403, "forbidden"},
		{"presign before registering", http.MethodPost, "/v1/vendor/documents/presign", newVendorToken, valid, 404, "vendor_not_registered"},
		{"attach before registering", http.MethodPost, "/v1/vendor/documents", newVendorToken, map[string]string{"kind": "gst", "key": "k"}, 404, "vendor_not_registered"},
		{"admin list without a token", http.MethodGet, "/v1/admin/vendors/" + store.ID.String() + "/documents", "", nil, 401, "unauthorized"},
		{"admin list as the vendor", http.MethodGet, "/v1/admin/vendors/" + store.ID.String() + "/documents", vendorToken, nil, 403, "forbidden"},
		{"admin list for an unknown store", http.MethodGet, "/v1/admin/vendors/2f0d1c1e-0000-4000-8000-000000000000/documents", adminToken, nil, 404, "not_found"},
		{"admin list for a malformed id", http.MethodGet, "/v1/admin/vendors/not-a-uuid/documents", adminToken, nil, 404, "not_found"},
	}
	for _, g := range guards {
		res := a.call(g.method, g.path, g.token, g.body)
		if res.status != g.want || res.errorBody(t).Code != g.code {
			t.Errorf("%s: got %d %s, want %d %s", g.name, res.status, res.raw, g.want, g.code)
		}
	}

	invalid := []struct {
		name  string
		body  map[string]any
		field string
	}{
		{"unknown kind", map[string]any{"kind": "passport", "content_type": "application/pdf", "size_bytes": 1000}, "kind"},
		{"executable", map[string]any{"kind": "gst", "content_type": "application/x-msdownload", "size_bytes": 1000}, "content_type"},
		{"html", map[string]any{"kind": "gst", "content_type": "text/html", "size_bytes": 1000}, "content_type"},
		{"empty file", map[string]any{"kind": "gst", "content_type": "application/pdf", "size_bytes": 0}, "size_bytes"},
		{"negative size", map[string]any{"kind": "gst", "content_type": "application/pdf", "size_bytes": -5}, "size_bytes"},
		{"over 10 MiB", map[string]any{"kind": "gst", "content_type": "application/pdf", "size_bytes": 10<<20 + 1}, "size_bytes"},
		{"missing everything", map[string]any{}, "kind"},
	}
	for _, tt := range invalid {
		res := a.call(http.MethodPost, "/v1/vendor/documents/presign", vendorToken, tt.body)
		if res.status != http.StatusUnprocessableEntity || res.errorBody(t).Fields[tt.field] == "" {
			t.Errorf("%s: got %d %s, want 422 on %s", tt.name, res.status, res.raw, tt.field)
		}
	}
	// Exactly 10 MiB is allowed.
	a.presign(vendorToken, "gst", "application/pdf", 10<<20)

	res := a.call(http.MethodPost, "/v1/vendor/documents", vendorToken, map[string]string{"kind": "gst"})
	if res.status != http.StatusUnprocessableEntity || res.errorBody(t).Fields["key"] == "" {
		t.Errorf("attach without key: %d %s", res.status, res.raw)
	}
}

// S3 itself refuses an upload that is not the file that was described.
func TestUploadURLRejectsADifferentFile(t *testing.T) {
	a := newApp(t)
	vendorToken := a.signIn(dbtest.RandomPhone(t), "vendor")
	a.registerStore(vendorToken, "Honest Fish")

	p := a.presign(vendorToken, "gst", "application/pdf", 10)
	if status, _ := s3Do(t, p.Method, p.UploadURL, p.Headers, bytes.Repeat([]byte("x"), 5000)); status != http.StatusForbidden {
		t.Errorf("oversized upload: got %d, want 403", status)
	}
	if status, _ := s3Do(t, p.Method, p.UploadURL, map[string]string{"Content-Type": "text/html"}, []byte("<script>1")); status != http.StatusForbidden {
		t.Errorf("different content type: got %d, want 403", status)
	}
	res := a.call(http.MethodPost, "/v1/vendor/documents", vendorToken, map[string]string{"kind": "gst", "key": p.Key})
	if res.status != http.StatusUnprocessableEntity {
		t.Errorf("attach after refused uploads: %d %s", res.status, res.raw)
	}
}

func TestPresignIsRateLimitedPerStore(t *testing.T) {
	a := newApp(t)
	vendorToken := a.signIn(dbtest.RandomPhone(t), "vendor")
	otherToken := a.signIn(dbtest.RandomPhone(t), "vendor")
	a.registerStore(vendorToken, "Busy Fish")
	a.registerStore(otherToken, "Quiet Fish")

	for i := 0; i < 30; i++ {
		a.presign(vendorToken, "gst", "application/pdf", 100)
	}
	res := a.call(http.MethodPost, "/v1/vendor/documents/presign", vendorToken,
		map[string]any{"kind": "gst", "content_type": "application/pdf", "size_bytes": 100})
	if res.status != http.StatusTooManyRequests || res.errorBody(t).Code != "rate_limited" || res.header.Get("Retry-After") == "" {
		t.Fatalf("31st presign: %d %s (Retry-After %q)", res.status, res.raw, res.header.Get("Retry-After"))
	}
	// One store's limit does not affect another's.
	a.presign(otherToken, "gst", "application/pdf", 100)
}

// myDocuments lists the caller's own store's documents.
func (a *app) myDocuments(token string) ([]document, result) {
	a.t.Helper()
	res := a.call(http.MethodGet, "/v1/vendor/documents", token, nil)
	var page struct {
		Items      []document `json:"items"`
		NextCursor *string    `json:"next_cursor"`
	}
	if res.status == http.StatusOK {
		res.into(a.t, &page)
		if page.NextCursor != nil {
			a.t.Fatalf("a list of at most five has a next page: %s", res.raw)
		}
	}
	return page.Items, res
}

// A store's owner can see which documents are on file and where each stands,
// and nothing that would let anyone fetch one.
func TestAStoreSeesItsOwnDocuments(t *testing.T) {
	a := newApp(t)
	owner := a.signIn(dbtest.RandomPhone(t), "vendor")
	store := a.registerStore(owner, "Lake Market Fish")

	docs, res := a.myDocuments(owner)
	if res.status != http.StatusOK || len(docs) != 0 || !strings.Contains(string(res.raw), `"items":[]`) {
		t.Fatalf("before any upload: %d %s", res.status, res.raw)
	}

	licence := a.upload(owner, "trade_license", "application/pdf", []byte("%PDF-1.7 trade licence"))
	a.upload(owner, "fssai", "image/png", []byte("\x89PNG food licence"))
	docs, res = a.myDocuments(owner)
	if res.status != http.StatusOK || len(docs) != 2 {
		t.Fatalf("after two uploads: %d %s", res.status, res.raw)
	}
	// By kind, alphabetically, as the admin's list is.
	if docs[0].Kind != "fssai" || docs[1].Kind != "trade_license" || docs[1].ID != licence.ID || docs[1].Status != "pending" {
		t.Fatalf("documents = %+v", docs)
	}
	for _, private := range []string{"vendors/", "uploads/", "s3_key", "url", "X-Amz"} {
		if strings.Contains(string(res.raw), private) {
			t.Errorf("the list mentions %q: %s", private, res.raw)
		}
	}
	if got := res.header.Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q", got)
	}

	t.Run("another store's owner sees their own, which is nothing", func(t *testing.T) {
		other := a.signIn(dbtest.RandomPhone(t), "vendor")
		a.registerStore(other, "Gariahat Fish Centre")
		docs, res := a.myDocuments(other)
		if res.status != http.StatusOK || len(docs) != 0 {
			t.Fatalf("the other store: %d %s", res.status, res.raw)
		}
	})

	t.Run("an account without a store, a customer and nobody at all are refused", func(t *testing.T) {
		_, res := a.myDocuments(a.signIn(dbtest.RandomPhone(t), "vendor"))
		wantCode(t, res, http.StatusNotFound, "vendor_not_registered")
		_, res = a.myDocuments(a.customer())
		if res.status != http.StatusForbidden {
			t.Errorf("a customer: %d %s", res.status, res.raw)
		}
		if _, res := a.myDocuments(""); res.status != http.StatusUnauthorized {
			t.Errorf("signed out: %d %s", res.status, res.raw)
		}
	})

	t.Run("it can still be read once the store is approved and its documents are locked", func(t *testing.T) {
		if res := a.call(http.MethodPost, "/v1/admin/vendors/"+store.ID.String()+"/approve", a.adminToken(), nil); res.status != http.StatusOK {
			t.Fatalf("approve: %d %s", res.status, res.raw)
		}
		docs, res := a.myDocuments(owner)
		if res.status != http.StatusOK || len(docs) != 2 {
			t.Fatalf("after approval: %d %s", res.status, res.raw)
		}
	})
}
