SHELL := /bin/bash
.DEFAULT_GOAL := help

# Container runtime: docker if present, otherwise podman (needs a compose provider).
COMPOSE ?= $(shell if command -v docker >/dev/null 2>&1; then echo "docker compose"; else echo "podman compose"; fi)

# postgis/postgis:16-3.4 and mailhog/mailhog are amd64-only. On Linux arm64 there is
# no emulation layer, so use multi-arch equivalents (see docs/DECISIONS.md).
ifeq ($(shell uname -sm),Linux aarch64)
export POSTGIS_IMAGE ?= imresamu/postgis:16-3.4
export MAIL_IMAGE ?= axllent/mailpit:v1.35
endif

# Local development defaults. These match docker-compose.yml and are not secrets.
export MAACH_ENV ?= development
# The API listens on this machine only. Its signing secret below is in this
# file for everyone to read, so anyone who can reach the port can sign
# themselves in as anybody. To try the app from a phone on the same network,
# start it with HTTP_ADDR=:8080 on a network you trust.
export HTTP_ADDR ?= 127.0.0.1:8080
export DATABASE_URL ?= postgres://maach:maach@localhost:5432/maach?sslmode=disable
export REDIS_URL ?= redis://localhost:6379/0
export WEB_ORIGIN ?= http://localhost:3000
# Development-only signing secret; production refuses any secret containing "dev-only".
export AUTH_SECRET ?= dev-only-secret-never-use-outside-local-development
# Sign-in codes go to the local mail catcher (http://localhost:8025) instead of SMS.
export SMS_PROVIDER ?= smtp
export SMTP_ADDR ?= localhost:1025
# Where the web app reaches the API.
export NEXT_PUBLIC_API_URL ?= http://localhost:8080
# Where the web app uploads and shows review photographs: LocalStack's address.
export NEXT_PUBLIC_MEDIA_ORIGIN ?= http://localhost:4566
# Where the web app uploads a shop's documents: LocalStack again, another bucket.
export NEXT_PUBLIC_DOCUMENTS_ORIGIN ?= http://localhost:4566
# KYC documents and review photographs go to LocalStack, each to a bucket of
# its own. It only accepts presigned URLs signed with the credentials "test",
# so these override whatever AWS identity the shell carries.
export AWS_REGION ?= ap-south-1
export S3_ENDPOINT ?= http://localhost:4566
export S3_KYC_BUCKET ?= maach-kyc-dev
export S3_MEDIA_BUCKET ?= maach-media-dev
export AWS_ACCESS_KEY_ID := test
export AWS_SECRET_ACCESS_KEY := test
unexport AWS_SESSION_TOKEN AWS_PROFILE
# The local accounts created by `make seed`: an admin, and the owner of the first
# demo store. The other demo stores belong to the numbers after SEED_VENDOR_PHONE.
SEED_ADMIN_PHONE ?= +919000000001
SEED_VENDOR_PHONE ?= +919000000002
# Integration tests create and drop their own databases and S3 buckets on these
# servers and use a separate Redis database index.
export TEST_DATABASE_URL ?= postgres://maach:maach@localhost:5432/maach?sslmode=disable
export TEST_REDIS_URL ?= redis://localhost:6379/15
export TEST_S3_ENDPOINT ?= http://localhost:4566

API_DIR := services/api
K6 ?= k6

.PHONY: help
help: ## List targets
	@grep -hE '^[a-zA-Z0-9_-]+:.*## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*## "} {printf "  %-16s %s\n", $$1, $$2}'

# --- local stack -------------------------------------------------------------

.PHONY: up
up: ## Start Postgres, Redis, LocalStack and the mail catcher; create the buckets, migrate and seed
	$(COMPOSE) up -d
	COMPOSE="$(COMPOSE)" ./scripts/wait-for-stack.sh
	COMPOSE="$(COMPOSE)" ./scripts/init-localstack.sh
	$(MAKE) migrate
	$(MAKE) seed

.PHONY: down
down: ## Stop the local stack (data volumes are kept)
	$(COMPOSE) down

# Web Push keys. Every installation has its own, so this one's are made the
# first time they are needed and kept out of git. Delete the file to turn push
# off locally; browsers that subscribed against a deleted key must subscribe again.
PUSH_ENV := .env.push
$(PUSH_ENV):
	cd $(API_DIR) && go run ./cmd/api vapid-keys > $(CURDIR)/$(PUSH_ENV).tmp
	echo 'VAPID_SUBJECT=mailto:dev@example.com' >> $(PUSH_ENV).tmp
	mv $(PUSH_ENV).tmp $(PUSH_ENV)

.PHONY: dev
dev: up $(PUSH_ENV) ## Start the local stack, migrate, and run the API on :8080
	set -a && . ./$(PUSH_ENV) && set +a && cd $(API_DIR) && go run ./cmd/api

.PHONY: worker
worker: $(PUSH_ENV) ## Run the background worker (declines unanswered orders after ten minutes, sends push notifications)
	set -a && . ./$(PUSH_ENV) && set +a && cd $(API_DIR) && go run ./cmd/api worker

.PHONY: web
web: ## Run the Next.js app on :3000
	pnpm --filter @maach/web dev

# --- database ----------------------------------------------------------------

.PHONY: migrate
migrate: ## Apply pending migrations
	cd $(API_DIR) && go run ./cmd/api migrate up

.PHONY: migrate-down
migrate-down: ## Roll back the most recent migration
	cd $(API_DIR) && go run ./cmd/api migrate down

.PHONY: seed
seed: ## Local seed data: an admin (SEED_ADMIN_PHONE) and six stocked demo stores (the first owned by SEED_VENDOR_PHONE); codes arrive at http://localhost:8025
	cd $(API_DIR) && go run ./cmd/api grant-admin $(SEED_ADMIN_PHONE)
	cd $(API_DIR) && go run ./cmd/api seed-demo $(SEED_VENDOR_PHONE)

.PHONY: sqlc
sqlc: ## Regenerate internal/dbgen from queries/ and migrations/
	cd $(API_DIR) && sqlc generate

.PHONY: migrate-status
migrate-status: ## Show applied and pending migrations
	cd $(API_DIR) && go run ./cmd/api migrate status

# --- checks ------------------------------------------------------------------

.PHONY: test
test: test-api ## Run every test suite

# The API's own package gives every test a database of its own and runs for
# several minutes under the race detector. Go stops a package at ten minutes
# unless told otherwise, which a slow or busy machine can reach; twenty is the
# limit here and in CI, so that a timeout means something is stuck.
.PHONY: test-api
test-api: ## Go tests against the real Postgres and Redis (run `make up` first)
	cd $(API_DIR) && go test -race -count=1 -timeout 20m ./...

.PHONY: test-api-short
test-api-short: ## Go unit tests only, no services needed
	cd $(API_DIR) && go test -race -count=1 -short ./...

# The browser suite drives the running app: the API, the worker and a
# production build of the web app, on a seeded database. It looks for them
# where this file puts them unless told otherwise; e2e/README.md has the rest.
export E2E_WEB_URL ?= $(WEB_ORIGIN)
export E2E_API_URL ?= $(NEXT_PUBLIC_API_URL)
export E2E_DATABASE_URL ?= $(DATABASE_URL)
export E2E_REDIS_URL ?= $(REDIS_URL)
export E2E_S3_URL ?= $(S3_ENDPOINT)

.PHONY: e2e
e2e: ## Browser walkthroughs, accessibility scans and the slow-phone run against a running stack (E2E_ARGS narrows it; see e2e/README.md)
	pnpm --filter @maach/e2e exec playwright test $(E2E_ARGS)

.PHONY: lint
lint: lint-api lint-web ## Lint everything

# --- the suite through a pooler ------------------------------------------------
#
# PgBouncer in transaction mode, in front of the same Postgres, configured by
# deploy/pgbouncer/pgbouncer.ini. `make test-pooled` then runs every Go test
# with the application's pool going through it, signed in as the role that may
# only read and write rows. It is how "works behind a pooler" is known.
CONTAINER ?= $(shell if command -v docker >/dev/null 2>&1; then echo docker; else echo podman; fi)
PGBOUNCER_IMAGE ?= docker.io/edoburu/pgbouncer:v1.24.1-p1
POOLER_PORT ?= 6432
export TEST_DATABASE_POOLER_URL_DEFAULT := postgres://maach_app:maach_app_local@localhost:$(POOLER_PORT)/maach?sslmode=disable

.PHONY: pooler-up
pooler-up: ## Create the application's database roles and start PgBouncer on :6432
	cd $(API_DIR) && DATABASE_URL="$(TEST_DATABASE_URL)" DB_APP_PASSWORD=maach_app_local DB_BROWSE_PASSWORD=maach_browse_local \
		go run ./cmd/api db-roles apply
	-$(CONTAINER) rm -f maach-pgbouncer >/dev/null 2>&1
	$(CONTAINER) run -d --name maach-pgbouncer --network host --add-host postgres:127.0.0.1 \
		-v "$(CURDIR)/deploy/pgbouncer/pgbouncer.ini:/etc/pgbouncer/pgbouncer.ini:ro" \
		-v "$(CURDIR)/deploy/pgbouncer/userlist.local.txt:/etc/pgbouncer/userlist.txt:ro" \
		$(PGBOUNCER_IMAGE) pgbouncer /etc/pgbouncer/pgbouncer.ini
	@for _ in $$(seq 1 40); do \
		(exec 3<>/dev/tcp/127.0.0.1/$(POOLER_PORT)) 2>/dev/null && exit 0; sleep 0.25; \
	done; echo "PgBouncer did not come up; see: $(CONTAINER) logs maach-pgbouncer" >&2; exit 1

.PHONY: pooler-down
pooler-down: ## Stop PgBouncer
	-$(CONTAINER) rm -f maach-pgbouncer

.PHONY: test-pooled
test-pooled: ## Go tests with the application's pool going through PgBouncer (run `make pooler-up` first)
	cd $(API_DIR) && TEST_DATABASE_POOLER_URL="$(TEST_DATABASE_POOLER_URL_DEFAULT)" go test -count=1 -timeout 20m ./...

.PHONY: lint-api
lint-api: ## go vet, golangci-lint and sqlc drift check
	cd $(API_DIR) && go vet ./... && golangci-lint run && sqlc diff

.PHONY: lint-web
lint-web: ## Token and API client drift checks, ESLint and TypeScript
	pnpm --filter @maach/design-tokens check
	pnpm --filter @maach/api-client check
	pnpm --filter @maach/api-client typecheck
	pnpm --filter @maach/web lint
	pnpm --filter @maach/web typecheck
	pnpm --filter @maach/e2e typecheck

.PHONY: api-client
api-client: ## Regenerate packages/api-client from services/api/openapi.yaml
	pnpm --filter @maach/api-client generate

.PHONY: tokens
tokens: ## Regenerate packages/design-tokens/theme.css from tokens.json
	pnpm --filter @maach/design-tokens build

.PHONY: smoke
smoke: ## k6 smoke test against a running API
	$(K6) run load/smoke.js

.PHONY: load-orders
load-orders: ## k6: a rush on one fish; fails if stock and orders disagree (scratch database, API with TRUSTED_PROXY_HOPS=1)
	$(K6) run load/orders.js

.PHONY: load-nearby
load-nearby: ## k6: GET /v1/vendors at 500 rps, p95 under 150 ms (API must run with TRUSTED_PROXY_HOPS=1)
	$(K6) run load/nearby.js

# The two below need the made-up city of `api seed-load` and the file of
# tokens it writes; load/README.md has the whole procedure.
.PHONY: load-journeys
load-journeys: ## k6: SESSIONS people using the app at once, against the launch thresholds (needs FIXTURE; see load/README.md)
	$(K6) run load/journeys.js

.PHONY: load-capacity
load-capacity: ## k6: the read path at a fixed or climbing request rate (needs FIXTURE; see load/README.md)
	$(K6) run load/capacity.js
