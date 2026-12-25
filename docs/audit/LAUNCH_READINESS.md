# Launch readiness

2026-12-25, at the end of the audit, with pull requests 42 and 43 applied.

## Verdict

**NO-GO for a public launch, and no claim of readiness for 100,000
concurrent users.**

**CONDITIONAL GO for a small, cash-on-delivery pilot** in one part of
Kolkata, with a known handful of shops, once the six conditions at the end
of this file are met. That is the most this evidence supports.

The reasons for the NO-GO are not in the code that was tested. They are
what does not exist: nowhere to run it, no backups, nobody alerted, no
online payment, no sign-in code ever sent by the real provider, and no load
test larger than 3,000 sessions on one shared machine. The code that does
exist did well once three serious defects were fixed, and the section below
says exactly how well and on what.

The business goal as stated, "at least 100,000 concurrent active customers
with a smooth, reliable shopping and checkout experience", is **not
demonstrated**. It is not refuted either. `PERFORMANCE_REPORT.md` gives the
arithmetic for what it would take and the tests that would settle it.

## The evidence, sorted

### Tested and passed

| What | Evidence |
|---|---|
| Stock is never oversold by ordering | 5,000 buyers for 40 kg, ten runs: 40 orders each time, stock at zero, integrity clean |
| One press is one order | 601 requests sent three times at once: 601 orders. Same request replayed: same order |
| No confirmed order is lost | API killed during checkout: 838 confirmed, 838 in the database |
| Stock, lines and history stay consistent under traffic | `integrity.sql` 7 of 7 after every load run, including 4,346 orders with shops accepting, declining and delivering |
| Checkout at 50 orders a second | p95 10 ms, p99 13 ms, none failed |
| 1,000 concurrent sessions | reads p95 73 ms, writes p95 168 ms, none failed |
| One 2-processor API process: 1,900 reads a second | p95 70 ms at 1,900; p95 150 ms and still 1,900 when offered 3,900 |
| Overload is refused, not suffered | the same climb, with and without shedding |
| A rush on one fish at 500 buyers a second | p95 48 ms |
| Redis down or frozen | browsing and ordering continue after one slow request |
| Postgres down or frozen | "busy" within 2 ms or at the 10 s deadline; recovers alone in a second |
| Graceful stop | "not ready" at once, serves 2.6 s more, then closes |
| Order lists at a million orders | customer and shop lists 18 to 56 buffers; admin lists 3 to 55 after the fix |
| Every migration reverses | CI, every push |
| Authorization per object on every route | API tests and the security walkthrough |
| The customer, shop and admin journeys | 289 Go test functions, 108 web unit tests, 19 browser walkthroughs, all passing |
| 45 minutes at 1,500 sessions | 711,697 requests, none failed; reads p95 40 ms, writes p95 86 ms; memory, goroutines, connections and Redis flat; integrity clean |

### Tested and failed

| What | Result | Standing |
|---|---|---|
| 1,000 sessions, before the audit's fixes | reads p95 1.5 s, writes p95 4.4 s | **Fixed**; passes now |
| Read path past capacity, before shedding | collapse to a few hundred a second at 20 to 30 s | **Fixed** |
| Flash sale, 5,000 buyers in one instant | correct, but p95 19 s | **Improved to 3.6 s**; still over the 1 s target. Passes at 500 buyers a second, not at 1,000 |
| 3,000 sessions on the test machine | one run failed (reads p95 1.15 s), one passed (273 ms) | **Inconclusive**: the machine, shared with the load generator, was saturated. Must be repeated on separate hosts |
| Admin lists at a million orders, before the fix | a read of every order; 6.5 s | **Fixed** |
| Spike: 500 to 2,500 sessions in ten seconds | no errors, nothing refused, recovered within seconds; but reads p95 709 ms while held at 2,500, and three endpoints' p95 at 502 to 551 ms over the run | **Inconclusive** for the same reason as the 3,000-session runs: 390 requests a second is where the shared test machine saturates |

### Implemented but not tested

| What | Why not |
|---|---|
| Sign-in codes through MSG91 | no key; tested against a fake and a mail catcher only |
| Web push to real devices | tested against a local push service |
| Metrics and profiler | served and unit tested; nothing scrapes them, no dashboard, no alert |
| The read replica path (`DATABASE_READ_URL`) | no replica; the read-only pool is tested against the primary |
| TLS to Postgres and Redis | required by the settings check; no TLS endpoint to connect to |
| Rolling deployment and drain | drain tested on one process; no orchestrator |
| Several API processes and workers at once | the code is written for it and its locks are tested; never run as several |
| Behaviour through a connection pooler | known not to fit as configured (`DATABASE_AUDIT.md`, D8) |
| The web fixes for bad connections | unit tested where pure; the session and cart changes were exercised by the browser walkthroughs but have no test that drops a connection mid-request |
| Bengali and Hindi | complete and in the right scripts by test; not read by a native reader |
| Voice search | not tried with a real microphone |

### Blocked or not available

| What | Needs |
|---|---|
| Any load above 3,000 sessions; 25,000, 50,000, 100,000; several generators | a production-like environment |
| Soak of 6 to 12 hours | the same |
| Autoscaling | an orchestrator |
| Backup and restore; recovery time and point | backups |
| Failover of Postgres or Redis | a second node |
| Dynamic security scan; penetration test; cloud configuration review | a deployed environment |
| Online payment, refunds, webhooks, reconciliation | Razorpay keys, then building it |
| Delivery partner outage | there is no delivery partner |
| Web vitals on real phones and networks | devices, and somewhere to report to |
| Cost of running it | an account and a month |

## Against the acceptance targets

| Target | Result |
|---|---|
| Common reads p95 under 500 ms | **Met** to 1,000 sessions and at 1,900 requests a second on one process. **Unproven** beyond. |
| Critical writes p95 under 1 s | **Met** at 50 orders a second and at 1,000 sessions. **Not met** for 1,000 or more simultaneous buyers of one listing. |
| p99 under 2 s | **Met** in the same runs. |
| Server errors under 0.1% at target load | 0% in every run at the loads tested. **Target load not tested.** |
| No confirmed order lost | **Met**, including under SIGKILL. |
| No duplicate successful payment capture | **Not applicable**: no online payment. No duplicate order: met. |
| No negative inventory or overselling | **Met** for ordering. The shop-side overwrite that could cause it is fixed and tested. |
| No unbounded growth of connections, memory or queues | **Met over 45 minutes**: memory 144 to 157 MB, goroutines and connections constant. The pool queued for thirteen minutes mid-run and recovered (`PERFORMANCE_REPORT.md`, section 6). **Not tested over hours.** Known unbounded tables: sessions, notifications, order history (`DATABASE_AUDIT.md`, D12). |
| 100,000 concurrent users | **Not tested.** |

## Defects still open

From the three audits, with where each is described. None is critical.

| Severity | Count | The ones that matter most |
|---|---|---|
| High | 4 | The database connection budget and pooler fit (D8). The main pool's size (D9). Sign-in limits shared behind carrier addresses (A12). No tracing, scraping or alerting (A9). |
| Medium | 9 | Orders stuck open after "accepted" (A17). A stranger can spend a number's sign-in allowance (S3). Order streams polling Postgres (A19). No retention (D12). The worker's single loop (A21). First screen needs 220 kB of script (G18). Contrast below AA (G21). No compression (A23). One Redis for cache and state (A24). |
| Low | 12 | Listed in `SECURITY_AUDIT.md` and `DATABASE_AUDIT.md`. |

## Conditions for the pilot

A pilot means: one area, shops the owner knows by name, tens to a few
hundred orders a day, cash on delivery, someone watching.

1. **An environment** with managed Postgres (backups on, point-in-time
   recovery, TLS) and Redis (TLS), at least two API processes behind a load
   balancer, one worker, and the settings production insists on. Restore a
   backup once before the first customer.
2. **A real sign-in code** received on a real phone on each of the three
   main carriers.
3. **Metrics scraped and five alerts live** (`RELIABILITY_RUNBOOK.md`),
   reaching a named person.
4. **The 1,000-session and checkout load tests passed on that environment**,
   with `integrity.sql` clean, and the failure tests repeated there.
5. **A decision on stuck orders** (A17): during a pilot an admin can cancel
   them by hand, if someone is assigned to look daily.
6. **The owner's sign-off** on what is knowingly missing: no online
   payment, no refunds except in cash by the shop, no rider tracking, no
   delivery slots.

## Conditions for a public launch

Everything above, and:

1. The load ladder of `PERFORMANCE_REPORT.md` passed up to twice the
   expected peak, with the connection budget (D8, D9) settled first.
2. Online payment built, reviewed and reconciled, or an explicit decision
   to stay cash-only.
3. The owner's decisions on sign-in limits (A12, S3) and an admin second
   factor (S11).
4. A third-party security test of the deployed system.
5. A soak of at least eight hours and a rehearsed rollback.
6. The medium findings closed or accepted in writing.

## What is needed from the owner

| Needed | Unblocks |
|---|---|
| A cloud account and a budget figure | everything marked "blocked" |
| MSG91 key and an approved DLT template | sign-in |
| Razorpay test keys, or a decision to launch on cash | payment |
| A decision on how shops are settled | commissions; the business model |
| A decision on stuck orders: customer confirms, or auto-close after a day | A17 |
| A decision on sign-in limits and on a second factor for admin | A12, S3, S11 |
| A decision on what a shop may keep of a customer's details | S8 |
| A native reader for Bengali and Hindi | the two languages |
| The palette question: muted text and status colours fail contrast | G21 |

## Reproducing this

```sh
# The suites
make test                                   # Go, against Postgres, Redis and LocalStack
pnpm --filter @maach/web test               # web unit tests
make lint-api && pnpm --filter @maach/web lint && pnpm --filter @maach/web typecheck

# The load stack and its tests: load/README.md, then
SESSIONS=1000 RAMP=1m HOLD=3m k6 run load/journeys.js
RATE=50 DURATION=2m k6 run load/checkout.js
STOCK_KG=40 SPREAD=10 k6 run load/flash-sale.js
PEAK=4000 STEPS=8 STEP=20s k6 run load/capacity.js      # API held to two processors
psql "$DATABASE_URL" -f load/integrity.sql               # after each

# The failure tests and the million-order plans
python3 docs/audit/evidence/failure-tests.py <dir holding fixture.json>
psql "$DATABASE_URL" -f docs/audit/evidence/million-orders.sql
psql "$DATABASE_URL" -f docs/audit/evidence/million-orders-admin-lists.sql
```

The failure script names the containers of the stack it was written
against (`maach-load-postgres`, `maach-load-redis`) and the API on port
8090; change those three names for another stack. The outputs these
commands produced on 2026-12-25 are in `evidence/`.
