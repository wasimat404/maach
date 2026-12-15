package httpx

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"
)

// Page limits for list endpoints (handoff section 8: every list is cursor-paginated).
const (
	DefaultPageLimit = 20
	MaxPageLimit     = 100
)

// Page is the envelope of every list response.
type Page[T any] struct {
	Items      []T     `json:"items"`
	NextCursor *string `json:"next_cursor"`
}

// ErrBadPageParams means ?limit or ?cursor could not be understood.
var ErrBadPageParams = errors.New("httpx: invalid limit or cursor")

// PageLimit reads ?limit, defaulting to DefaultPageLimit.
func PageLimit(r *http.Request) (int, error) {
	raw := r.URL.Query().Get("limit")
	if raw == "" {
		return DefaultPageLimit, nil
	}
	limit, err := strconv.Atoi(raw)
	if err != nil || limit < 1 || limit > MaxPageLimit {
		return 0, ErrBadPageParams
	}
	return limit, nil
}

// EncodeCursor turns a keyset position into the opaque string handed to
// clients as next_cursor. Clients must not look inside it: the fields are free
// to change whenever a list changes its ordering.
func EncodeCursor(position any) string {
	raw, err := json.Marshal(position)
	if err != nil {
		// Positions are small structs of strings, times and ids defined next
		// to the query they page. One that cannot be marshalled is a bug.
		panic("httpx: cursor position cannot be encoded: " + err.Error())
	}
	return base64.RawURLEncoding.EncodeToString(raw)
}

// DecodeCursor reads a string produced by EncodeCursor into position.
func DecodeCursor(raw string, position any) error {
	decoded, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return ErrBadPageParams
	}
	if err := json.Unmarshal(decoded, position); err != nil {
		return ErrBadPageParams
	}
	return nil
}

// Cursor is the keyset position of the last item on a page, for lists ordered
// by (created_at, id) descending. Most lists are; the rest define their own
// position type and use EncodeCursor and DecodeCursor directly.
type Cursor struct {
	CreatedAt time.Time `json:"t"`
	ID        uuid.UUID `json:"id"`
}

// Encode returns the opaque string handed to clients as next_cursor.
func (c Cursor) Encode() string { return EncodeCursor(c) }

// PageParams reads ?limit and ?cursor for a list ordered by (created_at, id).
// A nil cursor means the first page.
func PageParams(r *http.Request) (limit int, cursor *Cursor, err error) {
	limit, err = PageLimit(r)
	if err != nil {
		return 0, nil, err
	}
	raw := r.URL.Query().Get("cursor")
	if raw == "" {
		return limit, nil, nil
	}
	var c Cursor
	if err := DecodeCursor(raw, &c); err != nil || c.CreatedAt.IsZero() || c.ID == uuid.Nil {
		return 0, nil, ErrBadPageParams
	}
	return limit, &c, nil
}
