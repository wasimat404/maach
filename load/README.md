# Load tests

Everything here is a [k6](https://k6.io) script. They are run by hand against
a stack that exists for the purpose; only `smoke.js` runs in CI.

| Script | What it answers | Needs |
|---|---|---|
| `smoke.js` | Is the API up and are its dependencies reachable? | a migrated database |
| `nearby.js` | Does the nearby list hold 500 requests a second? | the demo seed |
| `orders.js` | Can a rush on one fish oversell it? | the demo seed, a mail catcher |
| `journeys.js` | How does it feel with N people using it at once? | the load fixture |
| `capacity.js` | How many requests a second does the read path carry? | the load fixture |
| `checkout.js` | What does placing orders cost, and is one press one order? | the load fixture, empty of orders |
| `flash-sale.js` | Can a crowd after the last few kilograms oversell them? | the load fixture, empty of orders |

`baseline.sql` and `integrity.sql` go round the last two: the first writes
down what every listing holds before a test, the second says afterwards, from
the database itself, whether stock was conserved, whether any key made two
orders, and whether every order's lines and history add up.

## The load fixture

`journeys.js` and `capacity.js` run against a made-up city: a few hundred
shops across central Kolkata and some thousands of customers who live near
them. `api seed-load` writes it through the API's own services, so the shops
are approved, open all day and stocked by the same rules as real ones, and it
writes a file of access tokens so that the tests do not have to sign thousands
of phones in through a mail catcher first.

Never point it at a database that holds anything real. It refuses to run with
`MAACH_ENV=production`; give it a database of its own all the same.

```sh
# A database and a Redis database of their own.
createdb maach_load
export DATABASE_URL=postgres://maach:maach@localhost:5432/maach_load?sslmode=disable
export REDIS_URL=redis://localhost:6379/5
export AUTH_SECRET=$(head -c 32 /dev/urandom | base64)   # the fixture's tokens are signed with it
export MAACH_ENV=development HTTP_ADDR=:8090 TRUSTED_PROXY_HOPS=1
# ...and the rest of what the API needs: see .env.example.

api migrate up
api seed-load -shops 300 -customers 20000 -out /tmp/fixture.json
api &            # the API under test
api worker &     # and its worker, which times out orders nobody answers
```

`TRUSTED_PROXY_HOPS=1` matters. The API limits requests per client address and
a load generator is one address; each simulated person names their own in
`X-Forwarded-For`, as a load balancer would, and the API only believes that
header when told there is a proxy in front of it. Without it the test measures
the rate limiter.

## Running

```sh
export FIXTURE=/tmp/fixture.json API_URL=http://localhost:8090

SESSIONS=50 HOLD=1m k6 run load/journeys.js                 # smoke
SESSIONS=1000 RAMP=1m HOLD=5m k6 run load/journeys.js       # baseline
SESSIONS=5000 RAMP=3m HOLD=10m k6 run load/journeys.js      # an ordinary evening
SESSIONS=5000 SHAPE=spike k6 run load/journeys.js           # a push notification goes out
SESSIONS=2000 RAMP=5m HOLD=6h k6 run load/journeys.js       # soak

ONLY=browse RATE=100 DURATION=1m k6 run load/capacity.js    # price one kind of request
PEAK=4000 STEPS=8 STEP=1m k6 run load/capacity.js           # climb until it stops keeping up

psql "$DATABASE_URL" -f load/baseline.sql
RATE=50 DURATION=2m k6 run load/checkout.js                 # 50 orders a second
psql "$DATABASE_URL" -f load/integrity.sql

# 40 kg, and everyone within reach of the shop arriving over ten seconds.
psql "$DATABASE_URL" -v item="'<the first shop's first listing>'" -v grams=40000 -f load/baseline.sql
STOCK_KG=40 SPREAD=10 k6 run load/flash-sale.js
psql "$DATABASE_URL" -f load/integrity.sql
```

A session is a person with the app open, who reads the screen between taps. A
thousand sessions is about 125 requests a second at the default pace; the
header of `journeys.js` says how to change the pace.

Each run ends with the thresholds it is held to: reads within 500 ms and
writes within a second at the 95th percentile, everything within two seconds
at the 99th, fewer than one request in a thousand failing on the server's
side, and none answered with something the script did not expect. A run that
crosses one exits non-zero.

## Reading the result honestly

- **Watch the generator.** k6 on the same machine as the API competes with it
  for processors. If k6 is the busy process the numbers are k6's limit. Above a
  few thousand requests a second the generator belongs on other machines.
- **A run measures the machine it ran on.** A laptop's result says where the
  code's time goes and whether anything is wrong at all; it does not say what
  a cluster will carry. Capacity figures are only as good as the likeness
  between the test environment and production.
- **Start from an empty database** when comparing two runs: order history
  grows with every run, and the fixture's stock is finite.
