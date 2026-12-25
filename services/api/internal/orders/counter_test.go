package orders

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestACounterServesOnlySoManyAtOnce(t *testing.T) {
	c := newCounters()
	store := uuid.New()
	const customers = 200

	var inside, most atomic.Int32
	var wg sync.WaitGroup
	for range customers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			leave, err := c.step(context.Background(), store)
			if err != nil {
				t.Error(err)
				return
			}
			n := inside.Add(1)
			for {
				seen := most.Load()
				if n <= seen || most.CompareAndSwap(seen, n) {
					break
				}
			}
			time.Sleep(time.Millisecond)
			inside.Add(-1)
			leave()
		}()
	}
	wg.Wait()

	if got := most.Load(); got != atOneCounter {
		t.Fatalf("at most %d were served at once, want exactly the %d places to have been used", got, atOneCounter)
	}
	// Nothing is kept for a store nobody is ordering from.
	if len(c.queues) != 0 {
		t.Fatalf("%d counters left standing after everyone went home", len(c.queues))
	}
}

func TestOneStoresQueueDoesNotHoldUpAnother(t *testing.T) {
	c := newCounters()
	busy, quiet := uuid.New(), uuid.New()
	for range atOneCounter {
		if _, err := c.step(context.Background(), busy); err != nil {
			t.Fatal(err)
		}
	}

	served := make(chan struct{})
	go func() {
		leave, err := c.step(context.Background(), quiet)
		if err == nil {
			leave()
			close(served)
		}
	}()
	select {
	case <-served:
	case <-time.After(2 * time.Second):
		t.Fatal("a customer at a quiet store waited behind the queue at a busy one")
	}
}

func TestACustomerWhoGivesUpLeavesTheQueue(t *testing.T) {
	c := newCounters()
	store := uuid.New()
	var leaves []func()
	for range atOneCounter {
		leave, err := c.step(context.Background(), store)
		if err != nil {
			t.Fatal(err)
		}
		leaves = append(leaves, leave)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := c.step(ctx, store); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want the context's", err)
	}

	// Their going frees nothing they never held: the counter is still full,
	// and empties only as those being served leave.
	for _, leave := range leaves {
		leave()
	}
	if len(c.queues) != 0 {
		t.Fatalf("%d counters left standing", len(c.queues))
	}
	// And it can be stood at again.
	leave, err := c.step(context.Background(), store)
	if err != nil {
		t.Fatal(err)
	}
	leave()
}
