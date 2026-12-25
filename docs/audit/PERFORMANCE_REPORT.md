# Performance report

Everything in this file was run on 2026-12-25 and the numbers are as
printed. The raw output of every run named here is in `evidence/`.

**The one-line answer.** The platform has **not** been shown to carry
100,000 concurrent users, and this report does not claim it. What has been
shown, on one small machine: where the time went, that three defects which
would have broken it at a few thousand users are fixed, what one API
process can carry, and what gives out first.

## Where it was run

One virtual machine, shared by everything:

| | |
|---|---|
| Processors | 6 (arm64), 1 thread each |
| Memory | 12 GB |
| System | Ubuntu 24.04, Linux 6.8 |
| Postgres | 16.4 with PostGIS, in a container on the host's network; `shared_buffers` 1 GB, `max_connections` 200, default durability (`fsync` and `synchronous_commit` on) |
| Redis | 7, in a container on the host's network, no persistence |
| API | one process, built from the branch under test; 14 + 6 database connections |
| Worker | one process |
| Load generator | k6 2.4.0, **on the same machine** |
| Also running | an unrelated minikube cluster, about half a processor |

What that means for every number below:

- **The generator competes with what it measures.** At 3,000 sessions k6
  used 1.4 to 1.9 processors and the host's load average was above 8 on 6.
  Tail latencies then are the host's as much as the API's. Where the API's
  own histogram is available it is quoted beside k6's.
- **Nothing here is a network.** Every hop is loopback.
- **One process, one database, no replica, no load balancer.**
- **A run measures this machine.** The figures say what the code costs and
  what breaks first. They are not a capacity plan for production; the
  section "What this says about 100,000" shows the arithmetic and its
  assumptions.

An earlier set of runs used containers behind podman's user-space port
forwarder, which added latency under load. Before-and-after pairs below are
each from one set-up; the set-up is named where it matters.

## The data

`api seed-load -shops 300 -customers 20000`: 300 shops spread over 15 km by
14 km of central Kolkata, each delivering 3 to 5 km and listing 12 fish
(3,600 listings); 20,000 customers each with an address within 1.5 km of a
shop. Any point is covered by 70 to 110 shops. That is denser than a launch
will be, on purpose: it is the case that is expensive.

## 1. What a request costs

`load/capacity.js`, one kind of request at a fixed rate, processor time of
each process sampled over 30 seconds.

**Before** (100 requests a second, forwarded containers):

| Request | API processors | per request | p95 | p99 |
|---|---|---|---|---|
| Shops nearby | 0.14 | 1.4 ms | 5 ms | 10 ms |
| A shop's page | 0.21 | 2.1 ms | 7 ms | 17 ms |
| Search | 1.97 | **19.7 ms** | 101 ms | 183 ms |
| Home screen list (100 offers) | 2.72 | **27.2 ms** | **1.12 s** | **1.88 s** |

The cause, read from Redis: each `browse` entry was 411 to 679 kB, fetched
and decoded by every search and every home-screen request.

**After** (200 requests a second, final build, host-network containers):

| Request | API processors | per request | p95 | p99 |
|---|---|---|---|---|
| Shops nearby | 0.23 | 1.2 ms | 9 ms | 52 ms |
| A shop's page | 0.43 | 2.2 ms | 16 ms | 36 ms |
| Search | 0.41 | 2.1 ms | 16 ms | 41 ms |
| Home screen list (100 offers) | 1.17 | 5.9 ms | 31 ms | 282 ms |

Postgres used 0.03 to 0.05 processors and Redis 0.05 to 0.09 in every row:
the read path is the API's own processor time and almost nothing else.

The home-screen list is still the dearest. A profile taken through the new
profiler endpoint put 28% of it in sorting (fixed; that is the difference
between 1.48 and 1.17 processors at 200 a second), 18% in writing 150 kB of
JSON and 16% in garbage collection. Building only the page that is asked
for, instead of every offer near the customer, is the next step if it is
needed.

## 2. People using the app

`load/journeys.js`: each virtual user is a person who looks nearby, opens
shops, searches, sometimes buys and follows the order, reading the screen
for 3 to 13 seconds between taps, with all 300 shop owners polling for
orders and moving them along. Thresholds: reads p95 under 500 ms, writes
p95 under 1 s, everything p99 under 2 s, under 0.1% failing.

| Sessions | Requests/s | Build | Reads p95 / p99 | Writes p95 / p99 | Failed | Verdict |
|---|---|---|---|---|---|---|
| 1,000 | 149 | before | 1.53 s / 7.12 s | 4.42 s / 12.9 s | 0 | **Failed** |
| 1,000 | 149 | before, quieter host | 566 ms / 1.18 s | 1.65 s / 2.2 s | 0 | **Failed** |
| 1,000 | 156 | after the cache fix | 73 ms / 157 ms | 168 ms / 303 ms | 0 | **Passed** |
| 3,000 | 369 | final, 6 minutes | 1.15 s / 2.47 s | 1.38 s / 2.31 s | 0 of 140,431 | **Failed** |
| 3,000 | 376 | final, 3 minutes | 273 ms / 903 ms | 399 ms / 878 ms | 0 of 75,226 | **Passed** |

The two 3,000-session runs are the same test and disagree, which is the
finding: at this size the machine is the limit. In both, the shops-nearby
request, which reads no database, has the same tail as every other request.
The API's own histogram for the second run:

| Route | p50 within | p95 within | p99 within |
|---|---|---|---|
| Shops nearby | 5 ms | 25 ms | 100 ms |
| A shop's page | 5 ms | 50 ms | 250 ms |
| Search | 5 ms | 100 ms | 500 ms |
| Place an order | 25 ms | 250 ms | 1 s |
| A shop moving an order on | 10 ms | 250 ms | 1 s |

During that run the 14-connection pool was taken 160,378 times and had to
wait 13,271 times, 254 seconds in all. That queue, not processor time, is
what the API itself runs out of first under a mix with orders in it.

Integrity after the six-minute run (4,346 orders placed, 3,167 delivered):
all seven checks "ok".

**Not run:** 5,000, 10,000, 25,000, 50,000 and 100,000 sessions. A k6
virtual user with a session's state costs memory and processor the machine
does not have next to the system under test.

## 3. How much one process carries, and what happens past that

`load/capacity.js` climbing from 500 to 4,000 requests a second in eight
steps of 30 seconds, the mix a home screen makes (30% nearby, 20% home list,
35% shop page, 15% search). The API was held to **two processors**
(`taskset`, `GOMAXPROCS=2`); k6 had the other four.

**Before load shedding:**

| Target/s | Answered 200/s | p50 | p95 | p99 |
|---|---|---|---|---|
| 500 | 488 | 5 ms | 1.0 s | 2.4 s |
| 1,000 | 812 | 395 ms | 1.4 s | 2.0 s |
| 1,500 | 287 | 3.7 s | 12 s | 16 s |
| 2,000 | 138 | 13 s | 24 s | 27 s |
| 2,500 to 4,000 | 83 to 199 | 16 to 18 s | 28 to 29 s | 30 s |

(The first step includes the cache filling from empty, with nothing to
soften it.) Past the third step k6 could not start most of what it was
asked to: every virtual user was still waiting for an answer.

It did not slow down past its limit; it fell over, and stayed down for as
long as the load lasted.

**With load shedding** (64 requests in flight per processor):

| Offered/s | Answered 200/s | p50 | p95 | p99 | Told "busy"/s |
|---|---|---|---|---|---|
| 501 | 488 | 2 ms | 29 ms | 588 ms | 13 |
| 918 | 917 | 1 ms | 15 ms | 139 ms | 0 |
| 1,418 | 1,411 | 2 ms | 27 ms | 80 ms | 6 |
| 1,916 | 1,881 | 8 ms | 70 ms | 137 ms | 35 |
| 2,408 | 1,937 | 46 ms | 128 ms | 207 ms | 471 |
| 2,897 | 2,291 | 44 ms | 108 ms | 155 ms | 606 |
| 3,418 | 2,119 | 48 ms | 138 ms | 270 ms | 1,299 |
| 3,902 | 1,896 | 60 ms | 150 ms | 228 ms | 2,006 |

**A two-processor API process answers about 1,900 of these requests a
second within the targets, and goes on doing so when offered twice that.**
(The first step's 13 a second refused and 588 ms p99 are the cache filling
from empty.) No error other than "busy" was returned.

## 4. Checkout

`load/checkout.js`, 50 orders a second for two minutes, each from a
different customer, one in ten sent three times at once under one key.

| | |
|---|---|
| Orders reported placed / in the database | 6,001 / 6,001 |
| Triple-sent requests | 601, one order each |
| `POST /v1/orders` p95 / p99 / max | 122 ms / 170 ms / 620 ms |
| Failed | 0 of 7,203 |
| Processors: API / Postgres | 0.36 / 0.42 |
| Integrity | 7 of 7 |

That run was on the first set-up, behind podman's port forwarder, which is
most of its latency. The same test on the final build with the database on
the host's network:

| | |
|---|---|
| Orders placed | 5,001 in 100 s |
| `POST /v1/orders` median / p95 / p99 | 5.8 ms / 9.8 ms / 12.9 ms |
| Processors: API / Postgres | 0.12 / 0.14 |

About 2.4 ms of API and 2.8 ms of Postgres processor per order. 50 a second
is two thirds of what `docs/PLAN.md` expects of the whole platform at 75,000
sessions.

## 5. A rush on one fish

`load/flash-sale.js`: 5,000 buyers, each with the app already open, each
ordering one kilogram of a listing that has 40.

| Arriving | Build | p50 | p95 | p99 | Orders | Stock after |
|---|---|---|---|---|---|---|
| in one instant | before | 11.5 s | 19.2 s | 20.2 s | 40 | 0 |
| in one instant | final | 2.9 s | 3.6 s | 3.7 s | 40 | 0 |
| over 5 s (1,000/s) | final | 210 ms | 1.32 s | 1.54 s | 40 | 0 |
| over 10 s (500/s) | final | 1.7 ms | 48 ms | 299 ms | 40 | 0 |

Correctness held in every run. Latency passes at 500 buyers a second for
one stall and does not at 1,000; for the one-second window in which 5,000
people press the same button, the last of them waits under four seconds
where it was twenty. In the instant case the API's own log shows a median
of 1.3 s against k6's 2.9 s: half of what is left is 5,000 virtual users
and the API sharing six processors.

## 6. Soak

`SESSIONS=1500` for 45 minutes on the final build, sampled every five
minutes. The question is whether anything grows that should not.

| | |
|---|---|
| Length | 2 minutes rising, 45 at 1,500 sessions |
| Requests | 711,697, at 251 a second |
| Failed | 0 |
| Reads p95 / p99 / max | 40 ms / 281 ms / 3.9 s |
| Writes p95 / p99 / max | 86 ms / 417 ms / 3.6 s |
| Orders placed / delivered | 20,185 / 18,626 |
| Thresholds | all passed |
| Integrity afterwards | 7 of 7 |

| Minute | API memory (MB) | Goroutines | Pool connections (of 14) | In use at that moment | Pool waits so far | Postgres backends | Redis (MB) | Orders |
|---|---|---|---|---|---|---|---|---|
| 5 | 144 | 1,817 | 8 | 1 | 8 | 16 | 25 | 1,818 |
| 10 | 148 | 1,820 | 13 | 3 | 13 | 21 | 25 | 4,040 |
| 15 | 150 | 1,817 | 14 | 0 | 240 | 22 | 25 | 6,233 |
| 20 | 146 | 1,817 | 14 | 1 | 3,163 | 22 | 25 | 8,461 |
| 25 | 150 | 1,819 | 14 | 2 | 3,794 | 22 | 25 | 10,634 |
| 31 | 185 | 1,962 | 14 | 11 | 10,094 | 22 | 25 | 12,731 |
| 36 | 165 | 1,839 | 14 | 14 | 25,326 | 22 | 25 | 14,878 |
| 41 | 153 | 1,819 | 14 | 3 | 41,299 | 22 | 25 | 17,069 |
| 46 | 157 | 1,816 | 14 | 0 | 41,351 | 22 | 25 | 19,274 |

What does not grow: memory (144 to 157 MB, with one rise and fall), the
number of goroutines, database connections (the pool's 14 and no more),
Redis (25 MB throughout).

What grows, as it should: orders, and with them 5.7 notifications and 5.7
history rows per order. Nothing removes those (`DATABASE_AUDIT.md`, D12).

Two things to know about this run:

- **Between minutes 28 and 41 the main pool was at its limit and requests
  queued for a connection**: 37,500 waits in thirteen minutes against 3,800
  in the first twenty-five. It cleared by itself and the percentiles above
  include it. It coincides with Postgres's autovacuum of the two
  fastest-growing tables (`order_events` and `notifications`, each finished
  at minute 40); that is the likely cause and was not proven. It is the
  same limit as in section 2: 14 connections is where this API runs out.
- The jump at minute 20 is the audit's own doing: a million-order test was
  run on the same machine's other Postgres for a few minutes.

The build was the one before the last three commits of pull request 43
(the stock edit, the photograph limit, the admin lists). None of them is on
a path this test takes except the planning setting, whose cost was then
measured on its own: checkout at 50 orders a second used 0.13 Postgres
processors without it and 0.14 with it, p95 9.7 ms in both.

**Not run:** 6 to 12 hours.

## 7. Spike

`SESSIONS=2500 SHAPE=spike HOLD=2m journeys.js`: 500 sessions, then 2,500
within ten seconds, held two minutes, then back to 500. Final build.

| Phase | Requests/s | p50 | p95 | p99 | Refused | Server errors |
|---|---|---|---|---|---|---|
| Before, 500 sessions | 99 | 3.6 ms | 17 ms | 41 ms | 0 | 0 |
| The jump, 10 s | 323 | 3.6 ms | 276 ms | 421 ms | 0 | 0 |
| Held at 2,500 | 388 | 10 ms | **709 ms** | **1.31 s** | 0 | 0 |
| The drop, 10 s | 358 | 8 ms | 41 ms | 72 ms | 0 | 0 |
| After, 500 sessions | 122 | 12 ms | 119 ms | 535 ms | 0 | 0 |

Nothing failed, nothing was refused, 2,555 orders were placed through it
and the integrity checks were clean. Latency was back to normal within the
ten seconds of the drop. Over the whole run reads were p95 428 ms and
writes p95 500 ms, inside the targets; three endpoints' own p95 came out at
502 to 551 ms against 500, and during the held peak reads were over target
at 709 ms. That peak is the same 390 requests a second at which this
machine was saturated in section 2, so the excess is as likely the machine
as the jump. To be repeated where the generator has its own host.

## 8. When something breaks

Each scenario breaks one thing on the test stack, asks the API, and mends
it. Final build.

| Broken | What the API did |
|---|---|
| Redis stopped | `/readyz` 200 `degraded`. One request took 2.2 s; after that 30 nearby requests had a median of 2 ms and 15 orders a median of 4 ms, all successful. A sign-in code request: 503 `busy`. Recovered by itself. |
| Redis frozen (accepts, never answers) | One request took 3.1 s, then as above. Ready within a second of the thaw. |
| Postgres stopped | `/readyz` 503 in 11 ms. Places already looked at still served in 1 ms. Orders: 503 `busy` in 2 ms. Ready one second after Postgres returned, with no restart. |
| Postgres frozen | Orders and lists: 503 `busy` at 10.0 s (the request deadline). `/readyz` 503 at 2.0 s. A place already looked at: served from the process's own copy after 6 s. |
| API killed (SIGKILL) during checkout at 30 orders/s | 838 orders confirmed to clients, 838 in the database, integrity 7 of 7. 75 requests failed while nothing was listening for 2 s, which a second process behind a load balancer is for. |
| API told to stop (SIGTERM), 3 s delay | `/readyz` 503 at once; requests answered for 2.6 s more; then closed. |
| The same order sent again | 201, then 200 with the same order. |

**Not run:** SMS provider down (none configured); several processes behind
a load balancer with one killed; out of memory or disk; restore from backup.

## What this says about 100,000

This is arithmetic from the measurements, with every assumption stated. It
is a plan for what to test, not a result.

| | Assumption | Figure |
|---|---|---|
| Sessions | the target | 100,000 |
| Requests | one per session every 8 s (`docs/PLAN.md`) | 12,500/s |
| ... if every 20 s / every 4 s | | 5,000/s / 25,000/s |
| Read capacity of a 2-processor process | measured here, on arm64, on loopback | ~1,900/s |
| Processes for reads alone, at half load each | 12,500 / 950 | about 14 |
| Orders | 75/s at 75,000 sessions, scaled | 100/s |
| Order cost | measured: 2.4 ms API, 2.8 ms Postgres | a third of a processor each |
| Database connections | 14 processes x 20 + workers | about 310, over a default Postgres's 100 |
| Open order streams | one per customer with an order under way | ~10,000, each polling Postgres every 15 s: 670 queries/s |

What that says:

1. **Processor time is not the obstacle.** A dozen or two small processes
   carry the reads.
2. **The database connection budget is.** It is exceeded before the
   processor count is reached, and the planned pooler does not fit the
   pool's settings as written (`DATABASE_AUDIT.md`, D8). This is the first
   thing to settle on real infrastructure.
3. **The mix matters more than the count.** Shops polling for orders and
   customers following them are a fixed cost per shop and per open order,
   on the write pool, and were the first thing to queue here.
4. **None of it has been tried.** A real network, TLS, a load balancer, a
   replica, Redis under 12,500 rate-limit calls a second and several
   generators are each untested.

## What to run when there is an environment

In this order, each on infrastructure of production's size, with generators
on machines of their own:

1. `SESSIONS=5000 RAMP=3m HOLD=15m journeys.js`, then 10,000, 25,000,
   50,000, 100,000, doubling only after a pass. Watch
   `maach_db_pool_waits_total` and Postgres connections first.
2. `PEAK=<3x expected> capacity.js` against the whole deployment, to see
   shedding and autoscaling meet.
3. `SHAPE=spike journeys.js` at the peak figure.
4. `RATE=150 DURATION=10m checkout.js`.
5. `SESSIONS=<normal> HOLD=8h journeys.js`, with the samples of section 6.
6. The scenarios of section 8 against several processes, one at a time.
7. 10,000 open order streams (needs a client that holds server-sent
   events; k6 does not).

Each ends with `load/integrity.sql`.
