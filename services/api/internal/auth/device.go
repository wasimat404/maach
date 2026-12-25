package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"strconv"
	"strings"
	"time"
)

// DeviceCookieName holds the token a browser is given once somebody has
// signed in on it with a code.
const DeviceCookieName = "maach_device"

// DeviceTTL is how long a browser goes on being known for a number.
const DeviceTTL = 180 * 24 * time.Hour

// Devices tells a browser that has signed in as a number before from one that
// has not.
//
// It exists for one thing. Codes to a number are limited per hour and per
// day, and anybody can ask for a code to anybody's number, so a stranger could
// use up a number's allowance and keep its owner from signing in. A browser
// the owner has already signed in on carries a token saying so, and requests
// that come with it are counted on their own, apart from everyone else's. The
// stranger can then exhaust only the allowance of strangers.
//
// The token proves nothing about who is holding it and unlocks nothing but
// that separate count: signing in still takes the code. It is an HMAC over
// the number and an expiry, so it needs no table, works for that number
// alone, and cannot be made by anyone without the server's key.
type Devices struct {
	key []byte
	now func() time.Time
}

// NewDevices returns a Devices signing with key.
func NewDevices(key []byte) *Devices {
	return &Devices{key: key, now: time.Now}
}

func (d *Devices) mac(phone string, expires int64) []byte {
	m := hmac.New(sha256.New, d.key)
	m.Write([]byte("device\x00" + phone + "\x00" + strconv.FormatInt(expires, 10)))
	return m.Sum(nil)
}

// Token returns the token for a browser on which phone has just signed in,
// and when it stops counting.
func (d *Devices) Token(phone string) (token string, expires time.Time) {
	expires = d.now().Add(DeviceTTL)
	unix := expires.Unix()
	return strconv.FormatInt(unix, 36) + "." + base64.RawURLEncoding.EncodeToString(d.mac(phone, unix)), expires
}

// Knows reports whether token was issued for phone and has not run out.
// Anything else, a token for another number included, is simply not known.
func (d *Devices) Knows(token, phone string) bool {
	stamp, sum, found := strings.Cut(token, ".")
	if !found || len(token) > 80 {
		return false
	}
	expires, err := strconv.ParseInt(stamp, 36, 64)
	if err != nil || d.now().Unix() >= expires {
		return false
	}
	got, err := base64.RawURLEncoding.DecodeString(sum)
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(got, d.mac(phone, expires)) == 1
}
