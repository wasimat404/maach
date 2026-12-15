// Package push sends a person's notifications to the browsers they have
// switched them on in, over the Web Push protocol (RFC 8030).
//
// Three parties are involved. The browser asks its maker's push service
// (Google's for Chrome, Mozilla's for Firefox, Apple's for Safari) for a
// subscription: an endpoint URL and a pair of keys. The app hands those to us.
// To notify the person we encrypt a message with the browser's keys (RFC 8291),
// sign who we are with our own key (VAPID, RFC 8292), and POST it to the
// endpoint. The push service cannot read the message; it only delivers it.
package push

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
)

// Keys is the installation's VAPID identity: a P-256 key pair. Browsers
// subscribe against the public half, and a push service only accepts messages
// for that subscription that are signed with the private half. Changing the
// pair therefore orphans every existing subscription.
type Keys struct {
	// Public is the uncompressed point, unpadded base64url: the form
	// PushManager.subscribe takes as applicationServerKey.
	Public string
	// Private is the 32-byte scalar, unpadded base64url.
	Private string
}

// NewKeys makes a fresh pair.
func NewKeys() (Keys, error) {
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return Keys{}, fmt.Errorf("push: generate keys: %w", err)
	}
	return keysOf(key), nil
}

// ParseKeys rebuilds the pair from the private half, which is all that is
// configured. Deriving the public half rather than configuring both means the
// two can never disagree.
func ParseKeys(private string) (Keys, error) {
	raw, err := base64.RawURLEncoding.DecodeString(private)
	if err != nil {
		return Keys{}, errors.New("push: the private key is not unpadded base64url")
	}
	key, err := ecdh.P256().NewPrivateKey(raw)
	if err != nil {
		return Keys{}, errors.New("push: the private key is not a P-256 key")
	}
	return keysOf(key), nil
}

func keysOf(key *ecdh.PrivateKey) Keys {
	return Keys{
		Public:  base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes()),
		Private: base64.RawURLEncoding.EncodeToString(key.Bytes()),
	}
}
