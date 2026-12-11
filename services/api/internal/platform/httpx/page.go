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

// Cursor is the keyset position of the last item on a page, for lists ordered
// by (created_at, id) descending.
type Cursor struct {
	CreatedAt time.Time `json:"t"`
	ID        uuid.UUID `json:"id"`
}

// Encode returns the opaque string handed to clients as next_cursor.
func (c Cursor) Encode() string {
	raw, _ := json.Marshal(c) // a struct of time and uuid always marshals
	return base64.RawURLEncoding.EncodeToString(raw)
}

// ErrBadPageParams means ?limit or ?cursor could not be understood.
var ErrBadPageParams = errors.New("httpx: invalid limit or cursor")

// PageParams reads ?limit and ?cursor. A nil cursor means the first page.
func PageParams(r *http.Request) (limit int, cursor *Cursor, err error) {
	limit = DefaultPageLimit
	if raw := r.URL.Query().Get("limit"); raw != "" {
		limit, err = strconv.Atoi(raw)
		if err != nil || limit < 1 || limit > MaxPageLimit {
			return 0, nil, ErrBadPageParams
		}
	}
	if raw := r.URL.Query().Get("cursor"); raw != "" {
		decoded, err := base64.RawURLEncoding.DecodeString(raw)
		if err != nil {
			return 0, nil, ErrBadPageParams
		}
		var c Cursor
		if err := json.Unmarshal(decoded, &c); err != nil || c.CreatedAt.IsZero() || c.ID == uuid.Nil {
			return 0, nil, ErrBadPageParams
		}
		cursor = &c
	}
	return limit, cursor, nil
}

// Page is the envelope of every list response.
type Page[T any] struct {
	Items      []T     `json:"items"`
	NextCursor *string `json:"next_cursor"`
}
