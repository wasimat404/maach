# MAACH

Multi-vendor fresh fish ordering and delivery for Kolkata. One Go API, one Next.js
app with route groups for customers, vendors and admins.

- Spec: [`docs/HANDOFF.md`](docs/HANDOFF.md)
- Build order and capacity design (75,000 concurrent sessions): [`docs/PLAN.md`](docs/PLAN.md)
- Decisions the spec does not cover: [`docs/DECISIONS.md`](docs/DECISIONS.md)
- API contract: [`services/api/openapi.yaml`](services/api/openapi.yaml)

> **Launch audit, 2026-12-25.** What was tested, what was fixed and what stands between this code and a launch is in [`docs/audit/`](docs/audit/README.md). The verdict: not ready for a public launch; a small cash-on-delivery pilot is supportable once six conditions are met.

## Prerequisites

Go 1.26, Node 22, pnpm, and Docker (or podman with a compose provider). `k6` is
needed only for `make smoke`; `golangci-lint` v2 and `sqlc` only for `make lint`
and `make sqlc`.

## Run it

```sh
pnpm install
make dev        # Postgres + Redis + LocalStack + mail catcher, migrations, API on :8080
curl localhost:8080/healthz
make worker     # in another terminal: the background worker (order timeouts, push notifications)
pnpm dev        # web on :3000, e.g. http://localhost:3000/vendor/login
```

`make help` lists every target. `make up` starts the stack and migrates without
running the API; `make down` stops it and keeps the data volumes.

## Check it

```sh
make test       # Go tests against the real Postgres, Redis and LocalStack S3 (needs `make up`)
make lint       # go vet, golangci-lint, token drift, ESLint, TypeScript
make smoke      # k6 against a running API
make load-nearby  # k6: stores near a point at 500 rps (start the API with TRUSTED_PROXY_HOPS=1)
make load-orders  # k6: a rush on one fish; fails on any oversell (scratch database, same API flag)
make e2e        # Playwright: the browser walkthroughs, accessibility scans and a slow-phone run (needs the API, worker and a built web app; see e2e/README.md)
```

## Layout

```
apps/web                 Next.js: (customer), (vendor), (admin) route groups
services/api             Go API: cmd/api, internal/platform, migrations
packages/design-tokens   tokens.json and the generated Tailwind theme
packages/api-client      TypeScript client generated from openapi.yaml
design/vendor            Figma exports the vendor screens are built from
load                     k6 scripts
e2e                      Playwright: the app driven in a browser, end to end
docs                     handoff, plan and decision log
```

Inside `services/api/internal`, each package owns one part of the domain:

```
auth        phone OTP, access tokens, refresh rotation
addresses   a customer's saved delivery addresses
vendors     store registration, KYC documents, opening hours, settings
catalog     the global fish catalogue, its search, and the cut types
inventory   a store's listings: price, stock, cuts, status rules
orders      cart pricing, placing an order, the order state machine, live tracking
storefront  what customers browse: stores that deliver to a point, a store's page, search
admin       store review
geo         points, distance and the cache grid, all pinned to PostGIS
platform    config, Postgres, Redis, S3, HTTP plumbing
```

## Signing in locally

`make dev` sends sign-in codes to the mail catcher instead of SMS: request a
code, then read it at http://localhost:8025. `make up` also creates these accounts:

| Phone | Who | Override |
|---|---|---|
| `+919000000001` | an admin | `SEED_ADMIN_PHONE` |
| `+919000000002` | the owner of Gariahat Fish Centre, an approved demo store with twelve fish on sale | `SEED_VENDOR_PHONE` |
| `+919000000003` to `…007` | the owners of five more demo stores: Lake Market, Maniktala, Salt Lake, Howrah and New Town | follow `SEED_VENDOR_PHONE` |

The six stores are spread so that the storefront has something to show in
every state: circles that overlap and circles that do not, a market that
closes at one, a store shut on Sundays and one on holiday.

```sh
curl -X POST localhost:8080/v1/auth/otp/request \
  -H 'Content-Type: application/json' -d '{"phone":"+919000000001"}'
```

With `make dev` and `make web` running, sign in at http://localhost:3000/login
and review store registrations at http://localhost:3000/admin.

Browsing needs no sign-in:

```sh
curl 'localhost:8080/v1/fish?q=hilsha'      # finds Ilish despite the spelling
curl 'localhost:8080/v1/fish?category=prawn'

# Standing in Gariahat: who delivers here, what a store sells, who has ilish
curl 'localhost:8080/v1/vendors?lat=22.5177&lng=88.3653'
curl 'localhost:8080/v1/vendors/gariahat-fish-centre?lat=22.5177&lng=88.3653'
curl 'localhost:8080/v1/search?q=hilsha&lat=22.5177&lng=88.3653'
```

## Configuration

The API reads its configuration from the environment. `make` exports local
defaults that match `docker-compose.yml`. `api migrate`, `api grant-admin` and
`api seed-demo` need only `MAACH_ENV` and `DATABASE_URL`.

| Variable | Required | Default | Purpose |
|---|---|---|---|
| `DATABASE_URL` | yes | | Postgres connection string. In production it must say `sslmode=require` or stricter |
| `DATABASE_READ_URL` | no | `DATABASE_URL` | Where public browsing reads from; a read replica in production, under the same TLS rule |
| `DATABASE_MIGRATE_URL` | behind a pooler | `DATABASE_URL` | Where `api migrate` and `api db-roles apply` connect: Postgres itself, never a pooler |
| `DATABASE_POOLING` | no | | `transaction` when `DATABASE_URL` and `DATABASE_READ_URL` lead to a pooler in transaction mode (PgBouncer 1.21 or later). The process then sets nothing on its sessions and refuses to start unless the roles it signs in as carry the settings (`api db-roles`) |
| `DB_MAX_CONNS` | no | `14` | Connections the API opens for everything but public browsing |
| `DB_BROWSE_CONNS` | no | `6` | Connections the API opens, read-only, for public browsing |
| `DB_WORKER_CONNS` | no | `10` | Connections a worker opens. A process whose pools add up to more than half of what the server can spare refuses to start |
| `REDIS_URL` | to serve | | Redis connection string. `rediss://` (TLS) in production |
| `WEB_ORIGIN` | to serve | | The one browser origin allowed by CORS |
| `AUTH_SECRET` | to serve | | At least 32 characters; keys access tokens and OTP hashes |
| `SMS_PROVIDER` | no | `msg91` | `msg91`, or `smtp` for the local mail catcher (refused in production) |
| `MSG91_AUTH_KEY`, `MSG91_OTP_TEMPLATE_ID` | with `msg91` | | MSG91 credentials and the DLT-approved OTP template |
| `MSG91_BASE_URL` | no | `https://control.msg91.com` | MSG91 API host |
| `SMTP_ADDR` | no | `localhost:1025` | Mail catcher address for `SMS_PROVIDER=smtp` |
| `S3_KYC_BUCKET` | to serve | | Private bucket for vendor KYC documents |
| `S3_MEDIA_BUCKET` | to serve | | Private bucket for the photographs customers attach to reviews. Must not be the KYC bucket |
| `AWS_REGION` | no | `ap-south-1` | Region of the bucket |
| `S3_ENDPOINT` | no | | S3 endpoint override for LocalStack (`http://localhost:4566`); unset means AWS |
| `VAPID_PRIVATE_KEY` | no | | This installation's Web Push key, from `api vapid-keys`. Without it there is no push. The API and the worker need the same one |
| `VAPID_SUBJECT` | with the key | | Whom a push service may contact about what is sent: a `mailto:` address or an `https` URL |
| `TRUSTED_PROXY_HOPS` | in production | `0` | Reverse proxies in front of the API (1 behind an AWS load balancer). Production will not start without it: rate limits count clients by address |
| `HTTP_ADDR` | no | `:8080` | Listen address (`make dev` uses `127.0.0.1:8080`) |
| `METRICS_ADDR` | in production | | Where the process serves Prometheus metrics (`/metrics`) and the Go profiler (`/debug/pprof`), such as `:9100`. Must be an address customers cannot reach. The API and the worker each need one |
| `SHUTDOWN_DELAY` | no | `5s` in production, `0` otherwise | How long the server goes on serving after it is told to stop and has started answering "not ready", so the load balancer stops sending first |
| `MAACH_ENV` | yes | | `development` or `production` (JSON logs, Secure cookies, HSTS). No default: a deployment that forgot it must not run as development |
| `OTP_MAX_SENDS_PER_MINUTE` | no | `300` | The most sign-in codes sent in a minute to all numbers together |
| `LOG_LEVEL` | no | `info` | zap level |

The web app reads `NEXT_PUBLIC_API_URL`, `NEXT_PUBLIC_MEDIA_ORIGIN` and
`NEXT_PUBLIC_DOCUMENTS_ORIGIN` (see `apps/web/.env.example`). All three are
required for a production build; `next dev` falls back to
`http://localhost:8080` and to LocalStack at `http://localhost:4566`. The
second is the origin of the bucket named by `S3_MEDIA_BUCKET`: the page's
content policy lets the browser upload review photographs there and show them
from there. The third is the origin of the bucket named by `S3_KYC_BUCKET`:
the browser may send a registering shop's documents there and show nothing
from it. A page may reach nowhere else.

## Container images

Two images, both built with the repository root as the build context:

```sh
docker build -f services/api/Dockerfile -t maach-api .
docker build -f apps/web/Dockerfile -t maach-web \
  --build-arg NEXT_PUBLIC_API_URL=https://api.example.com \
  --build-arg NEXT_PUBLIC_MEDIA_ORIGIN=https://<media bucket>.s3.ap-south-1.amazonaws.com \
  --build-arg NEXT_PUBLIC_DOCUMENTS_ORIGIN=https://<documents bucket>.s3.ap-south-1.amazonaws.com .
```

`maach-api` is the API and the worker. It holds the binary and nothing else
(no shell), runs as uid 65532 and writes nothing to disk, so it can be given a
read-only root filesystem and no capabilities:

| Command | What it runs |
|---|---|
| (none) | the HTTP server |
| `worker` | the background worker |
| `migrate up` | the schema migrations, as a one-off before a release |
| `db-roles apply` | the database roles, once per database |
| `probe URL` | the health check: exits 0 if the URL, which must be on this machine, answers 2xx |

Health checks use the image's own `probe`, since there is no `curl` inside:
`probe http://127.0.0.1:8080/healthz` for the server, and
`probe http://127.0.0.1:9100/healthz` for a worker, which serves that path
beside its metrics and answers 503 once it has gone five minutes without
finishing a round of its duties.

`maach-web` is the Next.js server on port 3000. The three addresses are
compiled into the pages and the content security policy, so an image belongs
to the environment it was built for: build again for another, do not promote.
The one place it writes is `/app/apps/web/.next/cache` (resized pictures);
with a read-only root filesystem, mount something writable there.

CI builds both on every pull request and runs them that way (`images`).

## Ordering locally

With `make dev`, `make worker` and `make web` running, sign in as a customer at
http://localhost:3000 (any new number; the code arrives at http://localhost:8025),
pick Gariahat, add fish to the cart and place the order. Payment is cash on
delivery; online payment waits for Razorpay test keys.

The store's side has no screens yet (they wait for the Figma exports), so the
store answers through the API. Sign in as the demo store's owner and walk the
order forward:

```sh
TOKEN=...   # "access" from POST /v1/auth/otp/verify for +919000000002, role vendor
curl -H "Authorization: Bearer $TOKEN" 'localhost:8080/v1/vendor/orders?status=placed'
for step in accept preparing ready out-for-delivery delivered; do
  curl -X POST -H "Authorization: Bearer $TOKEN" localhost:8080/v1/vendor/orders/$ORDER_ID/$step
done
```

The customer's order page follows along live. An order the store does not
accept within ten minutes is declined by the worker and its fish goes back on
sale. Admins see every order at http://localhost:3000/admin/orders.

Each step also leaves a notice for the other side. The customer reads theirs
under Account, and can rate the shop from the order page once the order is
delivered. The store reads its notices and its figures for the day through the
API:

```sh
curl -H "Authorization: Bearer $TOKEN" localhost:8080/v1/me/notifications
curl -H "Authorization: Bearer $TOKEN" localhost:8080/v1/vendor/stats
```

### Push notifications

A customer can switch on "Order alerts on this device" under Account. Each
notice is then also sent to that browser, by the worker, through the browser
maker's push service, and shows even when no MAACH tab is open. Browsers
allow this on `localhost` and otherwise only over HTTPS; it has been checked
in Chrome. Chrome has no push in an incognito window.

`make dev` and `make worker` create this installation's key in `.env.push` the
first time they run. The file is not in git. In production, run
`api vapid-keys` once and keep its output with the other secrets: browsers
subscribe against that key, so replacing it ends every subscription and each
person has to switch alerts on again.

## API

The contract is [`services/api/openapi.yaml`](services/api/openapi.yaml). The
TypeScript client in `packages/api-client` is generated from it with
`make api-client`.
