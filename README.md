# MAACH

Multi-vendor fresh fish ordering and delivery for Kolkata. One Go API, one Next.js
app with route groups for customers, vendors and admins.

- Spec: [`docs/HANDOFF.md`](docs/HANDOFF.md)
- Decisions the spec does not cover: [`docs/DECISIONS.md`](docs/DECISIONS.md)

## Prerequisites

Go 1.23, Node 22, pnpm, and Docker (or podman with a compose provider). `k6` and
`golangci-lint` v2 are needed only for `make smoke` and `make lint`.

## Run it

```sh
pnpm install
make dev        # Postgres + Redis + LocalStack + mail catcher, migrations, API on :8080
curl localhost:8080/healthz
pnpm dev        # web on :3000, e.g. http://localhost:3000/vendor/login
```

`make help` lists every target. `make up` starts the stack and migrates without
running the API; `make down` stops it and keeps the data volumes.

## Check it

```sh
make test       # Go tests against the real Postgres and Redis (needs `make up`)
make lint       # go vet, golangci-lint, token drift, ESLint, TypeScript
make smoke      # k6 against a running API
```

## Layout

```
apps/web                 Next.js: (customer), (vendor), (admin) route groups
services/api             Go API: cmd/api, internal/platform, migrations
packages/design-tokens   tokens.json and the generated Tailwind theme
design/vendor            Figma exports the vendor screens are built from
load                     k6 scripts
docs                     handoff and decision log
```

## Configuration

The API reads its configuration from the environment. `make` exports local
defaults that match `docker-compose.yml`.

| Variable | Required | Default | Purpose |
|---|---|---|---|
| `DATABASE_URL` | yes | | Postgres connection string |
| `REDIS_URL` | yes | | Redis connection string |
| `HTTP_ADDR` | no | `:8080` | Listen address |
| `MAACH_ENV` | no | `development` | `development` or `production` (JSON logs) |
| `LOG_LEVEL` | no | `info` | zap level |
