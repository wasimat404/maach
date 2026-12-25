# Reliability runbook

How to tell that MAACH is unwell, what to do about it, and how to get back.

**Read this first.** There is no production environment yet. Everything here
that names a command against the API or the database has been run on the
test stack and works. Everything that names a dashboard, an alert, a backup
or a rollout describes what must exist before launch and does not exist
today; those parts are marked *to build*. A runbook that pretended otherwise
would be worse than none.

## What there is to look at

### Probes

| Address | Says |
|---|---|
| `GET /healthz` | The process is up. Nothing else. For liveness. |
| `GET /readyz` | 200 `ready`: serve. 200 `degraded`: serve; Redis is away (see below). 503 `unavailable`: Postgres is away; send no traffic. 503 `leaving`: the process was told to stop. |

### Metrics

Each API process and each worker serves `METRICS_ADDR` (not reachable from
outside): `/metrics` for Prometheus, `/debug/pprof` for the Go profiler.

| Metric | Watch for |
|---|---|
| `maach_http_requests_total{route,method,status}` | Rate of 5xx by route. Rate of 503: the API saying "busy" (shedding, timeouts, a dependency away). Rate of 429: people being throttled. |
| `maach_http_request_duration_seconds` | p95 and p99 by route against the targets: 0.5 s reads, 1 s writes, 2 s at p99. |
| `maach_http_requests_in_flight` | Near `64 x processors`: the process is at its limit and is turning requests away. |
| `maach_db_pool_connections_in_use{pool}` against `maach_db_pool_max_connections` | Pinned at the maximum: the database is the limit. |
| `maach_db_pool_waits_total`, `maach_db_pool_wait_seconds_total` | A rising rate is the earliest sign of trouble with the database. |
| `maach_redis_pool_timeouts_total` | Any at all. |
| `maach_worker_last_round_timestamp_seconds` | More than a minute old: the worker is stuck or dead. Orders will not time out and regular orders will not be placed. |
| `go_goroutines`, `process_resident_memory_bytes` | Steady growth over hours. |

### Logs

One JSON line per request with `request_id`, route pattern, status,
duration, `user_id`, `vendor_id`, `order_id`. No phone numbers, addresses or
coordinates. Sampled above 100 identical lines a second, so use metrics for
rates and logs for one request. Every error body the app shows carries the
`request_id`; that is how a customer's report is tied to a line.

Useful messages: `request failed` (a 500, with the cause),
`request could not be served just now` (a 503, with the cause),
`readiness check failed`, `cache read failed`, `could not load; serving what
was read before`, `could not deal with a regular order`.

### *To build*

- Prometheus scraping every process; Grafana with one board per section
  below.
- Alerts (page): 5xx above 1% for 5 minutes; `/readyz` failing on more than
  one process; worker's last round older than 2 minutes; Postgres
  connections above 80% of its limit; p95 of `POST /v1/orders` above 1 s for
  10 minutes.
- Alerts (ticket): pool waits rising; 503 above 0.5%; disk above 70%;
  sign-in code failures above 5%.
- Business board: orders placed, accepted, declined, timed out and delivered
  per hour; median time to accept; open problem reports; regular orders
  placed against skipped, by reason.
- Postgres: `pg_stat_statements`, replication lag, long transactions, locks.
- Spending: a budget alarm on the cloud account at the monthly figure the
  owner sets, and one at 150% of it.

## Service-level objectives

Proposed. They are the launch thresholds turned into promises.

| Objective | Target over 30 days |
|---|---|
| Availability of browsing (`GET /v1/vendors`, shop page, search answer 2xx) | 99.9% |
| Availability of ordering (`POST /v1/orders` answers 2xx or a refusal it meant) | 99.9% |
| Reads within 500 ms | 95% |
| Orders within 1 s | 95% |
| Recovery point (data lost in the worst case) | 5 minutes |
| Recovery time | 1 hour |

## What the system does by itself

Known from the failure tests of 2026-12-25 (`PERFORMANCE_REPORT.md`).

| When | It |
|---|---|
| Redis stops answering | Takes 2 to 3 s on one request, then stops asking for 2 s at a time. Browsing and ordering continue; rate limits are not applied; live order updates fall back to polling every 15 s; push is not queued; **nobody can sign in** (codes need Redis). `/readyz` says `degraded`. Recovers within 2 s of Redis returning. |
| Postgres stops answering | `/readyz` 503 within 2 s. Places already looked at are still shown for up to 5 minutes. Everything else answers 503 `busy` at once (refused connection) or after 10 s (silence). Recovers within a second of Postgres returning, with no restart. |
| More arrives than it can answer | Refuses the excess at once with 503 `busy`; the app retries. What it accepts stays fast. |
| A fish runs out during a rush | Tells the late ones "sold out" without queueing them. Never sells more than there is. |
| A process is killed | Orders already confirmed are in the database. Orders in flight either committed (the app's retry finds them, same key) or did not (the retry places them). |
| A process is told to stop | Says "not ready", serves `SHUTDOWN_DELAY` more, finishes what it has, exits. |
| The same order is sent twice | One order. |

## Playbooks

### Sign-in codes are failing

*Seen as:* `POST /v1/auth/otp/request` answering 503 or 429; people saying no
code arrives.

1. 503 with Redis `degraded` on `/readyz`: it is Redis. Go to that playbook.
2. 503 with Redis fine, log line `otp delivery failed`: the SMS provider.
   Check its status page and the account balance. There is no second
   provider. People already signed in are unaffected for up to 90 days.
3. 429 for everyone: the installation-wide ceiling
   (`OTP_MAX_SENDS_PER_MINUTE`, default 300) is being hit. Either a real
   surge (raise it and restart) or someone requesting codes in bulk (look at
   the rate by client address at the load balancer and block there).
4. 429 for people on one mobile network: the per-address limit of 20 an
   hour, with a carrier putting many phones behind one address
   (`ARCHITECTURE_AUDIT.md`, A12). No runtime switch; needs a code change.

### Redis is down or slow

*Seen as:* `/readyz` `degraded`; `maach_redis_pool_timeouts_total` rising.

1. The site is serving. Do not restart API processes: it does not help and
   they lose the copies that are keeping browsing fast.
2. Restore Redis (failover, restart). The API reconnects by itself.
3. After: the push queue lost what was enqueued while it was away (the
   notifications are in people's inboxes all the same). Rate-limit counters
   and unused sign-in codes are gone if Redis lost its memory; people ask for
   a new code.

### Postgres is down, slow or out of connections

*Seen as:* `/readyz` 503; 503 `busy` on everything; pool waits climbing.

1. `select state, wait_event_type, count(*) from pg_stat_activity group by
   1,2,3` on the primary. Many `active` waiting on `Lock`: find the blocker
   (`pg_blocking_pids`) and decide whether to end it. Many `idle in
   transaction`: a process is stuck mid-transaction; restart that process.
2. `sorry, too many clients`: more processes were started than the
   connection limit allows (20 per API process, 14 per worker). Scale the
   API down to fit, then fix the budget (A10).
3. Failover: the API reconnects by itself; expect 503s for as long as the
   failover takes and nothing after.
4. After any outage, run `load/integrity.sql`'s checks 1, 2, 4, 5, 6 and 7
   against production (they only read; check 3 needs a baseline and does not
   apply). Every line should say "ok".

### Traffic surge

*Seen as:* in-flight requests at the limit; 503 `busy` rising; latency
steady (that is the shedding working).

1. Add API processes, within the database connection budget.
2. If the surge is on one shop's fish (a deal, a festival), nothing needs
   doing: it is queued per shop and cannot starve the rest.
3. If it is one client address, block it at the edge. The API's own limit is
   3,000 browsing requests a minute per address.
4. If Postgres is the limit (pool waits, CPU), adding API processes makes it
   worse. Raise the database's size; move browsing to a replica
   (`DATABASE_READ_URL`).

### Orders are not timing out, or regular orders are not being placed

*Seen as:* worker's last round is stale; orders sitting in `placed` past ten
minutes; no `regular_order_placed` notifications after a half hour mark.

1. Is a worker running? Logs for `worker started`, `placing regular orders
   failed`, `could not deal with a regular order`.
2. Restart it. It is safe to run several and safe to restart at any moment:
   every duty is idempotent per order and per day.
3. Regular orders are placed up to an hour late and after that recorded as
   missed, and the customer is told. Nothing needs replaying by hand.

### An order is wrong

- **Placed twice.** Should not be possible for one press. Two orders with
  different `idempotency_key` are two presses more than ten minutes apart or
  from two devices. Cancel one from the admin's order screen; the stock goes
  back.
- **Stuck open** (the shop delivered and never said so): an admin can cancel
  it, which frees the customer's slot but records the wrong outcome. There
  is no "mark delivered" for an admin; see `FEATURE_GAP_ANALYSIS.md`, G5.
- **Customer says not placed but it was** (or the reverse): find it by
  customer and time in the admin's orders, or by `request_id` in the logs.
  `order_events` is the order's history and cannot be altered.

### Stock is wrong

- **Database says more than the shop has.** The shop sold over the counter
  and did not say so. (Editing stock while orders come in can no longer
  cause it: the edit is checked against what the shop was looking at.) The
  shop corrects it in its app. Orders already placed for fish that is not there have to be
  declined by the shop; the customer is notified.
- **Negative stock, or on sale with none.** Cannot happen (table
  constraints). If `load/integrity.sql` says otherwise, stop taking orders
  for that shop (suspend it from the admin screens) and investigate before
  anything else.

### Payment

No online payment exists. When it does, this section needs: provider outage
(fall back to cash where the shop takes it), webhook backlog, a payment
captured with no order, and the daily reconciliation. Do not launch payment
without it.

## Deploying and rolling back

*To build.* What the code already supports:

- **Migrations** are forward and backward (`api migrate up`, `api migrate
  down`), tested both ways in CI. Run `up` before the new code starts.
  Every migration so far is additive, so the previous version of the code
  runs against the new schema: **roll back the code, not the schema.**
  Stepping a migration down in production deletes what it added and is a
  last resort.
- **Rolling update**: start new processes, wait for `/readyz` 200, then send
  SIGTERM to old ones. They drain for `SHUTDOWN_DELAY`.
- **Cache format**: a change to what is cached needs a new `keyPrefix`
  (`internal/storefront/service.go`), so old and new processes do not read
  each other's entries during the rollout.
- **Rotating `AUTH_SECRET`** signs everybody out and invalidates unused
  codes. Do it at night, deliberately.

Wanted: a canary (one process on the new version, compared on the metrics
above for ten minutes) and automatic rollback on the page-level alerts.

## Backup and restore

*To build, and to rehearse before launch.* Nothing is backed up today
because there is nothing to back up.

- Postgres: continuous archiving with point-in-time recovery, 7 days at
  least; a nightly logical dump kept 30 days in another region.
- Buckets: versioning on both; shop documents are legal records.
- Redis: nothing in it needs backing up.
- **The drill:** restore last night's backup to a new instance, point a
  staging API at it, run `load/integrity.sql` and the smoke test, and time
  the whole thing. Until that has been done once, the recovery time above is
  a hope.

## Costs

*To build.* Budget alarms as above. The settings that decide the bill:
number and size of API processes (about 1,900 browsing requests a second
per 2 processors, measured on the test machine), the database's size, and
SMS volume, which `OTP_MAX_SENDS_PER_MINUTE` caps at 18,000 texts an hour by
default.
