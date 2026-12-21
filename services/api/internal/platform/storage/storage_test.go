package storage_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"maach/services/api/internal/platform/dbtest"
	"maach/services/api/internal/platform/storage"
)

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
	_, _ = io.Copy(io.Discard, res.Body)
	return res.StatusCode
}

func get(t *testing.T, url string) (int, []byte) {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, body
}

func TestPresignedUploadAndDownload(t *testing.T) {
	t.Parallel()
	bucket := dbtest.NewBucket(t)
	ctx := context.Background()
	content := []byte("%PDF-1.7 trade licence")

	url, err := bucket.PresignPut(ctx, "docs/licence.pdf", "application/pdf", int64(len(content)), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if got := put(t, url, "application/pdf", content); got != http.StatusOK {
		t.Fatalf("upload: got %d, want 200", got)
	}

	obj, err := bucket.Head(ctx, "docs/licence.pdf")
	if err != nil {
		t.Fatal(err)
	}
	if obj.Size != int64(len(content)) || obj.ContentType != "application/pdf" {
		t.Fatalf("head: got %+v", obj)
	}

	download, err := bucket.PresignGet(ctx, "docs/licence.pdf", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	status, body := get(t, download)
	if status != http.StatusOK || !bytes.Equal(body, content) {
		t.Fatalf("download: got %d %q", status, body)
	}

	if err := bucket.Delete(ctx, "docs/licence.pdf"); err != nil {
		t.Fatal(err)
	}
	if _, err := bucket.Head(ctx, "docs/licence.pdf"); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("head after delete: got %v, want ErrNotFound", err)
	}
	if err := bucket.Delete(ctx, "docs/licence.pdf"); err != nil {
		t.Fatalf("deleting a missing object: %v", err)
	}
}

// The upload URL is only good for the exact object that was agreed: a different
// size, type or key, or a late upload, must be refused by S3 itself.
func TestPresignedUploadIsBoundToWhatWasSigned(t *testing.T) {
	t.Parallel()
	bucket := dbtest.NewBucket(t)
	ctx := context.Background()
	content := []byte("0123456789")

	sign := func(ttl time.Duration) string {
		url, err := bucket.PresignPut(ctx, "docs/id.png", "image/png", int64(len(content)), ttl)
		if err != nil {
			t.Fatal(err)
		}
		return url
	}

	if got := put(t, sign(time.Minute), "image/png", append(content, "extra"...)); got != http.StatusForbidden {
		t.Errorf("larger body: got %d, want 403", got)
	}
	if got := put(t, sign(time.Minute), "application/pdf", content); got != http.StatusForbidden {
		t.Errorf("different content type: got %d, want 403", got)
	}
	if got := put(t, strings.Replace(sign(time.Minute), "docs/id.png", "docs/other.png", 1), "image/png", content); got != http.StatusForbidden {
		t.Errorf("different key: got %d, want 403", got)
	}

	expiring := sign(time.Second)
	time.Sleep(2500 * time.Millisecond)
	if got := put(t, expiring, "image/png", content); got != http.StatusForbidden {
		t.Errorf("expired url: got %d, want 403", got)
	}

	if _, err := bucket.Head(ctx, "docs/id.png"); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("a refused upload left an object behind: %v", err)
	}
	if _, err := bucket.Head(ctx, "docs/other.png"); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("a refused upload left an object behind: %v", err)
	}
}

func TestPresignedDownloadExpires(t *testing.T) {
	t.Parallel()
	bucket := dbtest.NewBucket(t)
	ctx := context.Background()

	upload, err := bucket.PresignPut(ctx, "docs/gst.pdf", "application/pdf", 3, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if got := put(t, upload, "application/pdf", []byte("gst")); got != http.StatusOK {
		t.Fatalf("upload: got %d", got)
	}
	download, err := bucket.PresignGet(ctx, "docs/gst.pdf", time.Second)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(2500 * time.Millisecond)
	if status, _ := get(t, download); status != http.StatusForbidden {
		t.Errorf("expired download: got %d, want 403", status)
	}
}

// A copy is a second object: what happens to the first afterwards does not
// reach it.
func TestCopyIsIndependentOfItsSource(t *testing.T) {
	t.Parallel()
	bucket := dbtest.NewBucket(t)
	ctx := context.Background()
	original := []byte("%PDF the document as it was filed")

	// A key with characters a URL would treat specially, to see it survive.
	const from, to = "uploads/a store/licence #1.pdf", "vendors/a store/licence #1.pdf"
	url, err := bucket.PresignPut(ctx, from, "application/pdf", int64(len(original)), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if status := put(t, url, "application/pdf", original); status != http.StatusOK {
		t.Fatalf("upload: %d", status)
	}
	if err := bucket.Copy(ctx, from, to); err != nil {
		t.Fatalf("Copy: %v", err)
	}
	obj, err := bucket.Head(ctx, to)
	if err != nil || obj.Size != int64(len(original)) || obj.ContentType != "application/pdf" {
		t.Fatalf("the copy: %+v (%v)", obj, err)
	}

	// The upload URL is still good. Using it again changes the source only.
	if status := put(t, url, "application/pdf", bytes.Repeat([]byte("x"), len(original))); status != http.StatusOK {
		t.Fatalf("second upload: %d", status)
	}
	if err := bucket.Delete(ctx, from); err != nil {
		t.Fatal(err)
	}
	link, err := bucket.PresignGet(ctx, to, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if status, body := get(t, link); status != http.StatusOK || !bytes.Equal(body, original) {
		t.Fatalf("the copy after its source changed: %d %q", status, body)
	}

	if err := bucket.Copy(ctx, "uploads/nothing-here.pdf", "vendors/x.pdf"); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("copying what is not there: %v, want ErrNotFound", err)
	}
}
