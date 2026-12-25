package redis

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

// timedOut is what a command fails with when Redis does not answer in time.
type timedOut struct{}

func (timedOut) Error() string   { return "i/o timeout" }
func (timedOut) Timeout() bool   { return true }
func (timedOut) Temporary() bool { return true }

var _ net.Error = timedOut{}

// rig is a breaker on a clock the test moves, in front of a Redis the test
// answers for.
type rig struct {
	t     *testing.T
	now   time.Time
	reply error
	sent  int
	run   goredis.ProcessHook
}

func newRig(t *testing.T) *rig {
	r := &rig{t: t, now: time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)}
	b := newBreaker(3, 2*time.Second, func() time.Time { return r.now })
	r.run = b.ProcessHook(func(context.Context, goredis.Cmder) error {
		r.sent++
		return r.reply
	})
	return r
}

// command sends one command and reports whether it reached Redis.
func (r *rig) command() (reached bool, err error) {
	r.t.Helper()
	before := r.sent
	cmd := goredis.NewStatusCmd(context.Background(), "ping")
	err = r.run(context.Background(), cmd)
	if err != nil && cmd.Err() == nil && errors.Is(err, ErrUnreachable) {
		r.t.Fatal("a command the breaker held back carries no error of its own")
	}
	return r.sent > before, err
}

func TestTheBreakerStopsAskingARedisThatIsNotThere(t *testing.T) {
	r := newRig(t)
	r.reply = timedOut{}

	// The first three wait out their timeouts, as they must: nothing is known yet.
	for i := 1; i <= 3; i++ {
		if reached, err := r.command(); !reached || !errors.As(err, new(timedOut)) {
			t.Fatalf("command %d: reached=%v err=%v, want it tried and timed out", i, reached, err)
		}
	}
	// After that nobody waits.
	for i := 4; i <= 50; i++ {
		if reached, err := r.command(); reached || !errors.Is(err, ErrUnreachable) {
			t.Fatalf("command %d: reached=%v err=%v, want it failed at once without being sent", i, reached, err)
		}
	}

	t.Run("one command is let through when the rest is over, and no more while Redis stays down", func(t *testing.T) {
		r.now = r.now.Add(2 * time.Second)
		if reached, _ := r.command(); !reached {
			t.Fatal("nothing was tried after the rest period")
		}
		for range 10 {
			if reached, err := r.command(); reached || !errors.Is(err, ErrUnreachable) {
				t.Fatalf("a second command was sent while the trial had just failed: reached=%v err=%v", reached, err)
			}
		}
	})

	t.Run("and when the trial succeeds everything goes through again", func(t *testing.T) {
		r.now = r.now.Add(2 * time.Second)
		r.reply = nil
		for i := range 5 {
			if reached, err := r.command(); !reached || err != nil {
				t.Fatalf("command %d after recovery: reached=%v err=%v", i, reached, err)
			}
		}
	})
}

// What Redis says is not held against it, only its silence. A key that is not
// there, a script that raised an error and a caller who went away are all a
// Redis that is working.
func TestTheBreakerCountsOnlyFailuresToReachRedis(t *testing.T) {
	for name, reply := range map[string]error{
		"no such key":          goredis.Nil,
		"an error reply":       errors.New("WRONGTYPE Operation against a key holding the wrong kind of value"),
		"the caller went away": context.Canceled,
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			r.reply = reply
			for i := range 20 {
				if reached, _ := r.command(); !reached {
					t.Fatalf("command %d was held back after replies of %q", i, reply)
				}
			}
		})
	}

	t.Run("and a good answer between failures starts the count again", func(t *testing.T) {
		r := newRig(t)
		for i := range 20 {
			r.reply = timedOut{}
			if i%3 == 2 {
				r.reply = nil
			}
			if reached, _ := r.command(); !reached {
				t.Fatalf("command %d was held back, though never three failures in a row", i)
			}
		}
	})
}

func TestTheBreakerHoldsBackAWholePipeline(t *testing.T) {
	now := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	b := newBreaker(1, time.Second, func() time.Time { return now })
	sent := 0
	run := b.ProcessPipelineHook(func(context.Context, []goredis.Cmder) error {
		sent++
		return timedOut{}
	})
	batch := func() []goredis.Cmder {
		return []goredis.Cmder{goredis.NewStatusCmd(context.Background(), "set", "a", 1), goredis.NewStatusCmd(context.Background(), "set", "b", 2)}
	}
	_ = run(context.Background(), batch())

	held := batch()
	if err := run(context.Background(), held); !errors.Is(err, ErrUnreachable) || sent != 1 {
		t.Fatalf("second pipeline: err=%v after %d sends, want it held back", err, sent)
	}
	for i, cmd := range held {
		if !errors.Is(cmd.Err(), ErrUnreachable) {
			t.Fatalf("command %d of the held pipeline has err %v", i, cmd.Err())
		}
	}
}
