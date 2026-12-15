package push

import (
	"bytes"
	"crypto/ecdh"
	"encoding/base64"
	"errors"
	"testing"
)

func TestKeys(t *testing.T) {
	made, err := NewKeys()
	if err != nil {
		t.Fatal(err)
	}
	again, err := NewKeys()
	if err != nil {
		t.Fatal(err)
	}
	if made.Private == again.Private {
		t.Fatal("two installations were given the same key")
	}

	// The public half is the 65-byte point a browser takes as
	// applicationServerKey, and it follows from the private half alone.
	point, err := base64.RawURLEncoding.DecodeString(made.Public)
	if err != nil || len(point) != 65 || point[0] != 4 {
		t.Fatalf("public key %q: %v", made.Public, err)
	}
	parsed, err := ParseKeys(made.Private)
	if err != nil || parsed != made {
		t.Errorf("ParseKeys(private) = %+v, %v; want the pair it came from", parsed, err)
	}

	for name, private := range map[string]string{
		"empty":             "",
		"not base64":        "not a key!",
		"padded base64":     made.Private + "=",
		"too short":         base64.RawURLEncoding.EncodeToString(make([]byte, 16)),
		"zero":              base64.RawURLEncoding.EncodeToString(make([]byte, 32)),
		"the public half":   made.Public,
		"standard alphabet": base64.RawStdEncoding.EncodeToString(bytes.Repeat([]byte{0xfb, 0xff}, 16)),
	} {
		if _, err := ParseKeys(private); err == nil {
			t.Errorf("a private key that is %s was accepted", name)
		}
	}
}

func TestOnlyPushServicesAreAllowed(t *testing.T) {
	s := NewSubscriptions(nil, Keys{}, nil)
	for _, endpoint := range []string{
		"https://fcm.googleapis.com/fcm/send/dQw4w9:APA91b",
		"https://FCM.googleapis.com/fcm/send/dQw4w9",
		"https://fcm.googleapis.com/wp/dQw4w9",
		"https://jmt17.google.com/fcm/send/dQw4w9:APA91b",
		"https://updates.push.services.mozilla.com/wpush/v2/gAAAA",
		"https://wns2-pn1p.notify.windows.com/w/?token=BQYAAAD",
		"https://web.push.apple.com/QGuQyavXutnMH",
		"https://api.sandbox.push.apple.com/3/device/abc",
	} {
		if !s.allowed(endpoint) {
			t.Errorf("%s was refused", endpoint)
		}
	}
	for name, endpoint := range map[string]string{
		"an unknown host":                   "https://push.example.com/send/1",
		"plain http":                        "http://fcm.googleapis.com/fcm/send/1",
		"a lookalike prefix":                "https://evilfcm.googleapis.com/fcm/send/1",
		"another Google host":               "https://www.google.com/fcm/send/1",
		"a subdomain of an exact entry":     "https://x.fcm.googleapis.com/fcm/send/1",
		"the name as someone's subdomain":   "https://fcm.googleapis.com.example.com/send/1",
		"a wildcard's parent with no label": "https://notify.windows.com/w/1",
		"a wildcard as someone's subdomain": "https://x.push.apple.com.example.com/1",
		"a known host on another port":      "https://fcm.googleapis.com:8443/fcm/send/1",
		"a wildcard host on another port":   "https://web.push.apple.com:8443/1",
		"a known host as the user name":     "https://fcm.googleapis.com@example.com/fcm/send/1",
		"credentials for a known host":      "https://user:secret@fcm.googleapis.com/fcm/send/1",
		"a private address":                 "https://10.0.0.5/send/1",
		"the loopback address":              "https://127.0.0.1/send/1",
		"no host":                           "https:///fcm/send/1",
		"not a URL":                         "::",
		"empty":                             "",
	} {
		if s.allowed(endpoint) {
			t.Errorf("%s was allowed: %s", name, endpoint)
		}
	}
}

func TestSubscriptionKeysAreChecked(t *testing.T) {
	key, err := ecdh.P256().GenerateKey(testRand{})
	if err != nil {
		t.Fatal(err)
	}
	point := base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes())
	secret := base64.RawURLEncoding.EncodeToString(make([]byte, 16))

	p256dh, auth, err := normaliseKeys(point+"=", secret+"==")
	if err != nil || p256dh != point || auth != secret {
		t.Errorf("padded keys: %q %q %v, want them unpadded", p256dh, auth, err)
	}
	// The lengths the table's CHECK constraints hold them to.
	if len(p256dh) != 87 || len(auth) != 22 {
		t.Errorf("normalised to %d and %d characters, want 87 and 22", len(p256dh), len(auth))
	}
	if _, _, err := normaliseKeys(secret, secret); !errors.Is(err, ErrInvalidKeys) {
		t.Errorf("a 16-byte p256dh: %v", err)
	}
	if _, _, err := normaliseKeys(point, point); !errors.Is(err, ErrInvalidKeys) {
		t.Errorf("a 65-byte auth: %v", err)
	}
}

// testRand is a fixed source of "randomness", so the test's key is the same
// every run.
type testRand struct{}

func (testRand) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = byte(i + 1)
	}
	return len(p), nil
}
