package storefront

import (
	"container/list"
	"sync"
	"time"

	"github.com/google/uuid"
)

// meanings remembers, for the searches made most recently, which fish each
// one meant. It holds a fixed number of them and forgets the one unused the
// longest to make room, so its size does not depend on what is searched for:
// a flood of made-up queries costs a catalogue lookup each and pushes out
// nothing that is not found again by the next real search for it.
//
// It lives in the process and is not shared between pods. What it saves is a
// query against a catalogue of a few dozen rows, which is not worth a network
// round trip to share.
type meanings struct {
	mu      sync.Mutex
	size    int
	ttl     time.Duration
	now     func() time.Time
	byQuery map[string]*list.Element
	// recent holds *meaning, most recently used first.
	recent *list.List
}

type meaning struct {
	query   string
	fish    []uuid.UUID
	learned time.Time
}

func newMeanings(size int, ttl time.Duration, now func() time.Time) *meanings {
	return &meanings{size: size, ttl: ttl, now: now, byQuery: make(map[string]*list.Element, size), recent: list.New()}
}

// get returns what query was last found to mean, if that is remembered and
// not older than the ttl. The slice is shared: callers must not modify it.
func (m *meanings) get(query string) ([]uuid.UUID, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	el, ok := m.byQuery[query]
	if !ok {
		return nil, false
	}
	known := el.Value.(*meaning)
	if m.now().Sub(known.learned) > m.ttl {
		m.recent.Remove(el)
		delete(m.byQuery, query)
		return nil, false
	}
	m.recent.MoveToFront(el)
	return known.fish, true
}

func (m *meanings) put(query string, fish []uuid.UUID) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if el, ok := m.byQuery[query]; ok {
		el.Value = &meaning{query: query, fish: fish, learned: m.now()}
		m.recent.MoveToFront(el)
		return
	}
	for m.recent.Len() >= m.size {
		oldest := m.recent.Back()
		delete(m.byQuery, oldest.Value.(*meaning).query)
		m.recent.Remove(oldest)
	}
	m.byQuery[query] = m.recent.PushFront(&meaning{query: query, fish: fish, learned: m.now()})
}
