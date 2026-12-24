package catalog

import (
	"errors"
	"strings"
	"testing"
)

func TestNormaliseQuery(t *testing.T) {
	for raw, want := range map[string]string{
		"rohu":           "rohu",
		"  Rohu  ":       "rohu",
		"Bombay   Duck":  "bombay duck",
		"rui mach":       "rui",
		"Rui Maach":      "rui",
		"fish koi":       "koi",
		"koi macher":     "koi",
		"ইলিশ মাছ":       "ইলিশ",
		"रोहू मछली":      "रोहू",
		"seer fish":      "seer",
		"fish":           "fish",       // nothing else to search for
		"mach maach":     "mach maach", // still nothing else
		"macher":         "macher",
		"a fish":         "a fish", // what is left would be too short to search
		"catfish":        "catfish",
		"machine":        "machine", // only whole words
		"fish fish rohu": "rohu",
	} {
		got, err := NormaliseQuery(raw)
		if err != nil || got != want {
			t.Errorf("NormaliseQuery(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}

	for _, short := range []string{"", " ", "r", " r "} {
		if _, err := NormaliseQuery(short); !errors.Is(err, ErrQueryTooShort) {
			t.Errorf("NormaliseQuery(%q): %v, want ErrQueryTooShort", short, err)
		}
	}
	// "কই" is two letters and a whole fish.
	if got, err := NormaliseQuery("কই"); err != nil || got != "কই" {
		t.Errorf("NormaliseQuery(কই) = %q, %v", got, err)
	}

	long, err := NormaliseQuery(strings.Repeat("ই", 100))
	if err != nil || len([]rune(long)) != maxQueryLength {
		t.Errorf("a long query is cut to %d characters, got %d (%v)", maxQueryLength, len([]rune(long)), err)
	}
}
