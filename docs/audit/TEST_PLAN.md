# Test plan

What is tested, how, what counts as passing, and what could not be run and
why. Results are in `PERFORMANCE_REPORT.md`, `DATABASE_AUDIT.md` and
`LAUNCH_READINESS.md`.

## Layers

| Layer | What | Where | Runs |
|---|---|---|---|
| Unit | Pure rules: pricing, the order machine, opening hours, delivery time, the cache layer, the circuit breaker, the per-shop queue, config validation | `services/api/internal/**/*_test.go` | CI, every push |
| API | Every endpoint through the real router against a real Postgres, Redis and S3 (LocalStack), one database per test | `services/api/cmd/api/*_test.go` | CI, every push, under the race detector |
| Web unit | Pure logic of the app: cart rules, redirects, the order attempt, request timeout, content policy, three-language dictionaries | `apps/web/src/**/*.test.ts` (108 tests) | CI, every push |
| Browser | Nineteen walkthroughs of the production build in a phone-sized browser, against the local stack | kept outside the repository with the handoff notes; see "Gaps" | By hand, before each merge |
| Load | k6 scenarios against a made-up city | `load/*.js` | By hand; `smoke.js` in CI |
| Integrity | SQL run against the database after a load test | `load/integrity.sql` | By hand, after each load test |
| Failure | Break one dependency, ask the API, mend it | script kept with the audit evidence; see "Gaps" | By hand |
| Static and supply chain | `go vet`, `golangci-lint` (with `gosec`), `sqlc diff`, `eslint`, `tsc`, `govulncheck`, `pnpm audit`, `gitleaks`, OpenAPI lint | `.github/workflows/ci.yml` | CI, every push |

The Go suite is 289 test functions with 426 named cases inside them. It takes
about nine minutes on the development machine and has twenty.

## Critical paths and where each is covered

| Journey | API tests | Browser walkthrough |
|---|---|---|
| Sign in by code, refresh, sign out, limits | `internal/auth/auth_test.go` | `customer`, `security` |
| Browse nearby, shop page, search (151 real spellings), filters, sort | `storefront_test.go`, `search_spellings_test.go`, `catalog_test.go` | `customer`, `deals`, `voice`, `languages` |
| Cuts, weight steps, after-cut weight | `inventory_test.go`, `after_cut_test.go` | `aftercut` |
| Cart, price, minimum order, price changed since shown | `orders_test.go` | `customer`, `orders` |
| Address book, delivery area | `addresses_test.go` | `customer`, `saved` |
| Place a cash order; one press is one order | `orders_test.go` (`TestAnOrderIsCreatedOncePerKey`) | `orders`, `resilience` |
| Follow an order live; cancel | `order_lifecycle_test.go` (every transition allowed or refused, by every role) | `orders`, `delivery` |
| Report a problem with photographs; review | `order_issues_test.go`, `reviews_test.go`, `review_photos_test.go` | `issues`, `reviews` |
| Regular (repeat) orders | `regular_orders_test.go` | `regular` |
| Shop: register, documents, listings, orders, settings | `onboarding_test.go`, `documents_test.go`, `inventory_test.go`, `settings_test.go` | `store`, `register` |
| Admin: approve shops, catalogue, orders, problems, review moderation | `onboarding_test.go`, `catalog_test.go`, `order_issues_test.go` | `security`, `issues`, `register` |
| Lost connection, offline page, retries | (client behaviour) | `resilience`, `connection`, `smooth` |

Not in the product and therefore not tested: password recovery (there are no
passwords), coupons, delivery slots, online payment, refunds, replacements,
a delivery partner.

## Regression tests added by this audit

Each was run with its fix taken out and fails.

| Defect | Test |
|---|---|
| Regular order recorded as skipped though placed | `TestARegularOrdersDayIsNotSkippedOnceItsOrderExists`, `TestARecordedDayIsOnlyEverCorrectedToPlaced` |
| Suspended account's regular orders placed | `TestASuspendedCustomersRegularOrderIsNotPlaced` |
| Sold-out cart waits on the listing's lock | `TestASoldOutCartIsRefusedWithoutWaitingItsTurn` |
| Deadlock on the customer's row | `TestTheCustomersLockLetsReferencesToThemThrough` |
| Committed order answered as failed | `TestAnOrderThatCommittedIsAnsweredEvenIfTheRequestIsOver` |
| Redis outage stalls requests | `TestTheBreakerStopsAskingARedisThatIsNotThere` and two more |
| No deadline; 500 for "busy" | `TestDeadline`, `TestWriteInternalTellsBusyFromBroken` |
| Readiness fails without Redis; no drain | `TestReadyzSaysWhatItCanDoWithout`, `TestRouterProbes` |
| Collapse past capacity | `TestShedTurnsAwayWhatItCannotAnswer` |
| Cache cost per request | `internal/platform/redis/local_test.go` (ten cases) |
| Plain-text connections, public secrets in production | `TestValidateServe`, `TestValidateWorker` |
| Open redirect | `safe-next.test.ts` |
| Second order after a reload | `order-attempt.test.ts` (eight cases) |
| Request never times out | `request-timeout.test.ts` |

## Load workloads

All in `load/`, run as `load/README.md` describes, against the city
`api seed-load` makes. A virtual user in `journeys.js` is a person with the
app open who reads the screen between taps; the number of them is a number
of concurrent sessions. The request rate follows from how long they read:

| Assumed pace | Requests a second at 100,000 sessions |
|---|---|
| One request every 20 s (app open in a pocket) | 5,000 |
| One every 8 s (`docs/PLAN.md`; the default) | 12,500 |
| One every 4 s (everyone in a hurry) | 25,000 |

| Scenario | Script and settings | Status |
|---|---|---|
| Smoke, 50 sessions | `SESSIONS=50 HOLD=1m journeys.js` | Run |
| Baseline, 1,000 sessions | `SESSIONS=1000 RAMP=1m HOLD=3m journeys.js` | Run |
| 3,000 sessions | `SESSIONS=3000 RAMP=2m HOLD=4m journeys.js` | Run; at the limit of the test machine |
| Normal, 5,000 to 10,000 sessions | `SESSIONS=10000 RAMP=5m HOLD=15m journeys.js` | **Not run**: the generator alone needs more than this machine |
| High 25,000; peak 50,000; target 100,000 | `journeys.js` from several generators | **Not run**: needs the environment |
| Read capacity of one process | `PEAK=4000 STEPS=8 capacity.js` against a 2-processor API | Run |
| Stress beyond capacity | the same, past the knee | Run |
| Spike | `SESSIONS=2500 SHAPE=spike HOLD=2m journeys.js` | Run; no errors and immediate recovery, reads over target during the held peak on the test machine |
| Soak | `SESSIONS=1500 HOLD=45m journeys.js` | Run for 45 minutes; **6 to 12 hours not run** |
| Checkout | `RATE=50 DURATION=2m checkout.js` | Run |
| Flash sale and stock contention | `STOCK_KG=40 flash-sale.js`, 5,000 buyers, at once and spread | Run |
| Open order streams (10,000) | no script yet: k6 cannot hold server-sent events | **Not run** |

### Acceptance

A run passes when k6 exits zero, which means all of:

- reads within 500 ms and writes within one second, 95 times in 100, for
  every endpoint separately;
- everything within two seconds 99 times in 100;
- fewer than one request in a thousand failing on the server's side
  (a refusal the API meant, such as "sold out", is not a failure);
- no answer the script did not expect;

and `load/integrity.sql` afterwards reports "ok" seven times: no negative
stock, on sale means orderable, stock conserved, one order per key, nobody
over three open orders, lines add up, history matches status.

## Failure scenarios

| Scenario | Status |
|---|---|
| Redis stopped; Redis frozen | Run |
| Postgres stopped; Postgres frozen | Run |
| API killed during checkout | Run |
| Graceful stop | Run |
| Same request sent twice | Run |
| Unavailable product during checkout | Run (flash sale; `TestOrdersThatAreRefusedLeaveNothingBehind`) |
| Migration rollback | Run in CI: `TestMigrationsAreReversible` steps every migration down and up |
| Database connections exhausted | Partly: the frozen-Postgres test fills the pool; a full pool with a live database was not isolated |
| SMS provider down | **Not run**: no provider configured. By code: 10 s timeout, then 503 |
| Payment provider down | Not applicable: no payment |
| Delivery partner down | Not applicable: no partner |
| Several processes, one killed, behind a load balancer | **Not run**: no orchestrator |
| Restore from backup | **Not run**: no backups exist |
| Memory or disk exhaustion | **Not run** |

## Gaps in the test estate itself

1. **The browser walkthroughs are not in the repository or in CI.** They
   are Playwright scripts kept with the handoff notes and run by hand
   against a local stack. They are the only end-to-end tests. They should
   move into the repository and run in CI against a compose stack.
2. **No accessibility test is automated.** The front-end review read the
   code for labels, focus and contrast (and found contrast failures; see
   `FEATURE_GAP_ANALYSIS.md`). An `axe` pass in the walkthroughs would catch
   regressions.
3. **No real device has been used.** Everything ran in a desktop browser at
   phone size. LCP, INP and CLS on a low-end Android phone on 3G are
   unmeasured.
4. **Web code that talks to the API has no unit tests**: `lib/api.ts`
   (refresh and sign-out rules, changed by this audit), `lib/cart.ts`,
   `lib/order-stream.ts`.
5. **The failure tests are a script, not a suite.** They should run
   nightly against staging.
6. **Bengali and Hindi have not been read by a native reader.** The tests
   check that every key exists in each language and is in the right script.
