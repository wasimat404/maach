# Build plan and capacity design

This file says what is being built in what order, and how the system is sized.
`HANDOFF.md` is the product spec; `DECISIONS.md` records the small choices made
along the way. Where this file and the handoff disagree on scale, this file wins:
the owner raised the target on 2026-12-15.

## Target

75,000 concurrent active sessions at the evening peak, up from the 5,000 the
handoff was written for. Everything else in the handoff scales with it:

| Quantity | Handoff (5k) | Now (75k) | How it is derived |
|---|---|---|---|
| Read requests | ~600 rps | ~9,000 rps | one request per session every 8 s while browsing |
| Orders | 300 / min | 4,500 / min (75 / s) | same ratio of orders to sessions |
| Open tracking streams (SSE) | ~500 | ~7,500 | one per customer with a live order |
| Vendor polling | negligible | ~200 rps | 2,000 open shops polling every 10 s |

These are planning numbers. They get replaced by measurements as each k6
scenario lands (see "Proving it").

## Stack

| Part | Choice |
|---|---|
| API and worker | Go, `chi`, `pgx/v5`, `sqlc`, `goose`, `zap`, OpenTelemetry |
| Web (customer, vendor, admin) | TypeScript, Next.js 15 App Router, Tailwind, shadcn/ui, installable PWA |
| Database | Postgres 16 + PostGIS, one primary and read replicas |
| Cache, rate limits, jobs | Redis 7 (`asynq` for jobs) |
| Sign-in | Phone OTP through MSG91, Google as the second option, our own JWTs |
| Payments | Razorpay Orders API and webhooks, cash on delivery |
| Files | S3 with presigned uploads, CloudFront in front of public assets |
| Infra | Docker, EKS, Terraform, Helm, Argo CD, GitHub Actions |
| Load testing | k6 |

It stays one Go service and one Next.js app. 75k sessions does not need
microservices or a message broker; it needs the read path kept off the database
and the write path kept short.

## How the load is carried

### Reads

Browsing is almost all of the traffic and almost all of it is the same few
answers: shops near a point, a shop's page, the fish catalogue.

- **Redis first.** `GET /vendors?lat&lng` is cached for 30 s under the geohash-6
  cell of the point (a cell is roughly 1.2 km by 0.6 km). The entry is not the
  answer for one point: it holds every shop that delivers to any part of the
  cell, and each request keeps the ones whose circle covers its own point,
  measured in Go on the same sphere PostGIS uses. One entry therefore serves a
  whole neighbourhood and is still exact for each person in it. Search is
  cached the same way, per cell and query; shop pages per slug.
- **Nothing cached depends on the clock or the caller.** Opening hours are
  cached; "open now" is decided per request. An entry is as right at 05:59 as
  at 06:00.
- **One reload at a time.** A missing entry is rebuilt by one request per pod
  (`singleflight`) while the rest wait for it, and TTLs carry jitter so a
  city's worth of keys does not expire in the same second. If Redis is down the
  request is answered from Postgres; the cache is never a dependency.
- **A shop's own changes show at once.** Anything a vendor changes, and an
  admin approving or suspending a shop, drops that shop's cached page. The
  nearby list and search are keyed by place, not by shop, and catch up within
  30 s. The order path trusts none of it and reads the rows itself.
- **CDN in front.** Public, unauthenticated GETs carry `Cache-Control` so
  CloudFront answers repeats without reaching a pod.
- **A lane of their own.** Public reads use a separate, read-only connection
  pool (`DATABASE_READ_URL`, a replica in production, the primary without
  one). A flood of searches can exhaust that pool and nothing else. Anything a
  user just wrote (their own orders, a vendor's own inventory) is read from
  the primary, so nobody sees their own change missing.

### Writes

- **An order is one short transaction**: lock the items in id order (so two
  orders for the same two fish cannot deadlock), decrement stock with
  `UPDATE … WHERE stock_grams >= $n`, insert the order, its items and the first
  event. Zero rows from the decrement means sold out; the order fails cleanly.
- **Idempotency** on `Idempotency-Key` for order creation and on the payment id
  for Razorpay webhooks, so retries at any layer cannot double-charge or
  double-decrement.
- **Nothing slow inside a request.** SMS, push and refunds are jobs.

### Connections

- Each API pod keeps at most 20 database connections: 14 for the application
  and 6 for public browsing. At 30 to 40 pods that is more than a Postgres
  primary should hold, so production puts PgBouncer (transaction pooling)
  between the pods and the database.
- SSE streams are held by the Go process directly; each costs a goroutine and a
  few kilobytes. Order events reach the right pod through Redis pub/sub. Streams
  are capped per user and send a heartbeat so dead connections are reaped.

### Protection

- Per-phone and per-IP limits on sign-in (in place) and per-user limits on
  writes.
- A ceiling of 3,000 requests a minute per client address on public browsing
  (in place). It is deliberately loose: Indian mobile carriers put hundreds of
  subscribers behind one address. It stops a script in a loop; distributed
  abuse is the WAF's job (M6). If the limiter cannot be reached, browsing goes
  on.
- A 5 s statement timeout and request timeouts everywhere, so a slow query sheds
  load instead of piling up.

### Starting sizes for production (M6)

| Component | Size | Note |
|---|---|---|
| API pods | 8 to 40, 1 vCPU / 512 Mi, HPA on CPU 60% | a pod serves roughly 1,500 to 2,500 cached reads per second |
| Worker pods | 2 to 6 | |
| Web pods | 4 to 20 | most page weight is static and served by the CDN |
| Postgres primary | 8 vCPU / 32 GB class | 75 orders/s is roughly 600 row writes/s |
| Postgres replicas | 2 | |
| Redis | 2 vCPU / 13 GB class, one replica | |

The handoff's sizes (t3.medium nodes, db.t4g.medium, 3 to 10 API pods) remain
right for the `dev` workspace.

## Proving it

Each milestone commits a k6 scenario for what it adds and records the result in
its PR. The numbers that have to hold:

| Scenario | Gate |
|---|---|
| `GET /vendors` with cache, one pod | 500 rps, p95 under 150 ms (handoff M3) |
| Order placement against one hot item | zero oversells, whatever the concurrency |
| Full mix, 75k virtual users, 4,500 orders/min, 10 min | API p95 under 500 ms, error rate under 0.1% |

The last one runs in M6 against the real cluster from distributed k6 runners. A
laptop cannot generate that load, so until then the claim is "designed for",
not "tested at".

### Results so far

`load/nearby.js`, one API process, k6 on the same 6-core machine, 2026-12-15:

| Stores | Rate | p95 | Failed | Note |
|---|---|---|---|---|
| 6 (the demo seed) | 500 rps | 1.0 ms | 0 of 30,001 | the M3 gate |
| 300, radii 1 to 8 km | 500 rps | 2.4 ms | 0 of 20,001 | about 150 candidate shops per cell |
| 300, radii 1 to 8 km | 2,000 rps | 5.4 ms | 0 of 79,931 | the process used about 1.2 cores |

The cost at 300 stores is decoding an 88 KB cell entry on every request. If
that ever matters, the lever is a few seconds of in-process cache in front of
Redis; it is not built because nothing yet needs it.

`load/orders.js`, same machine and date: 40 customers ordering 1 kg of the same
rohu from one store. Every order contends for one row, which is the worst case
for ordering, not the usual one. Measured again after M5, when placing an
order also writes the store's notification and queues its push, with the
worker running:

| Stock | Rate | Placed | Refused, sold out | p95 | Oversold |
|---|---|---|---|---|---|
| 25 kg | 50 orders/s for 30 s | 25 | 1,475 | 5 ms | 0 |
| 4,000 kg | 100 orders/s for 20 s | 2,001 | 0 | 12 ms | 0 |
| 4,000 kg | 300 orders/s for 20 s | 4,000 | 1,352 | 1.7 s | 0 |

Before M5 the same three runs gave 22 ms, 24 ms and 1.9 s. The difference is
within what this shared machine varies by from run to run; what the figures
show is that notifications and the push queue did not slow ordering down.

In every run the stock fell by exactly what the placed orders hold and no
request failed. One listing takes a little under 200 orders a second here
before requests queue behind its lock; at 300 a second k6 could not start 649
of its 6,000 iterations. Every placed order left exactly one notification, and
the push queue was empty when each run ended. Orders for different fish do not wait for each other,
so this is a ceiling per listing, not for the platform, and it is far above
what one fish at one shop will see. What ordering does across many stores at
once has not been measured yet; that belongs to the M6 load test.

## Order of work

| Milestone | Contents | Blocked on |
|---|---|---|
| M0 Skeleton | merged, PR #1 | |
| M1 Auth and onboarding | API, `/login` and `/admin` merged, PR #2 | vendor onboarding screens need the Figma exports; Google sign-in needs a client ID |
| M2 Catalogue and inventory | API and `/admin/fish` merged, PR #3 | item and hours screens need the Figma exports |
| M3 Discovery | merged, PR #4 | Google Places key for address autocomplete |
| M4 Orders | cash on delivery merged, PR #5: pricing, placing, state machine, live tracking, timeout worker, customer and admin screens | Razorpay test keys for online payment and refunds; Figma exports for the store's order screens |
| M5 Notifications, history, payouts | merged, PR #6: reviews, in-app notifications, `/account`, the store's daily figures. Web Push merged, PR #7. Part three: order history filters in the API. Still to come: SMS on order events, payouts | MSG91 key for SMS; Figma exports for the store's notification and history screens; a decision on how cash orders enter a payout |
| M6 Infra and hardening | Terraform, Helm, Argo CD, dashboards and alerts, 75k load test, restore drill | AWS account |

Within a milestone the API comes first with tests against real Postgres, Redis
and S3, then the screens, then the pull request.

## Working rules

The handoff's ground rules stand. Added on 2026-12-15:

- Commits that change code are authored by the owner alone. A commit that only
  changes documentation may carry a Claude co-author line.
- Comments explain why a rule exists or why the code is shaped the way it is.
  They do not restate the line below them.
