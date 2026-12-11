# MAACH (working name) — Fish delivery platform. Agent handoff

You are building a production-grade, multi-vendor fresh fish ordering and delivery platform for India (launch city: Kolkata). Read this whole file before writing code. Where this file says "decide", the owner (Vill) has already decided. Where it says "OPEN", ask once, then proceed with the stated default.

## 0. Ground rules for the agent

- No placeholder or demo code paths in `main`. Every feature you add works end to end against a real Postgres, Redis and the real payment sandbox.
- Every migration is reversible. Every API endpoint has a handler test. Every state transition in the order machine has a test.
- No speculative abstraction. One Go service, one Next.js app with route groups per role. No microservices, no message broker, no GraphQL.
- Commit small, conventional commits (`feat:`, `fix:`, `chore:`, `infra:`, `test:`). Open a PR per milestone section below.
- Before any destructive DB or infra action, stop and ask.
- Match the Figma design tokens in section 7 exactly. Do not invent a different visual style.
- Keep a `docs/DECISIONS.md` log. One line per decision you make that this file does not cover.

## 1. Product

### Roles
1. **Customer**: sign in, set delivery address, see vendors whose delivery circle covers that address, browse fish, order by weight and cut, pay (UPI/card/COD), track order.
2. **Vendor** (fish shop): register store, get admin approval, set hours and delivery radius, manage catch inventory (price per kg, stock in kg, cuts), accept/decline orders, mark prepared and ready, see payouts and history.
3. **Admin** (super admin): approve/reject store registrations, view orders, suspend vendors, manage the global fish catalogue.
4. **Delivery partner**: phase 2. Schema includes it; no UI at launch. At launch vendors self-deliver.

### Scale targets
- 1 to 2 lakh registered customers in year one.
- Design for 5,000 concurrent active sessions and ~300 orders/minute at peak (evening, 5 to 8 pm). This is a load-test target, not a reason to over-build. One Postgres primary with a read replica, Redis, and 3 to 6 API pods must pass it.

### Core domain facts (do not get these wrong)
- Fish is sold **by weight** (grams), never by unit. Price is per kg. A line item is `(vendor_item, quantity_grams, cut_type)`.
- Cuts: `whole`, `cleaned`, `steaks`, `fillet`, `bengali_cut` (ring cut), `curry_cut`. Vendor chooses which cuts each item offers. Cutting can carry a per-kg surcharge.
- Stock changes fast (morning catch, sold out by noon). Vendors need one-tap "out of stock" and a bulk "mark all in stock / all out" action.
- Delivery eligibility is **vendor-centric**: each vendor has a location and `delivery_radius_m`. A customer address is eligible if `ST_DWithin(vendor.location, address.location, vendor.delivery_radius_m)`.
- Vendor availability: `accepting_orders` toggle, weekly hours, vacation mode. Orders are refused outside hours.
- Money is stored in **integer paise**. Never floats.
- Names in English and Bengali (`name_en`, `name_bn`). Tamil may come later; keep names in a JSONB `names` column keyed by locale rather than fixed columns.

## 2. Stack (decided)

| Layer | Choice | Notes |
|---|---|---|
| Web (customer, vendor, admin) | Next.js 15 App Router, TypeScript strict, Tailwind, shadcn/ui, PWA (next-pwa or serwist) | Route groups `(customer)`, `(vendor)`, `(admin)`. Mobile-first. Installable. |
| API | Go 1.23, `chi` router, `pgx/v5`, `sqlc` for queries, `goose` migrations, `zap` logging, `otel` tracing | Single binary `cmd/api`. Separate `cmd/worker` for background jobs (same repo, same module). |
| DB | Postgres 16 + PostGIS 3.4 | Managed (RDS) in prod. GIST index on every geography column. |
| Cache/queues | Redis 7 | Sessions, OTP, rate limits, stock reservation TTLs, a simple job queue (asynq). |
| Auth | Phone OTP (primary, India) via MSG91; Google OAuth (secondary). Own JWT issuance. | No Clerk/Auth0: cost at 2 lakh users and OTP routing in India are reasons. |
| Payments | Razorpay (Orders API + webhooks). COD as a vendor-enabled option. | |
| Files | S3 + CloudFront, presigned uploads from the browser | Product photos, vendor KYC docs (private bucket, never public). |
| Notifications | Web Push (customer + vendor), SMS via MSG91 for order events, WhatsApp later | |
| Maps | Google Maps Places for address autocomplete; Mapbox or OSM tiles for display (cheaper) | |
| Infra | Docker, Kubernetes (EKS), Terraform, GitHub Actions (CI), Argo CD (CD), Helm charts in-repo | |
| Observability | OpenTelemetry → Grafana stack (Prometheus, Loki, Tempo). Sentry for frontend. | |
| Load test | k6 scripts in `load/` | |

## 3. Repository layout (monorepo)

```
maach/
  apps/
    web/                 Next.js (all three roles)
  services/
    api/                 Go: cmd/api, cmd/worker, internal/...
  packages/
    api-client/          TS client generated from the OpenAPI spec
    design-tokens/       tokens.json + tailwind preset
  infra/
    terraform/           vpc, eks, rds, elasticache, s3, cloudfront, iam
    helm/                charts: api, worker, web
    argocd/              app-of-apps
  design/
    vendor/              the 13 Figma PNG exports (already provided)
  load/                  k6
  docs/
    HANDOFF.md           this file
    DECISIONS.md
    API.md               generated from openapi.yaml
  docker-compose.yml     postgres+postgis, redis, mailhog, localstack(s3)
  Makefile
```

Go internal layout: `internal/{auth,users,vendors,catalog,inventory,orders,payments,geo,notify,admin}` each with `handler.go`, `service.go`, `repo.go` (sqlc), `*_test.go`. Shared: `internal/platform/{db,redis,httpx,otel,config}`.

## 4. Data model

Write these as goose migrations in order. Types: `id` is `uuid` default `gen_random_uuid()`; all tables have `created_at`, `updated_at` timestamptz.

```sql
-- identities
users(id, phone text unique, phone_verified_at, email text unique null, google_sub text unique null,
      name text, role text check (role in ('customer','vendor','admin','delivery')), status text default 'active',
      locale text default 'en', last_login_at)

sessions(id, user_id fk, refresh_token_hash text unique, user_agent, ip inet, expires_at, revoked_at)

addresses(id, user_id fk, label text, line1, line2, landmark, city, pincode text, location geography(Point,4326) not null,
          is_default bool, deleted_at)
  index gist(location)

-- vendors
vendors(id, owner_user_id fk users, name text, slug text unique, description, phone, email,
        line1, line2, city, pincode, location geography(Point,4326) not null, delivery_radius_m int not null default 5000,
        accepting_orders bool default false, vacation_mode bool default false,
        status text check (status in ('draft','pending_review','approved','rejected','suspended')) default 'draft',
        cod_enabled bool default true, min_order_paise int default 0, delivery_fee_paise int default 0,
        rating_avg numeric(3,2), rating_count int, logo_key text, approved_at, rejected_reason)
  index gist(location); index (status)

vendor_hours(id, vendor_id fk, weekday smallint 0..6, opens time, closes time, closed bool)  unique(vendor_id, weekday)

vendor_documents(id, vendor_id fk, kind text ('trade_license','fssai','gst','bank_proof','id_proof'), s3_key text, status, reviewed_by, reviewed_at)

vendor_bank_accounts(id, vendor_id fk, account_holder, account_number_enc bytea, ifsc, upi_id, verified bool)

-- catalogue
fish(id, slug unique, names jsonb /* {"en":"Rohu","bn":"রুই"} */, category text ('freshwater','sea','prawn','crab','dried'),
     default_image_key, is_active bool)

cut_types(code text pk, names jsonb, sort int)  -- seeded

vendor_items(id, vendor_id fk, fish_id fk, sku text, names_override jsonb null, image_key,
             price_per_kg_paise int not null, wholesale_price_per_kg_paise int null, wholesale_min_kg numeric null,
             stock_grams int not null default 0, status text ('in_stock','out_of_stock','sold_out','hidden'),
             min_order_grams int default 500, step_grams int default 250, grade text null, tags text[],
             deleted_at)
  unique(vendor_id, fish_id); index (vendor_id, status)

vendor_item_cuts(vendor_item_id fk, cut_code fk, surcharge_per_kg_paise int default 0, pk(vendor_item_id, cut_code))

-- orders
orders(id, number text unique /* FC-20491 style, from a sequence */, customer_id fk users, vendor_id fk vendors,
       address_id fk, address_snapshot jsonb, delivery_location geography(Point,4326),
       status text not null, payment_method text ('razorpay','cod'), payment_status text ('pending','paid','failed','refunded','cod_due'),
       subtotal_paise int, cutting_paise int, delivery_fee_paise int, discount_paise int, total_paise int,
       customer_note text, decline_reason text, scheduled_slot_start timestamptz null, scheduled_slot_end null,
       accepted_at, ready_at, picked_up_at, delivered_at, cancelled_at, idempotency_key text unique)
  index (vendor_id, status, created_at desc); index (customer_id, created_at desc)

order_items(id, order_id fk, vendor_item_id fk, fish_name_snapshot jsonb, cut_code, quantity_grams int,
            price_per_kg_paise int, cut_surcharge_per_kg_paise int, line_total_paise int)

order_events(id, order_id fk, from_status, to_status, actor_user_id, actor_role, note, created_at)  -- append-only audit

stock_reservations(id, vendor_item_id fk, order_id fk, grams int, expires_at)  -- mirrors Redis TTL; reconciled by worker

payments(id, order_id fk, provider text, provider_order_id text, provider_payment_id text unique null,
         amount_paise int, status text, raw jsonb, created_at)

refunds(id, payment_id fk, amount_paise, provider_refund_id unique, status, reason)

payouts(id, vendor_id fk, period_start date, period_end date, gross_paise, commission_paise, net_paise, status, utr text, settled_at)

reviews(id, order_id fk unique, customer_id, vendor_id, rating smallint 1..5, text, created_at)

notifications(id, user_id fk, kind text, title, body, data jsonb, read_at, created_at)  index (user_id, read_at, created_at desc)

push_subscriptions(id, user_id fk, endpoint text unique, p256dh, auth, user_agent, created_at)

otp_attempts(phone text, window_start timestamptz, count int, pk(phone, window_start))  -- or do this in Redis; pick Redis

-- phase 2
delivery_partners(id, user_id fk, vehicle, status, current_location geography null, last_seen_at)
deliveries(id, order_id fk unique, partner_id fk, assigned_at, picked_up_at, delivered_at, proof_image_key)
```

Seed data: `cut_types`, ~40 `fish` rows (rohu, katla, ilish, pabda, tangra, bhetki, pomfret, tiger prawn, golda chingri, crab, etc.) with en/bn names, one approved demo vendor in Kolkata, one admin user.

## 5. Order state machine

```
created ──(razorpay paid | cod)──▶ placed ──(vendor accept)──▶ accepted ──▶ preparing ──▶ ready_for_pickup ──▶ out_for_delivery ──▶ delivered
   │                                  │                                                                                   
   └─(payment failed/expired 15m)─▶ payment_failed   └─(vendor decline, reason)─▶ declined ──▶ (auto refund if paid)
placed/accepted ──(customer cancel, before preparing)──▶ cancelled ──▶ (auto refund if paid)
any ──(admin)──▶ cancelled
```

Rules:
- Stock is **reserved** at `created` (Redis key with 15 min TTL plus `stock_reservations` row), **decremented** at `placed`, **released** on `payment_failed`, `declined`, `cancelled`.
- Decrement must be atomic: `UPDATE vendor_items SET stock_grams = stock_grams - $1 WHERE id = $2 AND stock_grams >= $1 RETURNING stock_grams`. Zero rows means out of stock; fail the order.
- Vendor must accept within 10 minutes of `placed` or the order auto-declines (worker job) with reason `vendor_timeout`.
- Order creation is idempotent on `idempotency_key` (client-generated UUID in header `Idempotency-Key`).
- Every transition writes an `order_events` row and emits a notification.
- Transitions are implemented as one function `orders.Transition(ctx, orderID, to, actor, note)` with a static allowed-transitions table. Nothing else writes `orders.status`.

## 6. API (REST, JSON, `/v1`)

Document in `openapi.yaml`; generate the TS client from it. Auth: `Authorization: Bearer <access JWT>` (15 min), refresh via httpOnly cookie on `POST /v1/auth/refresh` (30 days, rotated, stored hashed in `sessions`).

**Auth**
- `POST /auth/otp/request` {phone} → 200. Rate limit 5/phone/hour, 20/ip/hour. OTP = 6 digits, hashed in Redis, 5 min TTL, 3 verify attempts.
- `POST /auth/otp/verify` {phone, code, role?} → {access, user} + refresh cookie. Creates user on first login.
- `POST /auth/google` {id_token} → same shape.
- `POST /auth/refresh`, `POST /auth/logout`

**Customer**
- `GET/POST/PATCH/DELETE /me/addresses`
- `GET /vendors?lat&lng` → vendors covering the point, open now, ordered by distance. Cached in Redis 30s keyed by geohash(6).
- `GET /vendors/{slug}` → vendor + items (in_stock first)
- `GET /fish?q=` → catalogue search (pg_trgm on names)
- `GET /search?q=&lat&lng` → vendor_items matching fish name within coverage
- `POST /cart/price` {vendor_id, address_id, items[]} → priced quote (server computes totals; client never sends prices)
- `POST /orders` (Idempotency-Key) → creates order + Razorpay order; returns `{order, razorpay:{order_id,key_id,amount}}` or for COD moves straight to `placed`
- `GET /orders`, `GET /orders/{id}`, `POST /orders/{id}/cancel`
- `POST /orders/{id}/review`
- `GET /me/notifications`, `POST /me/notifications/read`
- `POST /me/push-subscriptions`

**Vendor** (role=vendor, must own the vendor)
- `POST /vendor/register` (store details) → status `pending_review`
- `POST /vendor/documents/presign`, `POST /vendor/documents`
- `GET/PATCH /vendor/profile` (hours, radius, accepting_orders, vacation_mode, cod_enabled, fees)
- `GET /vendor/items`, `POST /vendor/items`, `PATCH /vendor/items/{id}` (price, stock, status, cuts), `POST /vendor/items/bulk-status` {status}
- `GET /vendor/orders?status=` , `GET /vendor/orders/{id}`
- `POST /vendor/orders/{id}/accept | decline {reason} | preparing | ready | out-for-delivery | delivered`
- `GET /vendor/payouts`, `GET /vendor/stats` (today's orders, revenue, low stock)

**Admin** (role=admin)
- `GET /admin/vendors?status=`, `POST /admin/vendors/{id}/approve | reject {reason} | suspend`
- `GET /admin/orders`, `POST /admin/orders/{id}/cancel`
- `GET/POST/PATCH /admin/fish`

**Webhooks**
- `POST /webhooks/razorpay` verify `X-Razorpay-Signature` (HMAC), idempotent on `payment_id`, handles `payment.captured`, `payment.failed`, `refund.processed`.

**Realtime**: `GET /orders/{id}/events` as SSE for customers; vendor order list polls every 10s plus Web Push. No WebSockets at launch.

## 7. Design system (from the Figma vendor screens)

Put the 13 PNGs in `design/vendor/` and look at them before building each vendor screen. Reproduce them, do not reinterpret.

Tokens (`packages/design-tokens/tokens.json`, exposed as a Tailwind preset):

```
color.primary        #145DEB    buttons, active tabs, links, icons
color.primary.soft   #E8F0FE    icon circles, selected card background
color.bg             #F1F6FF    page background
color.surface        #FFFFFF    cards
color.border         #E0EAF5
color.text           #0F274A    headings
color.text.secondary #4B5D77
color.text.muted     #A5AEBB
color.success        #1E9E6A  on #E7F7F2
color.warning        #B7791F  on #FFF4E5
color.danger         #D64545  on #FDECEC
radius.card 12px   radius.button 10px   radius.chip 999px
shadow.card  0 1px 2px rgba(15,39,74,0.04)
spacing: 16px page gutter, 12px between cards, 20px card padding
font: Inter (OPEN: confirm from Figma text panel; fallback Inter). Headings 600, body 400, 14/16/20/24 scale.
```

Component inventory (shadcn base, restyled): top bar with back chevron + title + subtitle; card; list row with leading icon, title, subtitle, trailing chevron; segmented tabs (All / Orders / Store / Payments); status chip (Delivered green, Declined red, Pending amber, Live/Active green, Verified green); toggle; stepper (−  1 kg  +); 6-box OTP input; full-width primary button with trailing chevron; secondary outline button; destructive red button; bottom sheet modal (decline reason); checklist card with checkbox; info banner (icon + text, light blue or mint); large icon-in-circle status hero (ready, under review, published).

Vendor screens to build, with routes:

| Figma file | Route |
|---|---|
| Vendor phone OTP, OTP verification | `/vendor/login`, `/vendor/login/verify` |
| Review store registration (step 2 of 2) | `/vendor/register`, `/vendor/register/review` |
| Verification pending | `/vendor/pending` |
| Vendor account | `/vendor/account` |
| Store hours | `/vendor/account/hours` |
| Edit stock & price | `/vendor/items/[id]` |
| Product published | `/vendor/items/[id]/published` |
| Catch Inventory (long screen) | `/vendor/items` (list with bulk actions; use the 13-screen style, not the MAACH-header style) |
| Prepare accepted order (checklist) | `/vendor/orders/[id]` state accepted/preparing |
| Decline order (bottom sheet) | same route, modal |
| Ready for pickup | same route, state ready |
| Vendor notifications | `/vendor/notifications` |
| Order history | `/vendor/orders/history` |

Not in Figma, build in the same style: `/vendor` (today dashboard: new orders count, revenue, low stock), `/vendor/orders` (new/active tabs), `/vendor/payouts`.

Customer screens (no Figma yet; build with the same tokens, designer will replace later): `/` (address picker + vendors near you), `/login`, `/v/[slug]` (vendor page), `/search`, `/cart`, `/checkout`, `/orders`, `/orders/[id]` (live status timeline), `/account`, `/account/addresses`.

Admin: `/admin` plain shadcn tables. No design work.

## 8. Security and correctness checklist

- All prices computed server-side from DB rows at order time; snapshot them into `order_items`.
- Vendor endpoints check `vendor.owner_user_id == jwt.sub` on every request (middleware loads vendor once).
- OTP: constant-time compare, hashed at rest, rate-limited, never logged.
- Razorpay secret and MSG91 key only in the API, never in the web bundle. Webhook signature verified before parsing.
- KYC documents in a private bucket; presigned GET valid 5 min, admin only.
- Bank account numbers encrypted with AES-GCM (key from KMS/env), shown masked.
- Input validation on every handler (`go-playground/validator`). Pincode 6 digits, phone E.164 `+91`.
- CORS locked to the web origin. CSRF: refresh cookie `SameSite=Strict`.
- Structured logs with request id, user id, vendor id. No PII in logs beyond ids.
- DB: connection pool max 20 per pod. Every list endpoint paginated (cursor). Statement timeout 5s.
- Health: `/healthz` (liveness), `/readyz` (DB + Redis ping).

## 9. Infra

- `docker-compose.yml` for local: postgis/postgis:16-3.4, redis:7, localstack (s3), mailhog. `make dev` brings it up and runs migrations and seeds.
- Terraform (`infra/terraform`): VPC (2 AZ), EKS (managed node group, t3.medium x3 to start, cluster autoscaler), RDS Postgres 16 (db.t4g.medium, PostGIS enabled, 1 read replica), ElastiCache Redis (cache.t4g.small), S3 x2 (public assets, private docs), CloudFront, ACM, Route53, IAM roles for service accounts, ECR. Remote state in S3 + DynamoDB lock. Separate `dev` and `prod` workspaces.
- Helm charts: `api` (HPA 3 to 10 pods on CPU 60%, PDB, resources 250m/512Mi), `worker` (1 to 2), `web` (Next standalone, 2 to 6). Ingress via AWS Load Balancer Controller, TLS from ACM. External Secrets Operator pulling from AWS Secrets Manager.
- GitHub Actions: `ci.yml` (go vet, golangci-lint, go test with postgis service container, sqlc diff check, next lint + typecheck + build, k6 smoke), `release.yml` (build and push images tagged by sha, bump image tag in `infra/helm/values-*.yaml`). Argo CD watches the helm path.
- Observability: OTel SDK in Go and Next, Prometheus metrics (`http_request_duration_seconds` by route and status, `orders_total` by status, `stock_decrement_conflicts_total`), Loki logs, Tempo traces. Grafana dashboards committed as JSON. Alerts: 5xx rate > 1% 5m, p95 > 800ms 5m, webhook failures, worker queue depth.
- Backups: RDS automated 7 day, plus nightly `pg_dump` to S3.

## 10. Milestones (each is a PR with a demo note in the description)

**M0: Skeleton (day 1 to 2)**
Monorepo, Makefile, docker-compose, Go service with `/healthz`, migrations 001 to 004 (users, sessions, addresses, vendors), Next app with three route groups and the design token preset, CI green. Done when `make dev` then `curl localhost:8080/healthz` works and `pnpm dev` shows a styled empty vendor login.

**M1: Auth + vendor onboarding (day 3 to 6)**
OTP request/verify with MSG91 sandbox, Google sign-in, JWT + refresh rotation, vendor register flow (all Figma onboarding screens), document upload via presigned S3, admin approve/reject page. Done when a new vendor can register on a phone, admin approves, vendor lands on `/vendor`.

**M2: Catalogue + inventory (day 7 to 10)**
Fish seed, vendor items CRUD, cuts, bulk status, item list and edit screens pixel-matched to Figma, hours and radius settings. Done when a vendor can list 10 fish with stock and prices and toggle the store open.

**M3: Customer discovery (day 11 to 14)**
Address autocomplete and save, PostGIS coverage query, vendor list and page, search. Load test `GET /vendors` at 500 rps p95 < 150ms with cache. Done when a customer at a Kolkata address sees only vendors whose circle covers it.

**M4: Orders + payments (day 15 to 21)**
Cart pricing, order creation with reservation, Razorpay checkout and webhook, COD, state machine with tests, vendor accept/decline/prepare/ready/delivered screens from Figma, customer order tracking with SSE, auto-decline worker, refunds. Done when a real sandbox payment produces a delivered order with correct stock and an audit trail.

**M5: Notifications, history, payouts (day 22 to 25)**
Web Push, SMS on placed/accepted/ready/delivered, vendor notifications screen, order history with filters, payouts table and admin settle action, reviews.

**M6: Infra + hardening (day 26 to 30)**
Terraform apply to dev, Helm deploy via Argo CD, observability stack, alerts, k6 full scenario (5,000 VUs browsing, 300 orders/min for 10 min) passing with p95 < 500ms on API and zero stock oversells, backup restore drill, security review of section 8. Done when prod URL serves the app behind TLS and the dashboard shows traffic.

## 11. OPEN items (ask once, then use the default)

1. Brand name: screens show both "MAACH" and "FreshCatch Vendor". Default: `MAACH` in UI, `maach` in code.
2. Font family: confirm from Figma. Default: Inter.
3. Commission percentage per order for payouts. Default: 10%, stored as a per-vendor column `commission_bps` default 1000.
4. Delivery fee model: flat per vendor, or distance-based. Default: flat per vendor, with `free_delivery_above_paise`.
5. Scheduled delivery slots (morning/evening) or ASAP only at launch. Default: ASAP, schema keeps slot columns.
6. Launch city bounds for address validation. Default: Kolkata Municipal Corporation plus Howrah, Salt Lake, New Town.
