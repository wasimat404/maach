package main

import (
	"net/url"
	"testing"
)

// spellings is what people type when they want each fish: its Bengali name
// in Roman letters the several ways that is done, the same with "mach" or
// "fish" after it, the Hindi and English names, and the slips of a thumb. It
// was collected by trying each against the search; every one of them has to
// bring its fish up first.
//
// When a spelling is found that does not, it is added here and the catalogue
// is given an alias for it (see migration 23), or the search is changed.
var spellings = map[string][]string{
	"ilish":         {"hilsa", "hilsha", "ilsha", "illish", "elish", "ilis", "eelish", "hilsa fish", "ইলিশ", "हिलसा", "इलिश", "padma ilish"},
	"rohu":          {"rui", "rui mach", "rohu fish", "ruhi", "rohi", "rahu", "रोहु", "রুই মাছ", "roho"},
	"katla":         {"catla", "katol", "katal", "katla mach", "कतला", "কাতল"},
	"bhetki":        {"vetki", "bekti", "bhekti", "betki", "bhetki fillet", "barramundi", "भेटकी", "bhetkee"},
	"pabda":         {"pabdha", "pabda mach", "pafda", "pabada"},
	"pomfret":       {"pomplet", "pamplet", "pomphret", "pomfrat", "paplet", "rupchanda", "पापलेट"}, //nolint:misspell // misspelt on purpose, like the rest
	"tangra":        {"tengra", "tangda", "tyangra", "tengara"},
	"golda-chingri": {"golda", "galda chingri", "golda prawn", "scampi", "golda chingdi"},
	"tiger-prawn":   {"bagda", "bagda chingri", "tiger prawns", "tiger shrimp", "bagda prawn"},
	"koi":           {"koi mach", "kawai", "koi fish"},
	"magur":         {"magur mach", "mangur", "magoor", "magur fish"},
	"boal":          {"boyal", "boal mach", "bowal"},
	"aar":           {"aar mach", "ayre", "aar fish", "arh"},
	"chitol":        {"chital", "chitol mach", "chetol"},
	"parshe":        {"parse", "parshey", "parshe mach", "pashe"},
	"topse":         {"topshe", "tapsi", "topsey", "topse fry"},
	"mourala":       {"morola", "mourola", "mola", "maurala"},
	"lote":          {"loitta", "lotte", "bombay duck", "bombil", "lotey"},
	"shol":          {"sol", "shol mach", "shoal"},
	"shingi":        {"singi", "singhi", "shingi mach", "shinghi"},
	"puti":          {"punti", "puthi", "puti mach"},
	"crab":          {"kankra", "kakra", "crabs", "kekda", "केकड़ा"},
	"surmai":        {"surmayi", "seer fish", "surmai fish", "king fish"},
	"mackerel":      {"bangda", "bangra", "mackrel", "makrel"},
	"tilapia":       {"telapia", "tilapiya", "tilapia fish", "tilapya"},
	"pangas":        {"pangash", "basa", "pangus", "pangas mach"},
	"kajri":         {"kajoli", "kajuli", "kajli"},
	"bata":          {"bata mach", "bata fish"},
	"mrigal":        {"mrigel", "mirgel", "mrigal mach", "mirka"},
	"sardine":       {"sardines", "khoira", "mathi", "sardin"},
	"tuna":          {"tuna fish", "toona"},
	"gurjali":       {"rawas", "gurjaoli", "indian salmon", "salmon"},
	"kucho-chingri": {"kucho chingri", "kuncho", "small prawn", "choto chingri"},
	"charapona":     {"chara pona", "charapona mach", "baby rohu"},
}

func TestTheSpellingsPeopleType(t *testing.T) {
	a := newApp(t)
	tried := 0
	for want, typed := range spellings {
		for _, query := range typed {
			tried++
			got := a.fishSlugs("limit=5&q=" + url.QueryEscape(query))
			if len(got) == 0 || got[0] != want {
				t.Errorf("q=%q: first result %v, want %s", query, got, want)
			}
		}
	}
	if tried < 150 {
		t.Fatalf("only %d spellings were tried", tried)
	}
}
