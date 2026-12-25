# Next implementation roadmap

Written 2026-12-25 against `main` at `4a3c05e` (pull requests 42 to 44
merged). It follows the launch audit in this directory and does not repeat
it: every finding below was looked up again in the code as it stands, and
the ones the audit already closed are listed once, at the end, so nobody
reopens them.

How to read a finding:

- **Where**: the file and function.
- **Now**: what the code does today.
- **Impact**: what that costs.
- **Evidence**: how it is known (a line of code, a measurement in
  `evidence/`, or a test).
- **Change**: the smallest reliable fix.
- **Verified by**: the test that must fail before the change and pass after.

Priorities: **P0** blocks taking money or a public launch. **P1** is what a
fish business needs to run day to day. **P2** is quality of experience and
operations. **P3** is tidiness.

A status is added to each finding as its pull request merges. Nothing here
is "done" because it is written down.

## Decisions taken by default

The handoff's rule is "ask once, then proceed with the stated default".
These are the defaults this roadmap proceeds on. Each is recorded in
`docs/DECISIONS.md` when the work that depends on it merges, and each can be
changed by the owner without rework elsewhere unless noted.

| # | Question | Default taken | Why |
|---|---|---|---|
| Q1 | Where does it run? | AWS, `ap-south-1`: ECS on Fargate, RDS for PostgreSQL (Multi-AZ, point-in-time recovery), ElastiCache for Redis, S3, an Application Load Balancer. **Not EKS.** | `docs/PLAN.md` names EKS, Helm and Argo CD. The measurements do not ask for them: one 2-processor process answers 1,900 reads a second, so the arithmetic for the stated target is about ten processes. Fargate runs ten processes without a cluster to operate. |
| Q2 | A connection pooler? | **None at launch.** PgBouncer in transaction mode is supported and tested, for the day it is needed. | Ten processes at 20 connections are 200; a `db.m6g.large` allows about 900. The pooler solves a problem the sizing does not have yet, and is one more thing to fail. |
| Q3 | What is commission charged on? | The goods (fish and cutting), at the shop's `commission_bps`, not the delivery fee. | The shop delivers; the fee is its cost. |
| Q4 | Unpaid online orders | Hold the fish for 15 minutes, then fail the order and give it back. | Handoff section 5. |
| Q5 | Sign-in limits | Per address: 20 unredeemed codes an hour (a code that is used gives its place back) and 300 an hour in all. Per number: 5 an hour, 10 a day, with a separate allowance for a device that has signed in as that number before. The global ceiling stays. | A12 and S3: the handoff's 20 an hour per address locks out a carrier's worth of people; raising it alone would open the door to SMS pumping. |
| Q6 | Admin second factor | TOTP (RFC 6238), enrolled from the command line by whoever grants the admin, required for every `/v1/admin` call. | S11. Enrolment by someone with infrastructure access means a stolen phone number alone is never an admin. |
| Q7 | Orders the shop never finishes | Never marked delivered by a timer. Late orders are escalated: the shop is nudged, then the customer is asked, then an admin decides. An escalated order stops counting against the customer's three open orders. | A17, and the instruction to prefer evidence over auto-delivery. |
| Q8 | Who delivers? | Each shop chooses: its own delivery (today's behaviour, the default) or the platform's riders. A partner integration is designed for and not built. | Not every shop should be forced onto riders the platform does not have yet. |
| Q9 | Final weight | The shop records the packed weight of each line. The bill follows it down freely and up by at most 10% of the line; more needs the customer's yes. | G3. |
| Q10 | Contrast | The muted and status text colours are darkened to meet WCAG AA, hue kept. | G21. The approved palette's own values fail; this is the smallest change that passes. Needs the design owner's eye afterwards. |

## What is blocked, and by what

| Blocked | Needs | What is done meanwhile |
|---|---|---|
| Creating any cloud resource; load above 3,000 sessions on separate generators; multi-hour soak; failover; restore on RDS; cost figures | A cloud account and a budget (approval is required before any spend) | Images, infrastructure definitions validated offline, alerts and dashboards exercised on a local Prometheus, backup and restore drilled on a local Postgres, the runbook |
| A payment through Razorpay's sandbox; a webhook delivered by Razorpay | Test keys, and a public URL for the webhook | The full lifecycle against a local server that implements Razorpay's documented contract (signatures included); the sandbox run is marked NOT TESTED with the exact steps |
| A real SMS | MSG91 key and DLT template | Unchanged: tested against a fake |
| A mapping provider for rider ETA | A key and a choice of provider | No ETA is shown. Distance-based assignment uses PostGIS, which is real |

## P0-A. Infrastructure and scalability

### N1 (P0). The pool sizes are constants, and the budget is unchecked
- **Where**: `services/api/internal/platform/db/db.go`, `Open`, `OpenBrowse`; `cmd/api/worker.go`, `work`.
- **Now**: `MaxConns = 20`, `BrowseConns = 6`, compiled in. A worker opens the same 14-connection main pool though it runs one loop. Nothing compares what the processes will ask for with what the server allows.
- **Impact**: the first application-side limit measured. Tuning it means a release. A deployment can be scaled past `max_connections` and find out when connections are refused.
- **Evidence**: `evidence/journeys-3000-six-minutes.txt`: 13,271 of 160,378 acquisitions waited. Audit findings A10, A11, D8, D9.
- **Change**: `DB_MAX_CONNS`, `DB_BROWSE_CONNS` and `DB_WORKER_CONNS` settings with today's values as defaults (4 for the worker); at start-up, read `max_connections` and refuse to start if this one process asks for more than half of it, log the share otherwise.
- **Verified by**: config tests for the settings and their bounds; a test that opens a pool against a server and checks the refusal.

### N2 (P0). The pools do not fit a transaction pooler
- **Where**: `db.go`, `open`; `internal/platform/db/migrate.go`.
- **Now**: `statement_timeout`, `plan_cache_mode` and `default_transaction_read_only` are sent as start-up parameters, which PgBouncer rejects unless told to ignore them, in which case they are silently not applied. Migrations take a session advisory lock, which a transaction pooler does not hold.
- **Impact**: behind a pooler the 5 s statement limit, the read-only browse lane and the plan mode would all be off without an error.
- **Evidence**: `DATABASE_AUDIT.md`, D8. To be measured in this work, not assumed.
- **Change**: a `DATABASE_POOLING=transaction` mode that sends no start-up parameters, expects them on the database roles (`deploy/postgres/roles.sql`), and **checks at start-up that each is in force**, refusing to start otherwise. `DATABASE_MIGRATE_URL` for the direct connection migrations need. PgBouncer 1.21 or later with `max_prepared_statements`, so pgx keeps its prepared statements.
- **Verified by**: the whole Go suite run through PgBouncer in transaction mode (`make test-pooled`, and a CI job); a test that the start-up check refuses a role without the settings.

### N3 (P0). There is nothing to deploy
- **Where**: the repository: no `Dockerfile`, no infrastructure definition, no environment separation.
- **Now**: the API is a binary built by hand; the web app is `next start` on a laptop.
- **Impact**: launch blocker 1 of the audit.
- **Change**: two images (API and worker from one; web), built in CI, run as non-root with a read-only root. Terraform for Q1 under `deploy/terraform`, one module and three environments (`dev`, `staging`, `production`) with separate state, accounts or at least separate networks, databases, buckets and secrets. Secrets in AWS Secrets Manager, injected by the task definition, never in the image or the state in plain text. Migrations as a one-off task before each release.
- **Verified by**: `terraform validate` and `fmt -check` in CI; the images built in CI and the API image smoke-tested there (`/readyz`); a local run of both images against the compose stack. **Not applied to any account**: that needs approval and is recorded as NOT TESTED.

### N4 (P0). Metrics exist and nothing watches them
- **Where**: `internal/platform/metrics/metrics.go`; `docs/audit/RELIABILITY_RUNBOOK.md`.
- **Now**: `/metrics` is served on `METRICS_ADDR`. No scrape, no rule, no dashboard, no alert route.
- **Impact**: launch blocker 5.
- **Change**: Prometheus rules for the runbook's alerts (error rate, latency, pool waits, shedding, worker stale, Redis breaker open, stuck orders, payment failures, reconciliation mismatches), a Grafana dashboard as JSON, an Alertmanager route, and a compose profile that runs all three locally. In AWS: Amazon Managed Prometheus or a small Prometheus task; the owner chooses with the account.
- **Verified by**: `promtool check rules` and `promtool test rules` in CI; locally, stopping the worker and Postgres and seeing the alerts fire.

### N5 (P0). Backup and restore have never been done
- **Where**: `RELIABILITY_RUNBOOK.md`.
- **Change**: RDS automated backups and point-in-time recovery in the Terraform; a written restore procedure; a restore drill script run against a local Postgres (dump, restore to a new database, run `load/integrity.sql`, compare row counts).
- **Verified by**: the drill's output in `evidence/`. RDS point-in-time recovery itself: NOT TESTED until there is an account.

### N6 (P1). Load beyond one shared machine
- **Now**: largest run is 3,000 sessions with the generator on the same host (`PERFORMANCE_REPORT.md`).
- **Change**: nothing in code. Re-run the 1,000-session, checkout and flash-sale tests after each P0 change to catch regressions, through the pooler as well as directly. The ladder to 100,000 needs the account.
- **Verified by**: runs recorded in `evidence/` with the build they ran on. **No claim about 100,000 users is made by this roadmap.**

## P0-B. Payments, refunds and settlement

### N7 (P0). "Delivered" is taken to mean "paid"
- **Where**: `services/api/internal/orders/service.go`, `paymentAfter`; `queries/orders.sql`, `VendorOrderStats`.
- **Now**: a cash order becomes `paid` in the same statement that marks it delivered. The shop's revenue figure is the sum of delivered totals.
- **Impact**: the platform's only record of money is an assumption. A customer who was out, paid short or refused is recorded as having paid in full. Commission cannot be computed from it.
- **Evidence**: `service.go:608`.
- **Change**: delivery and collection become two facts. A delivered cash order stays `cod_due` until the shop (or rider) records the cash taken, with the amount. A shortfall opens a dispute. Revenue counts what was collected.
- **Verified by**: tests for deliver-then-collect, collect twice (one record), short collection, collection on an undelivered order (refused), two collectors at once.
- **Status**: **done**, except that a short collection only marks the order `cod_short`; the dispute it should open is N13. `services/api/cmd/api/cash_test.go`; in a browser, `evidence/cash-collection-in-the-browser.txt`.

### N8 (P0). No ledger
- **Where**: nothing: `payments`, `refunds`, `payouts` are in the handoff's schema and no migration.
- **Now**: `vendors.commission_bps` is stored and never read.
- **Impact**: no commission, no settlement, no answer to "what does this shop owe or is owed".
- **Change**: an append-only, double-entry `ledger_entries` table (each transfer sums to zero, enforced by a deferred constraint trigger; update and delete refused), written in the same transaction as the event it records: cash collected, online payment captured, refund, commission, payout. Balances are sums over it, never stored.
- **Verified by**: a property test that random sequences of events keep every transfer balanced and every balance equal to its recomputation; SQL integrity checks added to `load/integrity.sql`.
- **Status**: **done for cash**: the ledger, its rules in the database, and the commission on each collection. Online payments, refunds and payouts write to the same ledger as they are built (N9 to N12). `services/api/internal/ledger/ledger_test.go`.

### N9 (P0). No online payment
- **Where**: `service.go`, `Place` (`ErrPaymentMethodUnavailable` for anything but cash); `machine.go` (no arrow touches `created` or `payment_failed`); `apps/web/.../cart/cart-screen.tsx:229` (`payment_method: "cod"`).
- **Change**: Razorpay Orders API. `created` holds the fish for 15 minutes; the order is `placed` only when the payment is verified on the server (checkout signature, then the payment fetched from Razorpay and its amount compared) or by a signed webhook, whichever arrives first, exactly once. The webhook's signature is checked over the raw body before anything is parsed; events are de-duplicated on `x-razorpay-event-id` and are safe in any order. An unpaid order expires; a payment that arrives after expiry is refunded automatically.
- **Verified by**: handler tests for each path against a local server implementing Razorpay's documented contract; concurrency tests (verify and webhook at once; the same webhook ten times; webhook before the client; payment after expiry; wrong amount; wrong signature; another customer's order). The sandbox run is NOT TESTED until keys exist.

### N10 (P0). No refunds
- **Change**: a `refunds` table and a worker duty that sends each pending refund with `X-Refund-Idempotency`, so a retry cannot refund twice. Full refund automatically when a paid order is declined, cancelled or expires late; partial refunds from weight adjustments (N20), removed lines (N23) and resolved problems (N29). Never more than was captured, enforced by a database check over the sum.
- **Verified by**: tests for full, partial, repeated, concurrent and over-limit refunds, a refund that fails at the provider and is retried, and `refund.processed` / `refund.failed` webhooks.

### N11 (P0). No reconciliation
- **Change**: a worker duty that asks Razorpay about every payment and refund of ours left unfinished for more than a few minutes, and a daily comparison of captured payments and processed refunds against the ledger. Differences are rows in `reconciliation_findings`, shown to the admin and alerted on.
- **Verified by**: tests that seed each kind of difference (captured there and not here, the reverse, amounts that differ, a refund missing) and find it.

### N12 (P0). No settlement with shops
- **Change**: `payouts`: a period's statement for a shop (online sales owed to it, commission on everything, refunds, cash commission it owes), drafted by the worker, approved and marked paid by an admin with the bank reference, each step a ledger transfer. The shop sees its statement. Moving money to the shop's bank account is done by a person; RazorpayX or bank integration is not built.
- **Verified by**: statement arithmetic tests including refunds after a payout and a shop that owes more than it is owed.

### N13 (P0). Disputes
- **Change**: a dispute record for a short cash collection, a customer who says they paid and a shop that says they did not, and a chargeback notice; admin workflow to resolve with a ledger adjustment.
- **Verified by**: handler and permission tests.

## P0-C. Sign-in, administrators, shop approval, stuck orders

### N14 (P0). Sign-in limits (A12, S3)
- **Where**: `services/api/internal/auth/service.go`, `RequestOTP`.
- **Now**: 20 an hour per address, 5 an hour per number, counted whoever asks.
- **Impact**: a carrier's worth of people share one allowance; anyone can use up a number's five.
- **Change**: Q5.
- **Verified by**: tests that 200 distinct numbers behind one address sign in when each redeems its code, that an address which redeems nothing is stopped at 20, that the hard hourly ceiling holds, and that a known device can still get a code after a stranger has spent the number's allowance.

### N15 (P0). Admin has one factor (S11)
- **Where**: `internal/auth`, `cmd/api/main.go` `grantAdmin`, `cmd/api/router.go` (`/v1/admin`).
- **Change**: Q6. Access tokens carry when the second factor was last given; admin routes require it. Codes cannot be replayed within their window. Secrets are encrypted at rest with a key derived from `AUTH_SECRET`.
- **Verified by**: RFC 6238 test vectors; route tests that every admin route refuses a token without the factor.

### N16 (P0). Suspension is a database update (S5, G11)
- **Where**: no route. `auth/service.go`: an issued access token works for up to 15 minutes after anything.
- **Change**: `POST /v1/admin/users/{id}/suspend` and `/reinstate`, with a reason, recorded. Suspending revokes every session and push subscription and puts the account on a short revocation list every process checks, so issued access tokens stop within seconds, not minutes.
- **Verified by**: a suspended user's next request is refused; their streams end; their regular orders stop; reinstating works.

### N17 (P0). Approval is not tied to documents (S7, S9)
- **Where**: `internal/admin/handler.go`, `transition`; `internal/vendors/documents.go:157`.
- **Now**: a shop can be approved with no documents, or with different ones from those the admin opened.
- **Change**: approval names the documents reviewed (id and version). One transaction locks the shop, requires each mandatory kind, requires the named documents to be the current ones, stamps `reviewed_by` and `reviewed_at`, and changes the status. Keys are matched by a strict pattern.
- **Verified by**: approve with none (refused), with a document replaced after it was opened (refused), with all (stamped); two admins at once.

### N18 (P0). Orders the shop never finishes (A17, D10)
- **Where**: `internal/orders/machine.go`; `queries/orders.sql`, `CountOrdersInHand`; `cmd/api/worker.go`.
- **Now**: only `placed` has a clock. Three unfinished orders stop a customer ordering.
- **Change**: Q7. A deadline per in-flight status; `order_escalations` rows written by the worker (claimed with `FOR UPDATE SKIP LOCKED` so several workers do not double up); the customer may confirm receipt or say it has not come; an admin queue with both parties' statements and the delivery evidence (N25); an admin may close an order as delivered on evidence or cancel it.
- **Verified by**: tests for each deadline, two workers at once, the customer confirming as the shop marks delivered, repeated confirmations, an escalated order no longer blocking new ones.

### N19 (P1). The worker is one loop (A21, D18); streams poll (A19); nothing is ever deleted (A20, D12)
- **Where**: `cmd/api/worker.go`, `work`, `sweep`; `internal/orders/stream.go:16`; `queries/sessions.sql`, `DeleteExpiredSessions`.
- **Change**: each duty on its own ticker and goroutine with its own metric; a sweep steps past a failing batch; streams look at the database once a minute while the hub is delivering and every 15 s only when it is not; revoked sessions are deleted after a day, read notifications after 90 days.
- **Verified by**: a slow duty does not delay another; a stream receives a step within a second with Redis up and within 15 s with it down; retention tests.

## P1-A. Selling fish properly

### N20 (P1). The bill is the weight asked for, not the weight packed (G3)
- **Where**: `internal/orders/pricing.go`; `order_items` (migration 10).
- **Change**: per line: requested grams (unchanged), packed grams as weighed before cutting, and the charge that follows it (Q9). The estimate of what the cut leaves stays an estimate and is labelled so. The adjustment is a ledger entry: a smaller cash amount to collect, or a partial refund online; an increase beyond tolerance waits for the customer's yes and falls back to the tolerance if none comes.
- **Verified by**: pricing tests at the tolerance edges; order totals still add up (the existing check constraint, extended); consent and timeout tests.

### N21 (P1). Freshness is a label (G13, G14, G16)
- **Change**: a `catches` record per restock (when, how much, where from as the shop states it), stock drawn from the oldest, a per-fish shelf life after which stock is hidden until the shop reconfirms it, and a write-off action with a reason. Shown to customers as "the shop says", never as certified.
- **Verified by**: stock arithmetic tests across restock, sale, cancellation and write-off; the expiry sweep; concurrency with ordering.

### N22 (P1). No delivery slots (G6)
- **Where**: `orders.scheduled_slot_start/end` exist and are never written.
- **Change**: slot templates per shop (window, cutoff, capacity), a slot chosen at checkout, capacity taken in the order's transaction under a row lock, released on cancel or expiry.
- **Verified by**: a rush on the last place in a slot (exactly one wins); cutoff edges; release on cancel.

### N23 (P1). All or nothing (G8, G9)
- **Change**: the shop can mark a line unavailable; the customer chose at checkout what should happen (replace with what the shop suggests at no higher price, remove, or cancel the order) and can answer a proposal; every change is an `order_adjustments` row with the old and new figures; totals are recomputed from lines and adjustments; refunds follow from N10.
- **Verified by**: tests for each choice, totals never going negative or above the original without consent, concurrent shop and customer actions.

## P1-B. Delivery

### N24 (P1). There is no delivery model (G7)
- **Where**: `machine.go`: every delivery step is the shop's button.
- **Change**: Q8. `vendors.delivery_mode`. For platform riders: `internal/delivery`, a `rider` role with onboarding and approval, availability, offers to the nearest free riders in turn with a deadline, acceptance, pickup, delivery with a code only the customer has, failed-delivery reasons, cash carried by the rider in the ledger, and location kept only while an order is out and deleted after. No ETA until a mapping provider exists.
- **Verified by**: assignment tests (two orders and one rider, a rider who declines, one who goes silent, duplicate events from a retrying app); the delivery code (wrong code, repeated, locked after attempts); location access (only the order's customer, shop and admin, only while out).

### N25 (P1). Proof of delivery for shops that deliver themselves
- **Change**: the same delivery code. It is what makes N18's "the shop says delivered, the customer says not" decidable.

## P1-C. The shop's app

### N26 (P1). The orders screen is a list, not a workbench
- **Where**: `apps/web/src/app/(vendor)/vendor/(app)/home-screen.tsx`, `orders/orders-screen.tsx`, `orders/[id]/order-screen.tsx`, `lib/store-orders.ts`.
- **Change**: new orders with their countdown first; a preparation queue ordered by what is due; per order the cut and weight to pack and a checklist that records the packed weight (N20); unavailable lines (N23); handover and cash (N7, N24); a day's sales and what is owed (N12); every action with pending, done, failed and retry states that survive a dropped connection.
- **Verified by**: unit tests for the queue ordering and action state; browser tests on a throttled phone profile.

## P2. Experience, trust and operations

### N27 (P2). The first screen waits for 220 kB of script (G18, G19, G20)
- **Change**: render the first catalogue on the server from the place kept in a cookie; split messages by language; route-level loading states.
- **Verified by**: measured first-load script and time to first fish before and after, recorded.

### N28 (P2). Contrast and touch targets (G21, G22)
- **Where**: `packages/design-tokens/tokens.json`; hearts, quick-add, chips, text buttons.
- **Change**: Q10; 44 px minimum targets.
- **Verified by**: the contrast computed in a token test; the axe colour-contrast rule switched on in the browser tests.

### N29 (P2). Support during an order (G12)
- **Change**: "help with this order" on an active order with structured reasons; item-level problem reports; refund status visible to the customer.

### N30 (P2). Operations views (G10)
- **Change**: late orders, shops declining repeatedly, repeated stockouts, write-offs, unsettled balances, open disputes.

### N31 (P2). A shop keeps every customer's phone and address for ever (S8)
- **Where**: `internal/orders/order.go`, `NewResponse`.
- **Change**: phone and street withheld from the shop until it accepts, and blanked from its view a week after the order ends.
- **Verified by**: response tests per status and age.

### N32 (P2). A cancelled order puts cut fish back on sale
- **Where**: `machine.go`, `givesStockBack`.
- **Now**: an admin cancelling an order that is being prepared or is out for delivery returns its grams to sellable stock.
- **Impact**: the listing shows fish that has been cut, packed and possibly been on a scooter for an hour. Not found by the earlier reviews.
- **Change**: stock returns automatically only before preparation starts; after that the shop says whether it goes back or is written off (N21).
- **Verified by**: transition tests per status.

## P3

Migration 3's Down drops PostGIS (D14); the order machine is not also
enforced in SQL (D15); three unused indexes (D16); stock returned one
statement per listing (D17); S3 calls without a timeout; a paused regular
order can still be placed within one pass of the worker (D13).

## Order of work, and what depends on what

```
N1,N2 pool and pooler ─┐
N3 images, Terraform  ─┼─ N4 alerts ─ N5 restore drill ─ N6 load re-runs
                       │
N7 cash is not delivery ─ N8 ledger ─┬─ N9 Razorpay ─ N10 refunds ─ N11 reconciliation
                                     └─ N12 settlement ─ N13 disputes
N14 sign-in limits   N15 admin factor   N16 suspension   N17 approval   (independent)
N19 worker duties ─ N18 stuck orders ─ N25 delivery code
N20 weight (needs N8, N10)   N22 slots   N23 substitutions (needs N10)   N21 catches (N32 with it)
N24 riders (needs N25, N8)
N26 shop app (needs N7, N20, N23)
N27..N31 alongside
```

One pull request per box or small group, each with its migration and
rollback, its tests, and a file-by-file description. The browser
walkthroughs are being brought into the repository and CI separately, so
that every pull request after it is checked by them.

## Acceptance for "commercially usable"

This roadmap is finished when all of these are true and each has evidence
in `evidence/`:

1. Every P0 finding is closed with its test, or is blocked only by a
   credential or account and says exactly what to run when it arrives.
2. `load/integrity.sql`, extended with the ledger's checks, is clean after
   the checkout, flash-sale and 1,000-session runs on the final build.
3. No order can be `paid` without a collection record or a verified
   payment; no refund can exceed what was captured; every ledger transfer
   sums to zero. Each is enforced by the database, not only by code.
4. An admin action needs a second factor; a suspended account stops
   within seconds.
5. A shop can run a day end to end: accept, weigh, substitute, hand over,
   collect, and see what it is owed.
6. The Go suite, the web suite and the browser suite pass in CI.

It does **not** include a claim of 100,000 concurrent users, a penetration
test, or a production deployment. Those need the account, and are listed in
`LAUNCH_READINESS.md`.

## Already closed by the audit (do not reopen)

Catalogue caching (A1), load shedding (A2), the rush on one listing (A5),
regular orders recorded as skipped (A6), Redis as a hard dependency (A7),
request deadlines (A8), the customer-row deadlock (A13), committed orders
answered as failures (A14), graceful shutdown (A15), stock-edit overwrite
(A16), admin lists at a million orders (A18, D4, D5), photo processing
before limits (A22), the web app on a bad connection (A26), the open
redirect on sign-in, and the public signing secrets accepted in production
(S6). Each has a test that fails without its fix; see
`ARCHITECTURE_AUDIT.md`.
