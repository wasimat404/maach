// Package i18n holds the localised-name type shared by the catalogue, inventory
// and order history.
package i18n

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// Locales a name may be given in. English is required everywhere because it is
// the fallback clients show when the user's language is missing.
const (
	English = "en"
	Bengali = "bn"
	Hindi   = "hi"
)

// MaxNameLength is the longest display name, in characters.
const MaxNameLength = 60

var supported = map[string]bool{English: true, Bengali: true, Hindi: true}

// Names is a display name keyed by locale, stored as a JSONB object:
// {"en": "Rohu", "bn": "রুই", "hi": "रोहू"}.
type Names map[string]string

// Value implements driver.Valuer. A nil Names is written as SQL NULL, not as
// the JSON value null: the two are different to Postgres, and queries rely on
// the former (`coalesce(@names, names)` keeps the column when no names are
// given, and a store's names_override is NULL when it has none).
func (n Names) Value() (driver.Value, error) {
	if n == nil {
		return nil, nil
	}
	raw, err := json.Marshal(map[string]string(n))
	if err != nil {
		return nil, fmt.Errorf("i18n: encode names: %w", err)
	}
	return string(raw), nil
}

// ErrInvalidNames is wrapped by every error Normalise returns.
var ErrInvalidNames = errors.New("i18n: invalid names")

// Normalise returns a copy with surrounding whitespace removed and empty
// entries dropped. It fails if a locale is not supported, English is missing,
// or a name is longer than MaxNameLength.
func (n Names) Normalise() (Names, error) {
	out := make(Names, len(n))
	for locale, name := range n {
		if !supported[locale] {
			return nil, fmt.Errorf("%w: unsupported locale %q", ErrInvalidNames, locale)
		}
		name = strings.Join(strings.Fields(name), " ")
		if name == "" {
			continue
		}
		if utf8.RuneCountInString(name) > MaxNameLength {
			return nil, fmt.Errorf("%w: %s name is longer than %d characters", ErrInvalidNames, locale, MaxNameLength)
		}
		out[locale] = name
	}
	if out[English] == "" {
		return nil, fmt.Errorf("%w: an English name is required", ErrInvalidNames)
	}
	return out, nil
}
