// Package db owns the Postgres connection pool and schema migrations.
package db

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	// DefaultMainConns and DefaultBrowseConns are what an API process opens
	// when it is told nothing else: twenty in all (handoff section 8), six of
	// them set aside for public browsing. Browsing answers from Redis and only
	// reaches Postgres on a cache miss, so it needs few; the point of the split
	// is the other fourteen, which a flood of searches can then never take
	// away from orders and payments.
	DefaultMainConns   = 14
	DefaultBrowseConns = 6
	// DefaultWorkerConns is what a worker opens. Its duties run a statement at
	// a time each; the rest is for sending notifications on, which reads a
	// person's subscriptions and lets go before it calls anyone.
	DefaultWorkerConns = 10
	// MaxPoolConns is the most any one pool may be set to. Past this the
	// answer is another process, not a bigger pool.
	MaxPoolConns = 200
	// StatementTimeout bounds every statement issued through either pool.
	StatementTimeout = 5 * time.Second
)

// Options describe one pool.
type Options struct {
	URL string
	// Name is what the pool's connections call themselves
	// (application_name), which is how they are told apart in pg_stat_activity.
	Name string
	// MaxConns is the most connections the pool opens.
	MaxConns int32
	// ReadOnly makes every transaction on the pool read-only, so a query that
	// writes fails on a developer's machine exactly as it would on a replica.
	ReadOnly bool
	// Pooled says that URL leads to a connection pooler in transaction mode
	// (PgBouncer) and not to Postgres itself. See settle.
	Pooled bool
}

// Open creates the pool the application reads and writes through, at its
// default size, and verifies connectivity.
func Open(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	return OpenWith(ctx, Options{URL: databaseURL, Name: "maach-api", MaxConns: DefaultMainConns})
}

// OpenBrowse creates the pool that serves public browsing: nearby stores, a
// store's page, search. In production it points at a read replica; without one
// it points at the primary and still keeps browsing in its own lane.
func OpenBrowse(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	return OpenWith(ctx, Options{URL: databaseURL, Name: "maach-api-browse", MaxConns: DefaultBrowseConns, ReadOnly: true})
}

// OpenWith creates a pool and verifies both that the database answers and
// that the settings every statement relies on are in force.
func OpenWith(ctx context.Context, o Options) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(o.URL)
	if err != nil {
		return nil, fmt.Errorf("db: parse url: %w", err)
	}
	if o.MaxConns < 1 || o.MaxConns > MaxPoolConns {
		return nil, fmt.Errorf("db: a pool of %d connections: must be 1 to %d", o.MaxConns, MaxPoolConns)
	}
	cfg.MaxConns = o.MaxConns
	cfg.MaxConnIdleTime = 5 * time.Minute
	cfg.MaxConnLifetime = time.Hour
	// Connections opened together at start-up would otherwise all reach an
	// hour old together, and every process would reconnect in the same second.
	cfg.MaxConnLifetimeJitter = 5 * time.Minute
	cfg.ConnConfig.RuntimeParams["application_name"] = o.Name
	if !o.Pooled {
		for name, value := range sessionSettings(o.ReadOnly) {
			cfg.ConnConfig.RuntimeParams[name] = value
		}
	}

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("db: create pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("db: ping: %w", err)
	}
	if err := settled(ctx, pool, o); err != nil {
		pool.Close()
		return nil, err
	}
	return pool, nil
}

// sessionSettings are the three settings every statement of ours is written
// to run under.
//
// statement_timeout: nothing may hold a connection for longer than
// StatementTimeout.
//
// plan_cache_mode: plan every statement for the values it is run with. pgx
// prepares each statement once, and after five runs Postgres may stop
// planning it afresh and keep one plan for all values. The lists here are
// written with optional filters, "(@status IS NULL OR status = @status)", and
// a keyset, "(@before IS NULL OR (created_at, id) < @before)". Planned for the
// values at hand, each of those is an index condition or nothing. Planned
// once for every possible value, neither can be, and the list is read by
// walking the index from the top and discarding rows: measured on a million
// orders, a deep page that reads 56 buffers when planned for its values read
// 870,000 under the kept plan. Planning costs well under a millisecond a
// statement; the kept plan could cost seconds.
//
// default_transaction_read_only: the browse lane never writes.
func sessionSettings(readOnly bool) map[string]string {
	settings := map[string]string{
		"statement_timeout": strconv.FormatInt(StatementTimeout.Milliseconds(), 10),
		"plan_cache_mode":   "force_custom_plan",
	}
	if readOnly {
		settings["default_transaction_read_only"] = "on"
	}
	return settings
}

// ErrUnsettled means a pool's connections do not have the settings the
// application relies on.
var ErrUnsettled = errors.New("db: the session settings the application relies on are not in force")

// settled checks that the session settings are what they must be, on a
// connection of the pool as the application will use it.
//
// Directly connected, we ask for them when each connection starts, and this
// check only confirms it. Through a transaction pooler it is the whole
// defence. A pooler hands each transaction to whichever server connection is
// free, so nothing a client sets on "its" connection stays put, and PgBouncer
// either rejects start-up settings it does not track or, told to ignore them,
// drops them without a word. The five-second limit, the read-only lane and
// the plan mode would all be off and nothing would say so. So behind a
// pooler they are set where every server connection picks them up, on the
// database role (deploy/postgres/roles.sql), and a process that finds them
// missing refuses to start.
func settled(ctx context.Context, pool *pgxpool.Pool, o Options) error {
	var timeout, planMode, readOnly string
	err := pool.QueryRow(ctx, `
		SELECT current_setting('statement_timeout'),
		       current_setting('plan_cache_mode'),
		       current_setting('default_transaction_read_only')`,
	).Scan(&timeout, &planMode, &readOnly)
	if err != nil {
		return fmt.Errorf("db: read session settings: %w", err)
	}
	var wrong []string
	// Postgres reports the timeout in the largest unit that divides it.
	if timeout != fmt.Sprintf("%ds", int(StatementTimeout.Seconds())) {
		wrong = append(wrong, fmt.Sprintf("statement_timeout is %q, want %s", timeout, StatementTimeout))
	}
	if planMode != "force_custom_plan" {
		wrong = append(wrong, fmt.Sprintf("plan_cache_mode is %q, want force_custom_plan", planMode))
	}
	if want := onOff(o.ReadOnly); readOnly != want {
		wrong = append(wrong, fmt.Sprintf("default_transaction_read_only is %q, want %q", readOnly, want))
	}
	if len(wrong) == 0 {
		return nil
	}
	hint := ""
	if o.Pooled {
		hint = "; behind a pooler they are set on the database role, see deploy/postgres/roles.sql"
	}
	return fmt.Errorf("%w (pool %s): %s%s", ErrUnsettled, o.Name, strings.Join(wrong, ", "), hint)
}

func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

// Room is how many connections a server allows and how many of them are kept
// back for its administrators.
type Room struct {
	MaxConnections int
	Reserved       int
}

// Usable is how many connections applications can open between them.
func (r Room) Usable() int { return r.MaxConnections - r.Reserved }

// ServerRoom asks the server how many connections it allows.
func ServerRoom(ctx context.Context, pool *pgxpool.Pool) (Room, error) {
	var room Room
	err := pool.QueryRow(ctx, `
		SELECT current_setting('max_connections')::int,
		       current_setting('superuser_reserved_connections')::int
		         + coalesce(current_setting('reserved_connections', true), '0')::int`,
	).Scan(&room.MaxConnections, &room.Reserved)
	if err != nil {
		return Room{}, fmt.Errorf("db: read max_connections: %w", err)
	}
	return room, nil
}

// ErrOverBudget means one process is set to open more connections than a
// server shared with other processes can spare.
var ErrOverBudget = errors.New("db: the pools ask for more connections than the server can spare")

// WithinBudget reports whether a process that may open want connections fits
// a server with this much room, and how many such processes the server holds.
//
// One process may take at most half of what the server allows. A deployment
// always has at least two of everything, and during a release briefly twice
// that, so a process sized to more than half cannot be run the way it will be
// run. Finding that out here is better than finding it out as "too many
// clients already" when the second one starts.
func WithinBudget(want int, room Room) (processes int, err error) {
	usable := room.Usable()
	if want*2 > usable {
		return 0, fmt.Errorf("%w: %d wanted, %d usable (max_connections %d, %d reserved); one process may take at most half",
			ErrOverBudget, want, usable, room.MaxConnections, room.Reserved)
	}
	return usable / want, nil
}
