package storefront

import (
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestMeaningsRemembersTheRecentAndForgetsTheRest(t *testing.T) {
	now := time.Date(2026, time.December, 15, 10, 0, 0, 0, time.UTC)
	m := newMeanings(3, time.Minute, func() time.Time { return now })
	ilish, rohu := []uuid.UUID{uuid.New()}, []uuid.UUID{uuid.New(), uuid.New()}

	if _, known := m.get("ilish"); known {
		t.Fatal("an empty memory knew a query")
	}
	m.put("ilish", ilish)
	m.put("rohu", rohu)
	m.put("nothing sold by that name", nil)
	if got, known := m.get("ilish"); !known || len(got) != 1 || got[0] != ilish[0] {
		t.Fatalf("ilish = %v, %v", got, known)
	}
	// That a query means no fish at all is worth remembering too.
	if got, known := m.get("nothing sold by that name"); !known || len(got) != 0 {
		t.Fatalf("a query with no matches = %v, %v", got, known)
	}

	// A fourth query takes the place of the one unused the longest: rohu,
	// since the other two were just asked for.
	m.put("pabda", nil)
	if _, known := m.get("rohu"); known {
		t.Error("rohu was kept although it was the least recently used")
	}
	for _, query := range []string{"ilish", "nothing sold by that name", "pabda"} {
		if _, known := m.get(query); !known {
			t.Errorf("%q was forgotten", query)
		}
	}

	t.Run("what is remembered goes stale", func(t *testing.T) {
		now = now.Add(time.Minute + time.Second)
		if _, known := m.get("ilish"); known {
			t.Error("a meaning older than the ttl was still served")
		}
		// And once learned again it is fresh again.
		m.put("ilish", rohu)
		if got, known := m.get("ilish"); !known || len(got) != 2 {
			t.Errorf("after relearning: %v, %v", got, known)
		}
	})
}

// However many different things are searched for, the memory holds no more
// than it was sized for.
func TestMeaningsNeverGrowsPastItsSize(t *testing.T) {
	const size = 64
	m := newMeanings(size, time.Hour, time.Now)
	for i := range 10_000 {
		m.put(fmt.Sprintf("made-up query %d", i), nil)
	}
	if m.recent.Len() != size || len(m.byQuery) != size {
		t.Fatalf("holding %d queries in the list and %d in the index, want %d", m.recent.Len(), len(m.byQuery), size)
	}
	// The newest are the ones kept.
	if _, known := m.get("made-up query 9999"); !known {
		t.Error("the most recent query was not kept")
	}
	if _, known := m.get("made-up query 0"); known {
		t.Error("the oldest query was kept")
	}
}
