package auth

import (
	"strings"
	"testing"
	"time"
)

func TestDeviceTokens(t *testing.T) {
	now := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	devices := NewDevices(DeriveKey("test-secret-test-secret-test-secret-0123", "device"))
	devices.now = func() time.Time { return now }

	const phone, other = "+919830012345", "+919830012346"
	token, expires := devices.Token(phone)
	if !expires.Equal(now.Add(DeviceTTL)) {
		t.Fatalf("expires %v, want %v", expires, now.Add(DeviceTTL))
	}
	if !devices.Knows(token, phone) {
		t.Fatal("a token is not known for the number it was made for")
	}
	if devices.Knows(token, other) {
		t.Error("a token is known for another number")
	}
	if strings.Contains(token, "9830012345") {
		t.Error("the token carries the number")
	}

	// Good until its expiry, to the second, and not after.
	now = expires.Add(-time.Second)
	if !devices.Knows(token, phone) {
		t.Error("a token stopped counting before its expiry")
	}
	now = expires
	if devices.Knows(token, phone) {
		t.Error("a token still counts at its expiry")
	}
	now = expires.Add(-time.Hour)

	// A later expiry cannot be written onto an old signature.
	stamp, sum, _ := strings.Cut(token, ".")
	for name, forged := range map[string]string{
		"a later expiry":       "zzzzzzzz." + sum,
		"an altered signature": stamp + "." + sum[:len(sum)-1] + "A",
		"no signature":         stamp + ".",
		"no expiry":            "." + sum,
		"not a token":          "hello",
		"nothing":              "",
		"far too long":         strings.Repeat("a", 4000) + "." + sum,
	} {
		if devices.Knows(forged, phone) {
			t.Errorf("%s is taken for a token", name)
		}
	}

	// Another installation's token, signed with another key, is not ours.
	elsewhere := NewDevices(DeriveKey("another-secret-another-secret-another-00", "device"))
	elsewhere.now = devices.now
	foreign, _ := elsewhere.Token(phone)
	if devices.Knows(foreign, phone) {
		t.Error("a token signed with another key is known")
	}
}
