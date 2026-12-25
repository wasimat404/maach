# Architecture audit

Audited 2026-12-25 at `main` after pull request 42, with the fixes of pull
request 43 applied where a finding says "fixed". Four independent reviews of
the code (security, database, scalability and failure handling, web front
end), then load, failure and integrity tests on one machine. What was run and
what it showed is in `PERFORMANCE_REPORT.md`; this file is what the system is,
where it is weak, and what was done about it.

Every finding has a status:

- **Fixed**: changed, with a test that fails without the change.
- **Open**: not changed. The reason and what it needs are given.
- **Owner**: cannot be closed by code; it needs a decision, a credential or
  an account from the owner.

## The five launch blockers

These are what stand between the code as it is and a public launch, in order.

1. **There is nowhere to run it.** The repository has no container image, no
   infrastructure definition, no deployment, no backups, no dashboards and no
   alerts. Everything below was measured on one 6-processor machine. None of
   the scale claims in `docs/PLAN.md` can be tested until there is an
   environment like production to test on. *Owner: needs the AWS account.*
2. **Customers cannot pay online.** Razorpay is in the plan and in the
   schema (`payment_method`, `payment_status`, the `created` and
   `payment_failed` statuses) and nowhere in the code. Cash on delivery is
   the only way to pay, and there are no refunds because no money is ever
   held. *Owner: needs Razorpay test keys; then about a milestone of work
   (order creation, webhook with signature check and deduplication, refunds,
   reconciliation).*
3. **Sign-in codes have never been sent by the real provider.** The MSG91
   client exists and is unit tested against a fake; no real SMS has ever
   been sent. Every test signs in through a mail catcher. DLT template
   approval in India takes days. *Owner: needs the MSG91 key and template.*
4. **Capacity at the target is unproven, and the first limits are known.**
   The largest thing measured is 3,000 concurrent sessions on a shared
   machine. Measured limits: about 1,900 read requests a second for each
   2-processor API process; a 14-connection database pool that was already
   queueing at 370 mixed requests a second; and a connection budget (20 per
   API process, 14 per worker) that passes a default Postgres's limit at five
   processes. *Open: needs blocker 1, then the tests in `TEST_PLAN.md`.*
5. **Nobody is told when it breaks.** Until pull request 43 the API had no
   metrics at all. It now serves them, but nothing scrapes them, nothing
   alerts, and there is no on-call. *Open: needs blocker 1.*

Three things that were blockers when the audit began and are fixed:

- Search and the home screen cost 20 to 27 ms of processor time a request
  and put every endpoint's 95th percentile over a second at 1,000 sessions.
- Past its capacity the API collapsed instead of degrading.
- A regular order's day could be announced to the customer as "not placed"
  while the shop was cutting the fish.

## What the system is

| Part | What it is |
|---|---|
| API | One Go service (`services/api`): chi, pgx, sqlc, goose, zap. Stateless. 77 operations under `/v1`, probes at the root. |
| Worker | The same binary, `api worker`: times out orders a shop has not answered, places regular orders each minute, sweeps expired sessions, sends web push. |
| Web | One Next.js 15 app (`apps/web`), three route groups: customer, shop (`/vendor`), admin. Installable; a service worker that caches only an offline page. |
| Database | Postgres 16 with PostGIS. 25 migrations, all reversible. Two pools per API process: 14 connections for everything, 6 read-only for public browsing (a replica, when there is one). |
| Redis | Sign-in codes, rate limits, the storefront cache, the push queue (asynq), and pub/sub for live order updates. |
| Files | Two private S3 buckets: shop documents (KYC), review and issue photographs. Uploads go from the browser to the bucket on presigned URLs. |
| Outside services | MSG91 (sign-in codes), web push providers, S3. Nothing else: no payment provider, no delivery partner, no maps. |

Delivery is by the shop itself. There is no rider, no dispatch and no
delivery partner integration; "out for delivery" is a button the shop
presses.

## Findings

Severity is about a public launch at the stated scale. Paths are from the
repository root.

### Critical

| # | Finding | Status |
|---|---|---|
| A1 | **Every search and browse request fetched and decoded a 400 to 700 kB cache entry.** `sf3:browse:<cell>:<category>` held every listing of every shop near a map cell, stored once per cell and category. Measured: 20 ms (search) and 27 ms (home screen) of processor per request against 1.4 ms for the nearby list; 1,000 sessions put every endpoint's p95 over a second. | **Fixed** (PR 42). Kept once per shop; a process keeps decoded copies (`internal/platform/redis/local.go`). Now 2 ms and 6 ms; Redis 22 MB for the whole test city where 81 cells took 45 MB. |
| A2 | **No load shedding.** Offered more than it could answer, a 2-processor API went from 1,000 requests a second answered in a second to a few hundred a second answered in 20 to 30. | **Fixed** (PR 43). `httpx.Shed`: past 64 requests in flight per processor the next is refused at once. Same test: 1,900 a second at p95 150 ms under double the load. |
| A3 | **No deployment, no infrastructure, no backups.** | **Owner.** See blocker 1. |
| A4 | **No online payment or refunds.** | **Owner.** See blocker 2. |

### High

| # | Finding | Status |
|---|---|---|
| A5 | **A rush on one fish queued inside the database.** Never oversold, but 5,000 buyers for 40 kg waited up to 20 s for "sold out", each holding one of 14 pool connections, so nobody could order anywhere. `internal/orders/service.go` | **Fixed** (PR 42). Lock-free refusal on a shared quarter-second read (`glance.go`), and a per-shop queue in memory (`counter.go`). Instant burst: last answer at 4 s. Over ten seconds: p95 48 ms. |
| A6 | **A regular order's day recorded and announced as skipped though placed.** `internal/orders/regular.go` | **Fixed** (PR 42). |
| A7 | **Redis was a hard dependency in practice.** Library-default timeouts (12 s or more per call when Redis hangs), and `/readyz` failed without Redis, taking every process out of service for something each can do without. | **Fixed** (PR 43). 1 s timeouts, a circuit breaker, readiness "degraded" but in service. Measured with Redis stopped and frozen: one slow request, then normal. |
| A8 | **No request deadline.** A slow dependency held requests until the client gave up. | **Fixed** (PR 43). 10 s; 503 `busy` with `Retry-After` for a timeout, a lock wait, or an unreachable Postgres or Redis. |
| A9 | **No metrics, tracing or profiling**, and the access log is sampled under load. | **Partly fixed** (PR 43): metrics and profiler on `METRICS_ADDR`. **Open:** tracing; nothing scrapes or alerts yet. |
| A10 | **The database connection budget.** 20 per API process and 14 per worker. `docs/PLAN.md` answers with PgBouncer in transaction mode, which the pool as written does not fit: `statement_timeout` and `default_transaction_read_only` are sent as startup parameters (rejected, or silently dropped), and pgx's default uses named prepared statements. `internal/platform/db/db.go` | **Open.** Needs the infrastructure to test against. Do: set both by `ALTER ROLE`, choose the query mode on purpose, and run the test suite through the pooler. |
| A11 | **The main pool is the first application-side limit.** 14 connections carry orders, signed-in reads, token refresh and stream polling. At 370 mixed requests a second it queued 13,271 times in 160,378 acquires. | **Open.** Pool size is a constant; make it a setting and size it from the metric now exported (`maach_db_pool_waits_total`). |
| A12 | **Sign-in limits are shared by everyone behind one address**: 20 codes an hour per address, where Indian carriers put hundreds of phones behind one. A launch-day surge on one carrier would lock people out. The limits are the handoff's (section 6). | **Owner.** Recommend 20 a minute per address with the per-number and global limits kept. |
| A13 | **Deadlock between placing and declining one customer's orders** (`LockUser ... FOR UPDATE` against foreign-key checks). One side got a 500 after a second. | **Fixed** (PR 43). |
| A14 | **A committed order could be answered as a failure** when the request ended between the commit and reading the order back. | **Fixed** (PR 43). |

### Medium

| # | Finding | Status |
|---|---|---|
| A15 | **Shutdown closed the door at once.** Requests arriving during a rollout were refused. | **Fixed** (PR 43): "not ready", then `SHUTDOWN_DELAY`, then close. |
| A16 | **The shop's stock edit overwrote concurrent orders.** `PATCH /v1/vendor/items/{id}` set an absolute figure, and the shop's form sends every field on every save. A shop that saw 2 kg, sold 1.5 kg meanwhile, and saved "3 kg" after a delivery of 1 kg showed 1.5 kg that did not exist; a shop that only changed a price put the old stock back. It was the one way left to sell fish that is not there. | **Fixed** (PR 43). The form sends the stock it was showing (`stock_seen_grams`); a figure typed from a stale one is refused with the true one (409 `stock_changed`), and an untouched one is left as it truly is. |
| A17 | **Orders stuck after "accepted" hold the customer's three slots for ever.** Only `placed` times out. A shop that delivers and never presses the button leaves the order open; after three, that customer cannot order. `internal/orders/machine.go` | **Open.** A product decision: let the customer confirm receipt, or close orders untouched for a day. |
| A18 | **Admin order list with a filter reads every order.** No index leads with `status`; the "open problems" filter is an `EXISTS` evaluated while walking all orders. | **Open.** See `DATABASE_AUDIT.md`. |
| A19 | **Each open order stream polls the database every 15 s** whatever Redis delivers: 10,000 streams are 670 queries a second on the main pool. `internal/orders/stream.go` | **Open.** Poll once a minute while pub/sub is healthy. |
| A20 | **Rotated sessions are kept 30 days**, and the web app refreshes on every page load. Tens of millions of rows at scale. | **Open.** Delete revoked rows after a day. |
| A21 | **The worker is one loop.** A large batch of regular orders delays order timeouts, and a failing order ends a timeout sweep early. `cmd/api/worker.go` | **Open.** Separate the duties; claim with `FOR UPDATE SKIP LOCKED`. |
| A22 | **Review and issue photographs were processed before any limit was checked.** A submission naming two real photos and one missing key cost two decodes and was refused, as often as the account's request limit allowed. `internal/orders/photos.go` | **Fixed** (PR 43). Twenty submissions with photographs an hour per person, counted before anything is read; fails closed. |
| A23 | **Responses are not compressed** and the home screen's answer is about 150 kB. | **Open.** At the load balancer or CDN when there is one. |
| A24 | **One Redis for a cache that may be evicted and state that must not be** (sign-in codes, limits, the push queue). | **Open.** Two instances, at infrastructure time. |
| A25 | **The home, explore and shop screens show a skeleton until 220 kB of script has run**, then fetch. All 30 pages render per request (a consequence of the nonce in the content policy). | **Open.** See `FEATURE_GAP_ANALYSIS.md`. |
| A26 | **Web: a bad connection signed people out, emptied carts, ordered twice and showed blank screens.** Seven separate defects. | **Fixed** (PR 43). |

### Low

Listed in `DATABASE_AUDIT.md` and `SECURITY_AUDIT.md`: migration 3's Down
drops PostGIS; the order machine is enforced in Go, not also in SQL; three
unused indexes; no retention for notifications and order history; S3 calls
with no timeout; approving a shop is not tied to the documents the admin saw.

## What was checked and found sound

So that "audited" means something:

- **Stock cannot be oversold by ordering.** A conditional `UPDATE ... WHERE
  stock_grams >= $n` inside the order's transaction, rows locked in id order,
  backed by `CHECK (stock_grams >= 0)`. Confirmed by 5,000 simultaneous
  buyers for 40 kg, ten runs: 40 orders every time.
- **One press is one order.** `UNIQUE (customer_id, idempotency_key)` with a
  fingerprint of the request; a concurrent duplicate waits and gets the same
  order. Confirmed: 601 triple-sent requests, 601 orders.
- **Prices come from the database.** No price in any request; totals in
  integer paise with `CHECK (total = parts)`; an order is refused if the
  total moved since the customer saw it.
- **No confirmed order is lost.** The API was killed with SIGKILL during
  checkout: 838 orders confirmed to clients, 838 in the database.
- **Every list is cursor-paginated on an index**, and no list endpoint issues
  a query per row.
- **The order machine has one writer**, under a row lock, with the history
  row in the same transaction and a trigger that refuses to change history.
- **Authorization is checked per object on every route** (see
  `SECURITY_AUDIT.md`).

## Recommended order of work

1. Infrastructure (blocker 1), with the pooler question (A10) settled on day
   one and the load tests of `TEST_PLAN.md` run before anything else is built
   on it.
2. MSG91 end to end with a real number (blocker 3).
3. Online payment (blocker 2), unless the owner decides to launch on cash.
4. A17, which is the way left for the business to be wrong about an
   order: nothing closes one the shop forgot to mark delivered.
5. Alerts on the metrics (blocker 5) and the runbook's first drill.
6. The rest of the Medium list.
