package i18n_test

import (
	"errors"
	"strings"
	"testing"

	"maach/services/api/internal/i18n"
)

func TestNormalise(t *testing.T) {
	got, err := i18n.Names{"en": "  Padma   Ilish ", "bn": "ইলিশ"}.Normalise()
	if err != nil {
		t.Fatalf("Normalise: %v", err)
	}
	if got["en"] != "Padma Ilish" || got["bn"] != "ইলিশ" || len(got) != 2 {
		t.Fatalf("got %v", got)
	}

	// Hindi is the third language a name may be given in.
	got, err = i18n.Names{"en": "Rohu", "bn": "রুই", "hi": " रोहू "}.Normalise()
	if err != nil || got["hi"] != "रोहू" || len(got) != 3 {
		t.Fatalf("with hi: got %v, %v", got, err)
	}

	// A blank Bengali name is the same as not giving one.
	got, err = i18n.Names{"en": "Rohu", "bn": "   "}.Normalise()
	if err != nil || len(got) != 1 {
		t.Fatalf("blank bn: got %v, %v", got, err)
	}

	// Sixty Bengali characters are 180 bytes; the limit counts characters.
	if _, err := (i18n.Names{"en": "Rohu", "bn": strings.Repeat("ই", i18n.MaxNameLength)}).Normalise(); err != nil {
		t.Errorf("name at the limit rejected: %v", err)
	}

	invalid := map[string]i18n.Names{
		"no english":         {"bn": "রুই"},
		"blank english":      {"en": " ", "bn": "রুই"},
		"unsupported locale": {"en": "Rohu", "ta": "ரோகு"},
		"too long":           {"en": strings.Repeat("a", i18n.MaxNameLength+1)},
		"nil":                nil,
	}
	for name, names := range invalid {
		if _, err := names.Normalise(); !errors.Is(err, i18n.ErrInvalidNames) {
			t.Errorf("%s: err = %v, want ErrInvalidNames", name, err)
		}
	}
}

func TestNormaliseDoesNotModifyItsReceiver(t *testing.T) {
	in := i18n.Names{"en": " Rohu "}
	if _, err := in.Normalise(); err != nil {
		t.Fatal(err)
	}
	if in["en"] != " Rohu " {
		t.Fatalf("receiver changed to %q", in["en"])
	}
}
