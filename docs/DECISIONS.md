# Decisions

One line per decision that `docs/HANDOFF.md` does not cover. Newest milestone last.

## M0: Skeleton (2026-12-11)

**OPEN items (handoff section 11), defaults in use until the owner says otherwise**

- OPEN 1: brand is `MAACH` in UI copy and `maach` in code.
- OPEN 2: font is Inter (loaded with `next/font`), pending confirmation from the Figma text panel.
- OPEN 3: commission is per vendor, `vendors.commission_bps` default 1000 (10%).
- OPEN 4: delivery fee is flat per vendor (`delivery_fee_paise`) with nullable `free_delivery_above_paise`; NULL means the fee always applies.
- OPEN 5: ASAP delivery only; slot columns arrive with the orders table in M4.
- OPEN 6: launch bounds are KMC plus Howrah, Salt Lake and New Town; enforced with address validation in M3.

**API and toolchain**

- (Superseded on 2026-12-21: the API now builds with Go 1.26, see "Security review".) Go 1.23 as the handoff specifies, but it is past upstream support (current is 1.27): chi, pgx, go-redis and goose are pinned to their last releases that build on 1.23 (v5.3.2, v5.7.6, v9.18.0, v3.26.0). Recommend raising the Go version before launch; it is a `go.mod` and CI variable change.
- Go module path is `maach/services/api` (no host prefix) until the repository's permanent home is known.
- Migrations are embedded in the API binary and run as `api migrate up|down|status` (goose as a library), so one image serves both the API and the deploy-time migration job.
- `migrate down` rolls back one step only; no "reset" or "down to zero" command is exposed, because the handoff requires asking before destructive DB actions.
- The migrator opens its own connection so that DDL is not cut off by the pool's 5 s statement timeout.
- Access logs record the matched route pattern, never the raw URL or client IP, so phone numbers and coordinates in paths and queries cannot reach the logs.
- Inbound `X-Request-Id` is accepted only if it matches `[A-Za-z0-9._-]{8,64}`; otherwise a new id is generated.
- `/readyz` reports each dependency as `ok` or `unavailable`; the underlying error goes to the log only.
- Integration tests create a throwaway database per test on `TEST_DATABASE_URL` and fail (not skip) when it is unset, unless `-short` is passed.

**Schema**

- `updated_at` is maintained by a `set_updated_at()` trigger on every table; a catalog test enforces timestamps, the trigger and a GIST index per geography column for all future migrations.
- PostGIS is created in `00003_addresses` (first geography column) and dropped by its down migration.
- `users.phone` is nullable so Google-only accounts can exist; a check requires `phone` or `google_sub`.
- Phone format (`+91` plus a 10-digit mobile starting 6 to 9) and 6-digit pincodes are enforced by check constraints as well as handler validation.
- Emails are stored lowercase (check constraint) so the unique index is case-insensitive in effect.
- `users.status` is limited to `active` and `suspended`.
- `vendors.owner_user_id` is unique: one store per owner, which is what lets vendor middleware resolve the store from the JWT subject.
- `vendors.delivery_radius_m` is capped at 50,000 m so coverage queries can pre-filter on the GIST index with a constant distance before applying each vendor's radius.
- `addresses` has a partial unique index allowing one live default address per user.

**Local stack**

- On Linux arm64 the Makefile substitutes `imresamu/postgis:16-3.4` and `axllent/mailpit` because `postgis/postgis:16-3.4` and `mailhog/mailhog` are amd64-only; compose defaults stay as the handoff lists them.
- `make up` polls readiness with `compose exec` rather than `compose up --wait`, because rootless podman on cgroupfs never schedules healthchecks and `--wait` hangs.
- LocalStack is pinned to 3.8 for reproducible local runs.

**Web**

- Tailwind v4 is used, so the "Tailwind preset" is `packages/design-tokens/theme.css`, an `@theme` block generated from `tokens.json`, committed, and checked for drift in CI.
- Tailwind's default colour palette is removed; only token colours exist, so off-palette classes do not compile.
- The "on" backgrounds for success, warning and danger are named `*.soft`, matching `primary.soft`.
- Font sizes are authored in px in `tokens.json` and emitted in rem so the user's browser font setting still scales the UI.
- shadcn/ui semantic colour names are aliased to tokens in `apps/web/src/app/globals.css`, so generated components need no colour edits.
- ESLint 9 is used because `eslint-config-next` 15 does not accept ESLint 10; TypeScript stays on 5.9 because TypeScript 7 (the native rewrite) has not been verified with Next.js 15 here.
- Lint runs through the ESLint CLI, not `next lint`, which is deprecated in Next 15.5.
- `lucide-react` is held one release back to satisfy pnpm's minimum release age check instead of exempting it.

**CI**

- GitHub Actions are pinned by commit SHA with the version in a trailing comment.

**Deferred to the milestone that first needs them**

- Seed data for the catalogue and demo vendor: M2.
- `cmd/worker`: with the first background job.
- PWA manifest and service worker: M5, with Web Push.
- OpenTelemetry, Prometheus metrics, Sentry, Dockerfiles, Helm, Terraform: M6.

## M1: Auth + vendor onboarding (in progress, 2026-12-11)

**Auth**

- One `AUTH_SECRET` is configured; the JWT signing key and the OTP HMAC key are derived from it per purpose, so they are never the same bytes.
- Access tokens are HS256 (one service issues and verifies them) with claims `sub`, `role`, `sid`, `iat`, `exp`, `iss=maach`.
- OTPs are stored as an HMAC keyed by a server secret, not a bare hash: six digits can be brute-forced offline from an unkeyed hash.
- The third wrong guess burns the code (the caller gets `otp_attempts_exceeded` and must request a new one); a new request replaces any pending code.
- `role` on OTP verify accepts only `customer` or `vendor`. A new user gets it; an existing customer who signs in with `vendor` becomes a vendor; nothing else changes a role there. Admins are created only with `api grant-admin`.
- Customer-facing endpoints will be open to any signed-in user, so a vendor or admin can also place orders; `vendor` and `admin` roles add their own route groups.
- Refresh tokens are opaque 256-bit values stored as SHA-256. Rotation is a single guarded UPDATE, so concurrent refreshes have one winner.
- Refresh reuse detection: a token replayed more than 10 s after it was rotated revokes every session of that user; within 10 s it is just rejected (two tabs racing).
- Logout deletes the session row, so a stale tab replaying a logged-out token is a plain 401 and not a reuse alarm. Access tokens already issued remain valid for up to 15 minutes.
- The refresh cookie is scoped to `Path=/v1/auth`; `Secure` is set in production only so local http development works from a phone on the LAN.
- A suspended user is refused at verify and at refresh; an access token already issued lives out its 15 minutes.
- OTP rate-limit windows are fixed, starting at the first request (5 per phone, 20 per address, per hour).
- Client address for rate limiting comes from `X-Forwarded-For` only when `TRUSTED_PROXY_HOPS` is set (1 behind the AWS load balancer); otherwise the TCP peer is used.
- `/v1/auth/google` is not built yet: it needs the Google OAuth client ID to verify against.

**SMS**

- MSG91 is called on its v5 OTP endpoint with our own code in the JSON body (never the URL) and the `authkey` header. It has been tested against a local HTTP server only; it has not yet been run against MSG91 itself because no credentials are available.
- For local development `SMS_PROVIDER=smtp` delivers the code as an email to the mail catcher from docker-compose (http://localhost:8025). This keeps codes out of logs and lets a developer sign in without SMS credentials; the API refuses to start with it in production.
- Production also refuses to start with the development `AUTH_SECRET` from the Makefile.

**Vendors and admin**

- `POST /v1/vendor/register` on a store that is `draft` or `rejected` updates and resubmits it; otherwise it is `409 already_registered`. The slug is kept on resubmission.
- Slugs are derived from the store name; a collision or a name with no ASCII letters gets a short random suffix or the base `store`.
- Vendors may choose a delivery radius of 500 m to 15 km at registration (default 5 km); the database cap stays at 50 km.
- Store location must fall inside `geo.LaunchArea`, a bounding box (lat 22.40 to 22.70, lng 88.20 to 88.55) around KMC, Howrah, Salt Lake and New Town. It is an approximation, not ward polygons.
- Admin review transitions: approve from `pending_review` or `suspended`; reject (reason required) from `pending_review`; suspend from `approved`. Any status other than `approved` also clears `accepting_orders`.
- There is no column for who approved a store; the admin's user id is in the structured log line for each change.
- `rating_avg` is left out of the vendor JSON until reviews exist (M5).
- Geography columns map to `geo.Point`, which reads PostGIS hex EWKB and writes EWKT, so sqlc queries can select them directly.
- List endpoints return `{items, next_cursor}` with an opaque keyset cursor over `(created_at, id)`; `limit` is 1 to 100, default 20.

**KYC documents**

- Upload is three steps: `POST /v1/vendor/documents/presign`, a browser `PUT` straight to S3, then `POST /v1/vendor/documents` with the returned key. The API never sees the file bytes.
- Accepted files are PDF, JPEG and PNG up to 10 MiB. The content type and exact size are part of the presigned signature, so S3 itself refuses a different file.
- Object keys are `vendors/<vendor id>/<kind>/<random>.<ext>`. A new key per upload means an upload can never overwrite a document already on file; attaching checks the key's prefix against the caller's store.
- One current document per kind per store (`UNIQUE (vendor_id, kind)`). Uploading again replaces the row, returns it to `pending` and deletes the old object.
- An upload that is presigned and sent but never attached stays in the bucket. Presigning is limited to 30 per store per hour to bound this; a lifecycle rule for such objects belongs with the bucket's Terraform in M6.
- `vendor_documents` adds `content_type`, `size_bytes`, `created_at` and `updated_at` to the columns in the handoff, and `status` is `pending`, `approved` or `rejected`. There is no per-document review endpoint yet; the admin approves or rejects the store as a whole.
- `GET /v1/admin/vendors/{id}/documents` (not in the handoff's endpoint list) is how an admin gets the 5-minute links section 8 requires. It is not paginated because a store has at most five documents, and each call is logged with the admin's id.
- The S3 code is `internal/platform/storage`. `S3_ENDPOINT` points it at LocalStack; unset, it uses AWS with the standard credential chain.
- AWS SDK modules are pinned to the last releases that build on Go 1.23 (`service/s3` v1.96.2, `config` v1.32.10), for the reason given under M0.
- LocalStack runs with `S3_SKIP_SIGNATURE_VALIDATION=0` so that tests exercise signature and expiry checks. It only accepts the credentials `test`/`test`, which the Makefile forces for its targets.
- LocalStack does not enforce bucket privacy, so "an unsigned request is refused" is not tested locally; it has to be checked against the real bucket in M6.

**Web sign-in and admin**

- The access token is held in memory only (`apps/web/src/lib/api.ts`), never in `localStorage`. A page load restores the session by calling `/v1/auth/refresh` with the httpOnly cookie, so a signed-out visitor produces one expected 401 per load.
- Refresh calls from one tab are single-flight, because the API rotates the cookie on each one. The client refreshes 30 seconds before the access token expires rather than retrying after a 401.
- `NEXT_PUBLIC_API_URL` is required for a production build (the build fails without it); `next dev` falls back to `http://localhost:8080`.
- `/login` is the one sign-in screen for customers and admins, built from the tokens (no Figma). `?next=` only accepts a path on the same site.
- `/admin` is guarded in the browser for convenience only; the API enforces the role. Admin screens use plain shadcn tables, a status filter and "Load more" over the cursor.
- Document links in the admin panel are fetched when a store's details are opened and removed from the page shortly before they expire, with a button to get new ones.
- `@radix-ui/react-dialog` is added for the reject and suspend confirmations (the shadcn dialog).
- The web app has no automated browser tests in the repository yet. The sign-in and approval flow was verified with a Playwright script run by hand against the local stack; a committed end-to-end suite is still to be added.
- `/vendor/login` remains the disabled M0 shell until the Figma exports arrive, so that the vendor screens are reproduced from the designs and not invented.

**API contract**

- `services/api/openapi.yaml` is written by hand alongside the handlers; `packages/api-client` is generated from it (`openapi-typescript` types plus `openapi-fetch`) and CI fails if the generated file is stale.
- `docs/API.md` is not generated yet.

**Not done in M1 yet, and why**

- Vendor onboarding screens: the Figma exports are not in `design/vendor/`.
- Google sign-in: needs the OAuth client ID.

## M2: Catalogue + inventory (merged 2026-12-15)

**Scale and process (owner, 2026-12-15)**

- The target is 75,000 concurrent sessions, not the handoff's 5,000. `docs/PLAN.md` holds the derived numbers and what they change.
- Commits that change code carry no Claude co-author line; documentation-only commits may. Commits before this date already carry it and were left as they are.
- Starting from an existing open-source marketplace was considered and declined: the closest candidate keeps its backend proprietary, the open ones are Node and model unit-stock products, and copied code would have to keep its licence notice in any case.

**Catalogue**

- `fish` adds two columns to the handoff's: `aliases text[]` (other spellings and trade names) and a generated `search_text` that search runs against. Without aliases "hilsa" could not find Ilish.
- Search (`GET /v1/fish?q=`) ranks in four tiers: a name equal to the query, a name starting with it, the text appearing anywhere in names or aliases, then a fuzzy match (pg_trgm word similarity of at least 0.5). Within a tier a fish's own names count before its aliases.
- Search needs at least 2 characters, returns a ranked top `limit`, and is not paged. The plain listing is alphabetical by slug with a slug cursor.
- A fish's slug is fixed once created. Fish are never deleted; an admin retires one with `is_active: false`, which hides it from the public catalogue and stops new listings.
- English names are required everywhere; Bengali is optional. Only `en` and `bn` are accepted until Tamil is wanted.
- The 45 launch fish and the 6 cuts are inserted by migration, because every environment needs them. English names are the ones used at a Kolkata stall (Ilish, Parshe, Golda Chingri), with the textbook name as an alias.
- Cut types have no editing API: the codes are referenced from code and from order history, so a new cut is a migration. `GET /v1/cut-types` (not in the handoff's list) lets the apps show their names.
- `GET /v1/fish` and `GET /v1/cut-types` need no sign-in and carry `Cache-Control: public` (60 s and 300 s).
- The demo store the handoff asks for is `api seed-demo <phone>`, run by `make seed`. It is not a migration, refuses to run in production, and uses the same services as the API so its data obeys the same rules.

**Inventory**

- A store lists each fish once among its live listings. Removing a listing (`DELETE /v1/vendor/items/{id}`, added to the handoff's list along with `GET /v1/vendor/items/{id}`) keeps the row for order history and frees the fish to be listed again.
- The database enforces that an `in_stock` listing holds at least one minimum order (`vendor_items_in_stock_needs_stock`). Everything downstream relies on it rather than re-checking.
- `sold_out` is set by the system, never by the vendor: an `in_stock` listing whose stock falls below one minimum order becomes `sold_out`, and restocking a `sold_out` listing puts it back on sale. `out_of_stock` and `hidden` are the vendor's choices and only they change them.
- "Mark all out of stock" also moves `sold_out` listings to `out_of_stock`, so that restocking one does not put it on sale by itself. "Mark all in stock" skips listings without stock and reports how many it skipped. Neither touches hidden listings.
- A new listing's status defaults to `in_stock` if it has stock for one minimum order, otherwise `sold_out`.
- Product limits: price Rs 1 to Rs 50,000 per kg, stock up to 2,000 kg, minimum order 50 g to 20 kg (default 500 g), step 50 g to 5 kg (default 250 g), cutting charge up to Rs 5,000 per kg, 1 to 6 cuts, up to 8 tags.
- A listing needs at least one cut, since an order line always names one.
- The wholesale columns from the handoff exist but are not in the API yet: nothing in the order flow prices wholesale. Item photos (`image_key`) wait for the public assets bucket.
- Inventory and `PATCH /v1/vendor/profile` require an approved store (`403 store_not_approved`); `GET /v1/vendor/profile` does not.

**Store hours and settings**

- One opening interval per weekday, as the handoff's `UNIQUE (vendor_id, weekday)` implies; a split morning and evening session cannot be expressed yet.
- Weekday 0 is Sunday. Times are India Standard Time, held as a fixed +05:30 offset. A day never set is closed, a closed day may keep its times, and the closing minute is itself closed.
- Hours cannot run past midnight (`opens < closes`).
- `hours` in a PATCH replaces the weekdays it lists and leaves the rest alone.
- A store cannot be accepting orders with no open day: the request that would cause it is refused with `409 no_open_day` and rolled back whole.
- `open_now` on the profile is approved, accepting orders, not on holiday and inside today's hours.

**API conventions**

- PATCH bodies: a field left out is unchanged; `null` clears the few fields that can be cleared (`sku`, `grade`, `names_override`, `free_delivery_above_paise`).
- Validation errors name nested fields by path, for example `cuts[1].code` and `hours[0].opens`.
- Rules that the database already enforces with a constraint (one listing per fish, SKU uniqueness, stock behind `in_stock`) are not checked again in Go first; the constraint's error is translated into the API error.

**Web (M2)**

- `/admin/fish` is the catalogue screen: search as you type (two characters or more), category filter, add, edit, retire and restore. The admin header now has a Stores and a Catalogue section, and signing in returns to whichever one was asked for.
- Noto Sans Bengali is loaded as the fallback after Inter. Inter has no Bengali glyphs, and a device without a Bengali system font would show empty boxes for fish names. The browser fetches it only when Bengali text is on the page. This adds a font for a script Inter does not cover; it does not change the Latin typeface in the tokens.
- The catalogue screen was verified with a Playwright script run by hand (16 steps, plus a phone-width pass); there is still no committed browser suite.

**Not done in M2 yet, and why**

- Vendor screens for inventory, item editing and store hours: the Figma exports are not in `design/vendor/`.

## M3: Discovery (merged 2026-12-15, PR #4)

**Process (owner, 2026-12-15)**

- Pull request descriptions carry no Claude Code attribution lines. Milestone pull requests are merged once CI is green, without waiting for a review; PRs #1 to #3 were merged that way, as merge commits so the small commits survive.

**Distance and coverage**

- "Does this store deliver here" is decided on a sphere, not the ellipsoid: `ST_DWithin(..., false)` in SQL and haversine with the same radius in Go. The two agree to under a millimetre (tested against PostGIS), which is what lets the API filter stores from cached data and have the database agree at checkout. The sphere is at most 0.3% off the true distance, 15 m over a 5 km radius.
- The nearby list is cached per geohash-6 cell, as the handoff says, but an entry holds the stores that deliver to any part of the cell, not the answer for one point. Caching one point's answer and serving it to the next person in the cell would show stores that do not deliver to them. Each request filters the entry down to its own point.
- The geohash is computed in Go (40 lines, checked against `ST_GeoHash`) rather than pulling in a library.
- The handoff says `GET /vendors` returns stores that are "open now". Closed stores that deliver to the point are returned too, after the open ones, with `open_now` false and `next_open_at` where it can be said. A customer looking at 22:00 sees who opens in the morning instead of an empty page.
- A point outside the launch area is refused with 422 `outside_service_area` on `/vendors` and `/search`, and the same code now answers a store registration or an address there (registration used to report a validation error on `location`). One condition, one code; the client words it as "we are not in your city yet".
- `GET /vendors/{slug}` takes an optional point and then says how far the store is and whether it delivers there. It can be viewed from anywhere.

**Caching**

- Nothing cached depends on the time or the caller: hours are cached, open-now is computed per request. Tests move the clock without touching the cache to hold this.
- Cache entries are JSON under keys prefixed `sf1:`. The prefix is bumped when a cached shape changes, so old and new pods do not read each other's entries during a deploy.
- A slug that names no store is cached as "not found" for the same 30 s. A string that cannot be a slug is rejected before any lookup.
- A vendor's change drops that store's cached page through one middleware behind `RequireStore`, rather than a call in each handler: a route added later cannot forget. Admin approve, reject and suspend do the same. The nearby list and search are keyed by place and wait for their TTL.
- If Redis cannot be read or written, the request is answered from Postgres and a warning is logged.
- `redis.NewCache` takes a namespace. Production passes none; each test passes its own, because tests share one Redis but have a database each.

**Connections and limits**

- The 20 connections a pod may hold are split 14 and 6. The 6 are a read-only pool for public browsing, opened from `DATABASE_READ_URL` (default: `DATABASE_URL`). Read-only is enforced by the session, so a write on that path fails in development as it would on a replica. The replica is not part of `/readyz`: losing it must not take every pod out of rotation.
- Not done: falling back to the primary when the replica is down. That needs a real replica to test against and belongs with the M6 infrastructure.
- Public browsing has a ceiling of 3,000 requests a minute per client address, counted in Redis. It fails open. The number is loose on purpose (carrier NAT); see `docs/PLAN.md`.
- Search results are a ranked top ten fish followed up across the stores in reach. The fish ranking is the catalogue's own (`GET /fish?q=`).

**Paging**

- The three storefront lists are sorted in memory from a cached entry and paged by sort key, not by row number: the cursor is the key of the last row seen. A store that appears or opens between two requests does not shift the next page.
- `GET /me/addresses` returns the page envelope with `next_cursor` always null. An account holds at most ten addresses, so there is never a second page.

**Addresses**

- Any signed-in account keeps addresses, whatever its role. A vendor buys fish too, and a role is fixed per account.
- An account with addresses always has exactly one default. The first address becomes it unasked; removing the default promotes the newest of the rest; `is_default: false` is refused on the default itself. Changes to one account's addresses are serialised with a row lock on the user.
- Removing an address is a soft delete, so an order can keep pointing at where it was sent.

**Demo data**

- `api seed-demo` now creates six stores across the launch area instead of one: overlapping and isolated circles, a morning-only market, one closed on Sundays, one on holiday. Their owners are the given phone number and the five after it.

**Web (M3)**

- There are no Figma exports for the customer screens, so `/`, `/v/[slug]`, `/search` and `/account/addresses` are built from the section 7 tokens and the components already in the app, phone-first at the customer layout's width. Nothing new was added to the tokens.
- The storefront is browsed from a "place": a label and a point kept in this browser's local storage. It can be the device's position, a saved address or one of fifteen named localities. The localities exist so a visitor can look around without granting a permission or signing in; a locality is never used as a delivery address.
- A signed-in customer with no place chosen in this browser starts from their default address.
- A saved address is pinned with the device's position ("stand at the door and pin the spot"). The handoff asks for Google Places autocomplete, which needs a key that has not been provided; a map to drag the pin on waits for the same key rather than adding a second map provider now. Until then an address can only be saved from where the customer is standing.
- The pin always asks the browser for a fresh position (`maximumAge: 0`), and Save is disabled while it is being found.
- Shop pages and lists are fetched in the browser, not rendered on the server: what they show depends on the customer's place, which only the browser knows. Server rendering for link previews and search engines is left for when there is a public launch to index.
- A distance under 100 m is written "under 100 m". The place is a pin, not a doorstep.
- The customer screens were verified with a Playwright script run by hand at phone width (20 steps: place picking, every list state, a shop page, search, the address book, a refused location permission). There is still no committed browser suite.

**Not done in M3 yet, and why**

- Address autocomplete and a draggable map pin: no Google Places key.
- Adding to a cart from a shop page or a search result: carts are M4.
- Falling back to the primary when the read replica is down: M6, with the infrastructure to test it.

## M4: Orders, cash on delivery (merged 2026-12-15, PR #5)

**Scope**

- M4 is split in two. This part is ordering with cash on delivery, end to end: pricing, placing, the state machine, the store's and the admin's actions, live tracking and the ten-minute timeout. Online payment (Razorpay, the `created` and `payment_failed` statuses, stock reservations with an expiry, refunds, the webhook) follows when test keys exist. Nothing in it could be run against the real sandbox without them, and the ground rules do not allow code that has not been.
- For the same reason `POST /orders` answers `payment_method_unavailable` to `razorpay`, and the `stock_reservations`, `payments` and `refunds` tables arrive with the code that uses them. The `orders.status` and `payment_status` columns already allow every value in the handoff.

**Stock**

- A cash order is `placed` the moment it exists, so its stock is taken in the transaction that creates it; there is no reservation step to expire. The statement is the handoff's (`UPDATE ... WHERE stock_grams >= $n`), and the listings are also locked first, in id order, so the price the order is written with is the price that was checked.
- "Mark all in stock" and "mark all out of stock" now take their row locks in id order too. They used to lock in scan order, which could deadlock against an order for two of the same items.
- An item that an order leaves with less than its minimum order goes `sold_out`. Stock returned by a declined or cancelled order puts a `sold_out` item back on sale; an item the vendor switched off or hid stays as the vendor left it.
- When an order puts an item on or off sale, the store's cached public page is dropped, as it is when the vendor changes something.
- While an order is being written its listings are locked, and every query made in that time is time the next buyer of the same fish waits. So the store's hours are read before the lock, and the stock updates and the order's lines each go as one batch whatever the size of the cart. Measured on one listing at 100 orders a second, that took p95 from 853 ms to 24 ms.

**Money**

- A line is its weight at the price per kilogram plus its weight at the cut's surcharge, each rounded half up to a paisa. Rounding the two separately makes an order's subtotal and cutting charge the exact sums of what its lines show.
- The free-delivery line and the store's minimum order are both measured on goods (fish plus cutting), never on a total that includes the delivery fee.
- A cart has at most 30 lines and is worth at most Rs 1,00,000. The same listing may appear once per cut; the same listing in the same cut twice is an error, not a sum.
- `payment_status` has one value the handoff does not: `void`, for an order that ended before any money changed hands (a declined or cancelled cash order). None of the handoff's values is true of it.

**Schema**

- `order_items` has a `line_number` the handoff's table does not: the line's place in the cart, from 1. Without it an order's lines come back in whatever order their random ids sort, which is not the order the customer chose or the store will pack in.
- `order_events` has no `updated_at`, the one table without it, and a trigger refuses any UPDATE. The handoff calls it an append-only audit; this makes the database hold it to that. Rows can still be deleted, with their order, by someone with a reason to.
- A line stores the cut's code. What the cut is called is read from `cut_types` when the order is shown (`cut_names` in the API), not copied into the line as the fish's name is: a store can rename its fish, but only the platform edits the list of cuts, and a cut that an order uses cannot be deleted.
- `orders.delivery_location` has a GIST index, as every geography column does, although nothing queries orders by place yet.

**Placing an order**

- `POST /cart/price` still prices a cart for a closed store or one below the minimum, and says so (`store_open`, `meets_minimum`). `POST /orders` refuses those: 409 `store_closed`, 422 `below_minimum_order`. Lines that cannot be sold are 422 `cart_invalid` from both, with a phrase per line.
- The idempotency key is unique per customer, not globally as the handoff's `unique` suggests. A global key would let one customer's key collide with another's.
- The order stores a hash of what was asked for. A retry with the same key and the same cart gets the original order back (200 instead of 201); the same key with a different cart is 422 `idempotency_key_reused` rather than silently returning an order for a cart the customer no longer has.
- Order numbers are `FC-` and a sequence starting at 20001, the handoff's "FC-20491 style". The prefix stays as the vendor screens show it even though the brand is MAACH.
- Any signed-in account may buy, as with addresses. Who may do what to an order is decided by their part in that order (its customer, its store, an admin), not by the account's role.

**The state machine**

- `orders.Transition` is the only writer of `orders.status`, as the handoff says, with one static table of moves and who may make each. It locks the order row first, so a store accepting while the customer cancels are decided one after the other.
- The customer may cancel while the order is `placed` or `accepted` (the handoff's "before preparing"). An admin may cancel from any status that is not final.
- A store must give a reason to decline, and an admin to cancel. A customer need not.
- Every event records in what capacity the actor acted and, in the table, which account. The API shows the capacity only.
- The handoff's "emits a notification" on every transition is M5, with the notifications table and Web Push. In M4 each transition is announced to anyone following the order live.

**The worker**

- The ten-minute timeout runs as `api worker`, a subcommand of the one binary, rather than a separate `cmd/worker` with asynq. One periodic sweep needs neither a second build nor a queue: it asks the database which orders are overdue and declines each through `Transition`. Any number of workers may run; each order is decided under its own lock. asynq comes with the first job that needs a queue (SMS and push in M5).
- A store has ten full minutes: an order placed at 10:00:00 is declined by the first sweep after 10:10:00. Sweeps run every 15 seconds.

**Following an order live**

- `GET /orders/{id}/events` is a server-sent event stream of the order's history. The record is `order_events`; Redis pub/sub carries only a nudge that says "look again". A lost nudge costs up to 15 seconds (streams also look on a timer) and never a wrong or missing event.
- One Redis subscription per API process, shared by all its streams, rather than one per stream: thousands of open streams must not mean thousands of Redis connections.
- A stream ends when the order reaches a final status, when the process shuts down, or after ten minutes. A client resumes with the last event id it saw.
- An account may follow five orders at once per process.
- The web client reads the stream with `fetch`, not `EventSource`, because `EventSource` cannot send the `Authorization` header and the access token is deliberately not in a cookie or a URL.

**Web (M4)**

- The cart lives in the browser (`localStorage`), holds one shop's lines and no prices. Every amount on the cart screen is the server's quote for the cart as it stands. A cart kept on the server would let it follow a customer between devices; nothing needs that yet.
- `/cart` is also the checkout; the handoff's separate `/checkout` is not built. With one way to pay and an address chosen from the book, a second screen would have nothing to ask. It comes back with online payment if that needs a step of its own.
- Adding fish from a second shop asks before emptying the cart. An order is one shop's, so a cart is too.
- The weight stepper on a listing stops at what the shop has left, less what is already in the cart. The server still decides: a line it refuses is marked with its reason and the order cannot be placed until the line is changed or removed.
- The cart screen keeps one idempotency key for as long as the cart, address, note and payment method do not change, so pressing "Place order" again after a network failure cannot create a second order.
- The order page applies each event from the stream to the order it already shows rather than fetching the order again. For a cash order the payment line follows from the status (delivered is paid, declined or cancelled is nothing to pay).
- There is no screen for the store's side of an order. Working an order (`/vendor/orders/[id]`, the decline sheet, ready for pickup) is among the Figma exports that have not arrived, and the order list beside it is to be built in their style. Until then a store acts through the API, as the README shows.
- The handoff's `/account` page was not built in M4; it came with M5, below.
- The admin's order history names who acted by their part in the order (customer, vendor, admin, system), which is all the API tells it.


## M5, part one: Reviews, the inbox and the store's day (merged 2026-12-15, PR #6)

**Scope**

- M5 is split. This part is what needs no outside key and no Figma export: reviews, in-app notifications with the customer's screen for them, and the store's daily figures. Web Push, SMS, payouts and the store's own notification and history screens follow.

**Reviews**

- One review per order, by the customer who placed it, once it is delivered. A declined or cancelled order has nothing to review. Somebody else's order answers 404, like every other request about an order that is not yours.
- A review cannot be edited or deleted. The handoff gives it no `updated_at` and no endpoint for either, and a rating that can be revised after a conversation with the store is worth less than one that cannot.
- The text is optional. It is trimmed, a blank one is stored as no text, and it may be 1,000 characters long.
- A store's `rating_avg` and `rating_count` are recomputed from its reviews inside the review's transaction, with the store's row locked. Adding to a running average is cheaper and drifts the first time two reviews land together; the recount reads one index range and cannot be wrong. The lock is `FOR NO KEY UPDATE`, so it does not hold up orders being placed with the same store, which only need the store's row to go on existing.
- The store's cached page is dropped after the commit, the same as after a stock change, so the next visitor sees the new rating. A browser that loaded the page within the last 30 seconds may still show the old one.
- Reviews are not listed publicly yet. The handoff has no endpoint for it and no screen shows more than the average. The order carries its own review, so the customer sees what they wrote.

**Notifications**

- Each step of an order writes its notices in the same transaction as the step. A notice about a step that was rolled back, or a step with no notice, cannot happen.
- Who is told: the customer and the store's owner each hear about what the other did, both hear about what the system or an admin did, and nobody is told about their own action.
- The words are stored when the notice is written, in English. A notice is a record of what someone was told at the time, and rewording the template later should not change old ones. `kind` and `data` (`order_id`, `order_number`, `status`) are there for a client that wants to say it differently or link to the order.
- Indexes differ from the handoff's single `(user_id, read_at, created_at desc)`: that one cannot serve the inbox, which lists read and unread together by time. There is one on `(user_id, created_at desc, id desc)` for the list and a partial one on unread rows for the count.
- `POST /me/notifications/read` takes either a list of ids or `up_to`, a time. A client marking "everything I have seen" sends the newest notice's time; one that arrived while the screen was open is later than that and stays unread. "Mark all" with no bound would have swallowed it.
- A notice belongs to one user and goes when the user does. Nothing else refers to it.
- The handoff lists a notifications screen for stores only. Customers get one too (`/notifications`); it is the only place the inbox is visible until the store's screen can be built from its Figma export, and customers are told about more steps than stores are.
- The unread count in the header is fetched once per screen, not pushed. The order page, where seconds matter, is already live.

**The store's day**

- `GET /vendor/stats`. "Today" starts at midnight in India whatever zone the server keeps.
- Received today counts orders placed today, whatever became of them. Delivered today and today's revenue go by the day of delivery: an order placed at 23:50 and delivered at 00:20 is the next day's sale. Revenue is the total the customer paid, delivery fee included and before the platform's commission. What the store is owed is a payout question and is answered there.
- A listing is running out when fewer than three minimum orders of it are left, or when orders have sold it out. A fixed weight would be wrong for both prawns sold from 250 g and whole fish sold from 2 kg. Listings the store switched off or hid are its own doing and are not reported back to it. At most 20 are returned, emptiest first.
- Two partial indexes, on `(vendor_id, placed_at)` and `(vendor_id, delivered_at)`, so that a day's counts do not read the store's whole history. Payout periods will use the second.
- An order's `accepted_at`, `delivered_at` and the like are now stamped from the service's clock, as `placed_at` and the ten-minute timeout already were. They had been the database's `now()`, which made an order's times come from two clocks.

**Web (M5)**

- The home screen's header had grown to four links. It now has one, Account, carrying the unread count; `/account` leads to orders, notifications and addresses and signs out. This is the handoff's `/account` page.
- The review form sits on the order page once the order is delivered and is replaced by the review once sent.
- A shop shows its rating as a star, the average to one decimal place and the number of reviews, and shows nothing until it has a review.

## M5, part two: Web Push (merged 2026-12-15, PR #7)

**What is sent**

- Every notification written to an inbox is also pushed, to each browser its owner has switched alerts on in. There is no second list of "things worth a push": if it is worth telling someone, it is worth telling them now.
- The message is the notification as the inbox serves it. The service worker decides which screen it opens, from the same `data` the notifications screen uses.
- A notice now carries `audience`, `customer` or `store`: which side of the order it was written for. A store owner who also buys has both kinds in one inbox, and the customer's order page cannot show an order placed with their store. The notifications screen linked those to a page that answered "not found"; it now links only the customer's.
- A notice is pushed for an hour after it is written (`MessageTTL`). The push service is told to hold a message for an offline browser only for what is left of that hour, and the worker drops jobs for anything older. Late order news is noise, and the inbox still has it. Its age is measured by the database's clock, which stamped it.
- Messages are sent with high urgency. A store has ten minutes to answer an order and the phone may be asleep.

**Subscriptions**

- Besides the handoff's `POST /me/push-subscriptions` there is `DELETE` on the same path, to switch a browser off, and a public `GET /push/key` for the key a browser subscribes with. The handoff's `push_subscriptions` table gains `updated_at`, which records when the browser was last heard from.
- A subscription's endpoint is a URL the worker will post to, and it comes from a client. It must be `https` at one of the browser makers' push services (Google's two hosts, Mozilla's, Microsoft's, Apple's), or the request is refused. Otherwise anyone signed in could aim the worker at an address inside our network. The first run against a real Chrome showed the list was missing `jmt17.google.com`, which Chrome's pre-release channels use; a browser whose service is not listed cannot switch alerts on, so the list needs keeping up.
- The browser's keys are checked when it subscribes: a point on P-256 and a 16-byte secret. A bad key is refused once, at the door, rather than failing every send.
- An endpoint belongs to one account. When someone else signs in on the same browser and it subscribes again, the subscription moves to them. A send job that was already waiting for the first person is dropped when it finds the browser has changed hands.
- A person is notified on their ten most recently confirmed browsers. The app confirms its subscription each time a signed-in session starts.
- Signing out unsubscribes the browser, in the browser first and at the API if it can be reached. Unsubscribing in the browser is what counts: the push service then answers "gone" and the worker forgets the subscription.

**Keys**

- Only the private VAPID key is configured; the public half is derived from it, so the two cannot disagree. `api vapid-keys` makes one. The key is the installation's identity to every push service: changing it orphans every subscription.
- Push is optional. Without a key the API has no push routes (they answer 404 and the web app then offers no alerts), order steps queue nothing, and the worker sends nothing. A subject without a key, or a key without a subject, stops the process at startup.
- Locally the Makefile creates a key in `.env.push`, outside git, on the first `make dev` or `make worker`. A development key in the repository would be shared by every clone.

**The queue**

- This is the first job that needs a queue, so asynq arrives here, as the handoff's stack names it, at v0.25.1: the last release that builds with Go 1.23.
- An order step queues its notifications after its transaction commits. If Redis cannot take them the step still succeeds and the failure is logged: the inbox is the record and a push is a nudge on top. The handoff has stores poll their order list every ten seconds for the same reason.
- Two kinds of job. One per notification finds the person's browsers and queues one send job per browser. Sending is a job per browser so that one push service being slow is retried alone, without sending to the person's other browsers again.
- What a push service answers decides what happens. 2xx: done. 404 or 410: the browser is gone and its subscription is deleted. 429, 5xx or no answer: tried again after 10 s, 30 s, 2 min, 5 min and 15 min, which ends inside the hour. Anything else (400, 401, 403, 413) is a fault in what we sent or in our keys: logged as an error, not retried, and the subscription is kept, because a misconfigured key must not be able to delete everyone's subscriptions.
- Notifications carry their id as the browser notification's `tag`, so a message delivered twice shows once.
- An endpoint is a secret between a browser and us: whoever holds it can try to send to that browser. It is never logged, including inside the errors `net/http` builds around a failed request.
- The worker looks for new jobs every 250 ms. Jobs live in the queue `push`.

**Web (M5, part two)**

- The service worker (`/sw.js`) only shows notifications and opens the screen a tapped one is about. It caches nothing and intercepts no requests; offline support is a separate decision.
- The switch is on the account page and is a button, shown only where it can work: not when the API sends no push, and with an explanation instead when the browser has no Web Push or the person has blocked notifications.
- Nothing asks for permission until the person presses "Turn on". A prompt on page load is refused more often than not, and a refusal is permanent until the person digs into browser settings.
- There is no web app manifest, so on an iPhone, where Safari allows push only to a site added to the Home Screen, alerts are unavailable. That comes with making the app installable.

## M5, part three: Order history filters (2026-12-15)

- "Order history with filters" is read as: any of the three order lists (the customer's, the store's, the admin's) can be narrowed to some statuses and to a range of days. History is then `status=delivered,declined,cancelled`; a store's active orders are the four statuses between accepted and delivered. No separate history endpoint: it would be the same list with a fixed filter.
- `status` takes several statuses, separated by commas or as a repeated parameter. The contract declares the comma form; the generated TypeScript client writes arrays the repeated way, so the server reads both.
- `from` and `to` are calendar days, both included, in Indian time like everything else a store or customer sees. They bound when the order was made (`created_at`), which is what the lists are sorted and paged by, so a filtered list pages the same way an unfiltered one does.
- `to` earlier than `from`, a date that is not a date, or a status that is not one, is a 400 rather than an empty list: an empty history that is really a typing mistake would mislead.
- The customer's list used to validate `status` and then ignore it. It honours it now.
- No screen uses the day range yet. The store's history screen is one of the Figma exports that have not arrived, and the customer's order list is short enough not to need it.

## Admin desk width (2026-12-16)

- The admin desk is `max-w-7xl` (1280px), up from `max-w-6xl`. The store registrations table, with a registration's three actions and its details open, needs 1160px once a store's name is kept on one line; the old width left it 1062px. It fits at 1280px and wider, and scrolls sideways inside its card below that, as before.

## Look and motion of the customer screens (2026-12-21)

The first pass of the customer screens was judged flat. This is what changed and what was left alone.

**What stays as approved**

- Every colour is still one of the section 7 tokens, or two of them mixed (`color-mix`). The deep end of the blue header is the primary mixed with the heading navy; glass is the surface white at 72%. No new colour was added to `tokens.json`.
- Radii for cards, buttons and chips, the 16px gutter, the 12px gap, Inter and the 14/16/20/24 scale are unchanged.
- The store and admin screens keep the flat card (`shadow.card`) they were designed with. The store screens are still rebuilt from the Figma exports when those arrive, not restyled by guesswork.

**What was added to the tokens**

- Three shadows, all tinted with the heading navy or the primary so they read as the same light: `raised` for the customer screens' cards, `float` for things that sit above the page (the search field, sheets, a card under the pointer) and `glow` under a filled primary button.
- `radius.sheet`, 24px, for the foot of the blue header and the top of a bottom sheet.

**Depth and contrast**

- The home and sign-in screens open on a blue "water" header in white type; the first thing below it (search, the place picker, the sign-in card) sits across its lower edge. This is where the contrast comes from, in place of grey-on-pale-blue everywhere.
- Inner screens use the top bar from the component inventory (back chevron, title, subtitle) as frosted glass that stays put while the screen scrolls. Its title is the screen's `h1`; what used to be a second large heading in the page is gone or is an `h2`.
- `Card` takes `elevation`: `flat` (default, as designed) or `raised`.
- A dialog is a bottom sheet on a phone and a centred dialog from the `sm` width up. One component, so the admin desk gets the centred form unchanged.
- A shop has no photo in the data model, so its initials in a soft blue tile stand in for one. When shops can upload a photo the tile is where it goes.

**Motion**

- A press sends two water rings out from the finger. One listener on the document draws them for anything marked `data-ripple`, so links and cards get it without becoming client components; the rings are CSS.
- Rings also spread slowly on the blue header, and from the dot of anything that is true right now and may change: a shop that is open, an order that can still move.
- Lists arrive row by row (45ms apart, capped at eight rows so a long list is not kept waiting). Loading shows the shape of what is coming as shimmering bars, with the old wording kept for screen readers.
- Small things answer a touch with a short bounce: the weight in the stepper, the cart bar's bag when a fish is added, "Added" on the button for 1.4s.
- Two curves only: `ease-soft` for things arriving, `ease-spring` for things answering a touch.
- Under `prefers-reduced-motion` all of it is off: no rings, no rise, no shimmer.
- No animation library. Everything is CSS keyframes and one small listener.

## Photographs, fish decoration and haptics (2026-12-21)

**Photographs**

- Every photograph in the app is CC0 (no copyright, free for commercial use), from the WordPress Photo Directory. `apps/web/src/photos/SOURCES.md` lists each file with the page it came from; a photograph is not committed without its row there.
- No photograph shows a person who can be recognised. A free licence covers the photographer's rights, not the rights of someone pictured, and a face on a shop's front page reads as that person recommending it. Faces wait for pictures whose subjects have agreed in writing.
- The catalogue has no pictures of its own yet. Until shops or the admin can upload them, a fish is shown with one photograph of its kind (river fish, sea fish, prawn, crab, dried). Only a species we hold a true photograph of (ilish, so far) is described as that fish to a screen reader.
- From the approved Home and Explore layouts on, that photograph is large, because the design gives every fish a large one. A katla under a picture of another carp is wrong to anyone who knows their fish, so this is a gap to close before launch, with real photographs of each fish from the shops or the client, not a way to leave it.
- Photographs are imported, not served from `public/`, so Next sizes them for each screen, serves a modern format and shows a blurred preview while they load.

**Fish decoration**

- One motif, drawn the way a fish is on alpona and kantha work, is used throughout: swimming across the blue header, faint at the end of the top bar, and as *jora maach* (the pair of fish) closing every customer screen. It is decoration and hidden from screen readers.

**Placing an order**

- An order that has just been placed is celebrated for three seconds over its own screen: a fish leaps out of the water and dives back, then a tick. It says "Order placed" and that the shop has ten minutes to accept, because at that moment nothing is confirmed.
- It plays once. The cart notes the order's id in `sessionStorage` and the order screen takes the note; a reload, or opening the order later, does not replay it. With reduced motion it does not play at all.

**Haptics**

- Anything that ripples when pressed also gives a short buzz (8ms) when the press lands as a click, so a scroll that started on a button does not buzz. A placed order gives a two-beat buzz and a refused one two knocks.
- Android browsers vibrate through `navigator.vibrate`. Safari on iPhone has no such call; from iOS 17.4 it ticks when a switch-style checkbox is toggled, so a hidden one is toggled instead. That path follows a published technique and has not been tried on a real iPhone from here.
- There is no setting to turn haptics off: the phone's own setting governs it.

## Browsing what is on sale (2026-12-21)

The approved customer design opens on fish, not on shops: "Fresh picks" on the home screen and a category list on Explore. Both need everything on sale near the customer, which only search could give, and only for a typed query.

- `GET /v1/search` now answers without `q`: everything on sale from the stores that deliver to the point. It is the same question as a search with the query left out, so it is the same endpoint, the same `Offer` rows and the same paging, not a second route.
- `q` left out means browse; `q` sent empty is still refused as too short. A client that clears its search box should drop the parameter, and one that sends `q=` by mistake finds out.
- `category` narrows either. For a search it filters the cached matches; for browsing each category is its own cache entry, since one category is what most requests ask for and is a fraction of everything.
- Browsing lists fish alphabetically by English name, and for the same fish open stores first and nearer first, as search does. So the same fish from two shops sit together and their prices can be compared.
- A fish the catalogue has retired is not listed, even if a shop still has it in stock.
- The multi-vendor model underneath is unchanged: an order still comes from one shop.

## Home and Explore to the approved design (2026-12-21)

The client's approved customer design arrived as a Figma file after the first customer screens were built. Home and Explore are rebuilt from its 2x exports (`01 / Home`, `02 / Explore fish`). The rest follow as their exports arrive.

**Read off the frames**

- The typeface is DM Sans, which settles the handoff's open item 2. Headings are set at 700; that weight is read from the exports by eye, since the file's text panel could not be opened, and is to be checked against it.
- The design's sizes outside the handoff's 14/16/20/24 scale (10, 12 and 18) and its two larger radii (16 for a search field, 20 for a product card) are added to the tokens.
- The four tabs are Home, Explore, Orders and Profile, as on every frame but one. The Home frame alone has a red "Maach" ribbon in place of Orders; what it opens is not shown anywhere, so it is left out until someone says.
- The frames say "freshcatch" in the header and "Maach" in their copy. The app says "maach", per the handoff's open item 1, set in the design's lower case beside its fish mark.

**Where the app differs from the frames, and why**

- Every fish names the shop selling it. The design has no shops in it, but an order comes from one shop and the same fish costs differently at two.
- A tile's price is for its starter pack: the fish's first cut at the smallest weight the shop sells, which is what the "+" adds. The price is worked out in the browser with the server's own rounding and is for display; the cart is priced by the server as before.
- The categories are the catalogue's five (river fish, sea fish, prawns, crab, dry fish). The design's "Whole fish" and "Fillets" are cuts, not kinds of fish, and cannot be browsed by.
- The rating beside a fish is the shop's, since reviews are of orders and shops. It is not shown until the shop has one.
- "24 fresh choices" needs a total the paged API does not give, so the count is exact only once the last page is loaded and carries a "+" until then.
- The Filter button is not there yet. Its sheet filters by price, rating and cut, none of which the API can do; it arrives with them rather than as a button that does nothing.
- The shops near you are listed under the fish on Home, which the design leaves out, so that a shop can still be opened and browsed whole.
- A tile leads to its shop's page. The design's product page comes with its own export.
- The floating cart bar stays, above the tab bar: the design shows no way from Home to the cart.
- Before a place is chosen, the earlier opening screen (blue header, three photographs, the place picker) remains; the design's home assumes a place.
- `/search` now redirects to `/explore`, which does both.

## Orders: a fish on every line, and search (2026-12-21)

The approved "My Orders" screen shows a picture beside each order and has a box to "search order ID or fish".

- An order line, and a priced cart line, now carries `fish`: the catalogue's entry for what the listing is of. It is read through the listing when the order is shown, not copied onto the line, because it is not one of the things an order has to freeze: a listing is of one fish for good. The line's `names` is still the store's own wording at the moment of pricing.
- `GET /v1/orders?q=` keeps the customer's orders whose number, or a fish in them (English or Bengali name as on the line), contains the text. It is a filter over one customer's orders, which are few; it uses no index and is deliberately not offered on the store's or the admin's lists, where it would scan.
- What is typed is matched as written: `%` and `_` are not wildcards. A leading `#` is dropped, since order numbers are shown with one and stored without.

## My Orders to the approved design (2026-12-21)

Rebuilt from the 2x export `09 / My Orders — Multiple Orders`.

- The three views are the frame's: all, ongoing (every status an order can still move on from) and delivered. A declined or cancelled order is in "All Orders" only.
- Status chips take the frame's colours: amber while someone has work to do on the order (the shop to answer, the fish to be prepared), blue while it is moving along, green once delivered, red if it fell through. The order page's large status icon takes the same colour.
- The frame gives an order on its way a "Track order" button and every other order both "View details" and "View order". There is one order page, so each card has one way into it: "Track order" when it is out for delivery, "View order" otherwise.
- The card says which shop the order was from, after what was in it.
- The order count beside "Recent orders" is shown once the last page is loaded, since the API gives no total.
- The filter button inside the frame's search box is left out: nothing says what it opens, and the three views already narrow the list.
- An order's picture is its first fish's, by the same rule as everywhere else (the fish's own photograph where there is one, otherwise one of its kind).

## Light, dark and system themes (2026-12-21)

The approved design is light only. A dark theme was asked for alongside it, with a choice of light, dark or "match the device".

- The dark values live in `tokens.json` under `dark` and are generated into `theme.css` as overrides on `[data-theme="dark"]`: the same token names with other values. Nothing in the app names a dark colour; a screen built with the tokens is themed without being touched.
- Two tokens were added that are the same in both themes: `on-primary`, the white that sits on the brand blue, and `ink`, the navy at the deep end of the blue header. They used to be borrowed from `surface` and `text`, which stop being white and navy in the dark.
- The dark palette is ours, not the client's: navy page and cards, the brand blue lightened to `#3D7BF7` so that it reads as a link on a dark card and still carries white text as a button. It needs the client's eye before launch.
- The choice is kept in this browser (`maach.theme`), not on the account: a phone and a laptop can differ, and it has to apply before sign-in. "System" stores nothing.
- An inline script, first in the body, sets the theme before anything is painted, so there is no white flash. `ThemeKeeper` then keeps a "system" choice following the device while the app is open, and picks up a choice made in another tab.
- The control is "Appearance" on the account screen. Someone not signed in gets their device's setting, which is "System".

## Fish by water, and arranging what is on sale (2026-12-21)

Asked for: fish grouped the way a market groups them (sea fish, river fish, pond fish), and a listing that can be sorted by price and narrowed to a price range.

**Habitat**

- A fish now has a `habitat` beside its `category`: `pond`, `river`, `estuary` or `sea`. The category says what kind of thing it is (fish, prawn, crab, dried); the habitat says what water it came from. They are separate because they cross: a golda is a pond prawn and a bagda an estuary one.
- `estuary` includes the brackish bheris, where bhetki, parshe and bagda are raised. It is the customer-facing "sweet water or salt" question's honest third answer.
- Migration 15 classifies the 45 seeded fish by where each usually comes from for the Kolkata market. This is a judgement, species by species (rohu and katla as pond fish, ilish and pabda as river fish), and several could be argued; the admin's fish form can change any of them, and the client's fish people should read the list once.
- A fish created without a habitat gets the usual one for its category, so an older client or a hurried editor still produces a complete entry.

**Arranging**

- `GET /v1/search` takes `habitat`, `cut`, `min_price_paise`, `max_price_paise`, `min_rating` and `sort` (`relevance`, `price_asc`, `price_desc`, `rating`, `distance`). Prices are per kilogram, the unit fish is priced in everywhere else.
- Narrowing and ordering happen in the service after the cache, over the same cached list of what is on sale near the cell. No new cache entries, no new queries: the list for one neighbourhood is a few hundred rows at most.
- Every order is total: offers that tie on price, rating or distance fall back to the default order, so paging is stable.
- A cursor carries the order it was issued for and is refused with any other, instead of landing somewhere arbitrary.
- `rating` is the store's rating, since reviews are of orders and stores. A store with no reviews sorts last and does not pass `min_rating`.
- There is no "in stock only". What a store has run out of is not in this list to begin with, so the switch in the design's filter sheet would do nothing.
- The cache key prefix moved from `sf1:` to `sf2:`: a cached fish now has a habitat, and an entry written by the old code does not.

## Fish by water on Home, and Explore's filters (2026-12-21)

Built on the habitat and the arranging parameters of the section above.

**Home**

- "Shop by category" is seven groups in one sideways-scrolling row: the four waters (pond, river, estuary, sea) and the three things on the counter that are not plain fish (prawns, crab, dry fish). A water links to Explore by `habitat`, the others by `kind`.
- Under "Fresh picks", the counter is laid out water by water: a row of fish for each, with "See all". A water nobody nearby is selling from has no row.
- One request feeds the picks and every row: the first hundred offers near the customer, grouped in the browser. Asking once per row would be five requests for the same cached list.
- Each row and the picks show a fish once, from the nearest open shop that has it.

**Explore**

- The chip row under the search box is the waters. The design's row mixed waters with "Dry Fish"; kinds moved into the sheet so that a water and a kind can be combined (pond prawns).
- The filter sheet is the design's, with what the API can answer: water, kind, price per kilogram, the shop's rating, cut and sort. Choices are made on a draft and applied with the button, which says how many fish they leave (up to "100+", one page of the API).
- The design's "Available in stock only" switch is left out: nothing sold out is listed.
- The price slider is two native range inputs over one track, so keyboard, touch and screen readers work as for any slider. Its ends, ₹100 and ₹3,000 a kilogram, mean "no limit this side"; the top reads "and above".
- Everything chosen is in the address bar (`habitat`, `kind`, `cut`, `min`, `max`, `rating`, `sort`, `q`). A value that is not one of the choices is ignored, so a stale link shows more, never an error.
- What is narrowing the list is shown as chips that can be taken off one by one, with "Clear all". Clearing keeps the sort: it is an order, not a filter.
- A row shows the price per kilogram beside the pack, since that is what the list is sorted and filtered by.
- "Best price" marks the cheapest of a fish that more than one shop sells, and only once every page is loaded: with part of the list in hand, the cheapest seen is not known to be the cheapest.

**Admin**

- The fish form has "Where it comes from", and the catalogue table shows it under the category.

## Order again (2026-12-21)

The approved order screen has "Reorder" on a delivered order.

- "Order again" is on every finished order (delivered, declined or cancelled), not only delivered ones: someone whose order was declined wants the same basket more than anyone. An order still on its way has no such button, so it cannot be doubled by a slip of the thumb.
- It rebuilds the cart from the shop's listings as they are today, not from the order: today's names, today's weights on sale. Prices were never in the cart; the server prices it as always.
- A line keeps its old weight where the shop has that much, and takes the most it can otherwise, on the listing's own grid of minimum and steps. Two cuts of one fish share that fish's stock. A fish that is gone, sold out, or no longer cut that way is left out and named.
- It replaces the cart rather than adding to it: "again" means that basket. A cart that already holds anything, from any shop, is only replaced after asking.
- With an empty cart and every line available there is nothing to ask or tell, and it goes straight to the cart.
- The shop's listing is fetched past the browser's cache for this. The storefront may be half a minute old while browsing; a cart should not be built on that.

## Security review (2026-12-21)

How it was done: three separate readings of the code (sign-in and the HTTP layer; who may do what, and ordering; the web app and the build), each traced from handler to SQL, and four scanners over the repository: `govulncheck`, `gosec`, `gitleaks` over every commit, and `pnpm audit`. No critical finding. One high (unpaid orders), the rest medium and low. Everything below was fixed with a test that fails without the fix, unless it is under "Left as it is".

**Toolchain**

- The API builds with Go 1.26.12, not the handoff's 1.23. `govulncheck` reported 51 known vulnerabilities reachable from our code, 47 of them in the Go 1.23 standard library, which no longer gets fixes. With 1.26.12 and current `x/net`, `x/text`, `x/crypto`, pgx, chi and the AWS SDK it reports none. `go.mod` names the patch release, so an older 1.26 cannot be used by accident.
- `gosec` reports 12 integer conversions and one use of `math/rand`. All were known: each conversion is bounded just above it and says so, and the random number spreads cache expiries.
- CI now fails on a known vulnerability in a Go or npm dependency and on anything that looks like a credential in any commit (`security` job). Next pins an old `postcss`; a pnpm override replaces it.
- `make dev` binds the API to 127.0.0.1. The development signing secret is in the Makefile, so anyone who could reach the port could sign in as anybody; trying the app from a phone now needs `HTTP_ADDR=:8080` said out loud.

**Sign-in**

- A sign-in code is verified together with a `challenge`, a random value returned to whoever requested the code. Before, anyone who knew a phone number could spend the three guesses on its pending code and keep its owner from signing in, with no account and no limit. A second request no longer cancels the first code: each is good under its own challenge until it expires.
- Codes are also limited to 10 per number per day, and to `OTP_MAX_SENDS_PER_MINUTE` (default 300) for the whole installation. The per-address and per-number hourly limits can be spread thin over many addresses and numbers; the ceiling is what bounds the SMS bill. While it is being hit nobody can request a code, and it is logged as an error for that reason.
- Rate limits count an IPv6 client as its /64. A limit per exact address is no limit when one customer has 2^64 of them.
- A request body must be declared `application/json` (415 otherwise). A page on any website can make a visitor's browser POST `text/plain` without a preflight, which was enough to spend that visitor's address's code allowance on any number.
- A sign-in lasts at most 90 days however often it is refreshed (`sessions.signed_in_at`, migration 16). Every refresh issues a token good for 30 days, so a session in use, or a copied one, never ended.
- Signing out deletes only a live session. A copied refresh token that had been used could be signed out with, which deleted the row that makes a later replay by its owner recognisable as theft.
- The worker deletes expired sessions hourly. Every refresh left a row for good.
- `MAACH_ENV` has no default, and production requires `TRUSTED_PROXY_HOPS` to be set, `WEB_ORIGIN` to be one exact https origin and `MSG91_BASE_URL` to be https. A deployment that forgot `MAACH_ENV` ran as development: refresh cookie without `Secure`, the repository's public signing secret accepted. One that forgot the proxy count gave every customer the load balancer's address, and one sign-in allowance between them.

**Requests**

- Every response carries `nosniff`, `X-Frame-Options: DENY`, a `default-src 'none'` policy and, unless the handler sets its own, `Cache-Control: no-store`; HSTS in production.
- A query string or body holding a NUL, or a query that is not UTF-8, is a 400. Postgres refuses such text, so it used to surface as a 500 and an error log line, on public endpoints.
- Three more ceilings on request rates: per address over `/v1/auth` (600 a minute), per account over everything a session can call (300 a minute), per account over placing orders (10 in ten minutes). Only sign-in codes, browsing and document uploads had any.
- `/readyz` reuses its answer for a second and runs the checks once for a burst. It is public and pinged Postgres and Redis per request.
- The MSG91 error text is logged without the phone number in any of its spellings, and a cache failure is logged with the kind of key and not the key, which ends in what somebody searched for.

**Ordering**

- An account may have 3 unfinished orders, and is asked to wait once 5 of its orders within 24 hours were cancelled or declined (`too_many_open_orders`, `ordering_paused`). A cash order holds the fish and costs nothing: one account could keep any shop sold out all day by ordering its stock, and re-ordering each time the order timed out. The count is taken under a lock on the customer's row, so simultaneous requests cannot each see room for one more. Orders that are delivered never count.
- A rule tried and dropped: one unanswered order per shop. A customer who forgot the prawns and orders again a minute later is ordinary.
- A store's owner cannot order from their own store (`own_store`). They could place an order, walk it to delivered on the vendor routes and review it: any rating they liked for eight requests.
- `POST /v1/orders` takes `expected_total_paise` and refuses with `price_changed` when the cart no longer comes to it. A store could raise a price between the quote and the order. The field is optional so that older clients keep working; the web app always sends it.
- The timeout sweep goes on past an order it cannot decline. Orders come oldest first, so one that kept failing headed every sweep and nothing timed out after it.
- Returned stock stops at 2,000 kg, the limit on what a store may enter, and is added in 64 bits. A store that refilled to the limit while its own order was open ended up over it; repeated, the column could be walked to where it overflows and the order returning stock can no longer be declined.

**Documents**

- Attaching a KYC upload files a copy of it under `vendors/`, where no upload URL has ever pointed; uploads arrive under `uploads/`. An upload URL stays good for five minutes after it is used, so the file an admin opened was not necessarily the file that was attached. `uploads/` now only holds files in transit and can be emptied by a lifecycle rule.
- An upload is filed once. Attaching the same key again returns the document already on file and copies nothing.
- A store's documents cannot be replaced by its owner once the store is approved or suspended (`documents_locked`). They could be approved on a genuine licence and then swap it, and the replaced file was deleted. Changing them is for an admin to arrange; there is no screen for that yet.

**Storefront**

- A search is answered from which fish the words mean, remembered in each process in a memory of 2,048 entries, and from the entry browsing keeps per place. It used to add an entry to Redis per cell and query, and anyone could make as many as they could think of strings. The same reading fixes a data race: a search within a category compacted, in place, a slice that concurrent requests were reading.
- A shop page that does not exist is not cached, for the same reason.

**Web app**

- Every page has a Content-Security-Policy with a nonce per request (`src/middleware.ts`): script runs only with the nonce, the page connects only to itself and the API, and nothing may frame it. Every page is therefore rendered per request and none is prerendered; they are thin shells, and a nonce cannot be built once. Styles may be inline, which React and `next/image` need.
- `next` after sign-in is resolved the way the browser will resolve it and accepted only if it stays on this origin. The old check looked at characters, and `/login?next=/%09/evil.example` passed it: a tab is dropped by the URL parser.
- Sign-out reports failure. It used to show the signed-out screen whatever the API answered, and a reload signed the next person in as the one who had left.
- When a session ends, the browser drops that person's cart, the saved address they browsed from, and its push subscription. Other tabs are told at once (BroadcastChannel), and a refresh takes a lock shared by all tabs so that two tabs cannot retire each other's token.
- A production build refuses an API URL that is not https.
- The web app has its first unit tests (`pnpm --filter @maach/web test`, Node's own runner, no new dependency), for the redirect check and the policy.

**Left as it is, knowingly**

- An access token outlives sign-out and suspension by up to 15 minutes. That is the price of not reading the database on every request, as decided under M1.
- Within the limits above, one account can still hold up to three orders of Rs 1,00,000 each for ten minutes. Whether cash orders should have a lower ceiling, or new accounts a smaller one, is a business rule for the owner.
- Admins sign in with the same single SMS code as everyone else. A second factor, or an address allowlist on `/v1/admin`, should come before launch.
- A push subscription that a push service answers with 400 or 403 is kept. The fault may be ours, and deleting on it would let a key mix-up wipe every subscription. Ten per account is the bound.
- Deleted addresses and removed listings keep their rows. The account ceiling bounds how fast they can be made.
- Order numbers are sequential, so two orders reveal how many were placed between them.
- A store's phone number is not verified as its owner's.
- Bucket policy, encryption and lifecycle rules, and the edge that will add the proxy hop, do not exist in this repository yet. They are part of M6 and need their own review then.
- CI's service images are tags, not digests.


## Wish list and favourite shops (2026-12-24)

The owner asked for a wish list and favourites. The handoff has neither.

- A customer saves fish, not listings: "ilish", whoever has it today. A listing comes and goes with a shop's morning; the fish someone is waiting for does not. The Saved screen answers who has each one near them today and from what price, out of the one list of what is on sale near the place they chose.
- Shops are saved separately, as favourites. The two lists come back in one response (`GET /v1/me/saved`), since every screen with a heart on it needs both.
- Saving is `PUT` and unsaving is `DELETE` on the thing's own address (`/v1/me/saved/fish/{id}`, `/v1/me/saved/shops/{id}`), both answering 204 whether or not anything changed. A heart tapped on a bad connection is sent twice; the second must not be an error.
- 100 of each per account (`saved_limit_reached`). The lists are returned whole, with no pages, so they need an end. The count is taken under a lock on the user's row, or two phones could pass 100 together. Saving something already saved succeeds on a full list.
- Only a fish the catalogue still offers and an approved shop can be saved; anything else is a 404, the same answer as a shop that does not exist, so the endpoint cannot be used to ask which stores are awaiting review.
- A fish that is later retired, or a shop that is later suspended, stays on the list in the database and is left out of the answer; if it comes back, so does the heart.
- Signed out, the heart leads to sign-in and back to the same screen. A list kept in the browser until sign-in was considered and left out: it would have to be merged on sign-in, and a shared phone would hand one person's list to the next.
- The heart changes at once and is put back, with a sentence, if the API refuses or cannot be reached. The lists are dropped from the browser when the session ends, like the cart.
- The API's CORS policy now allows `PUT`. These are its first `PUT` routes, and every handler test passed while a browser was refused at the preflight; it showed up in the browser walkthrough. `TestTheWebAppMayCallEveryRoute` now asks the preflight for every route the router serves, so a method the policy leaves out fails in CI.

## Deals, fresh today, new in the market (2026-12-24)

The owner asked for a deals and offers section, "fresh today" and "new in the market". The handoff has none of them.

**What each one is**

- A deal is a lower price per kilogram on one listing until a time the store names. It is the store's own markdown on its own fish; there are no coupons, no platform-funded discounts and no codes, which would each need a ledger of who pays for what.
- A deal may run at most seven days from when it is set. A price that is lower for a month is the price. The usual price is shown struck through beside the deal's, so it has to be a price the store really charges; a week is short enough that it mostly will be. Nothing stops a store raising its price and then "marking it down". An admin view of price history would, and is not built.
- The table refuses a deal that is not below the listing's price, whichever of the two is being changed (`vendor_items_deal_is_below_price`). A deal whose time has passed is not applied, and is cleared by the listing's next edit, so that it cannot stand in the way of a later price cut. No job runs at the moment a deal ends.
- "Fresh today" means the store added to the listing's stock today, by the calendar in India, and still has some. It is read from `vendor_items.stocked_at`, which moves only when a store raises the stock: not when stock returns from a cancelled order, and not on any other edit. It is the store's word that fish came in, as the stock figure itself is.
- "New" is a listing's first seven days (`created_at`). A store that removes a fish and lists it again gets the label again; for a fish back in season that is right, and it is not worth more than a label.

**Where the time is applied**

- An order is charged the deal's price while the deal runs and the listing's own from the instant it ends, by the API's clock, in the one function every price is read through (`inventory.PayPerKgPaise`). `order_items` keeps the price charged, as before, and nothing else: an order does not record that it was a deal.
- A customer whose cart was priced during a deal and who orders after it gets `price_changed`, through `expected_total_paise` from the security review. They are shown the new total and may agree to it.
- The storefront's cache holds only what is true until the store changes something, so that one entry serves everybody nearby. A deal's end and both labels are ages, so they are settled per request on the way out (`storefront.Item.At`). The cached shape changed, so the cache key prefix went from `sf2:` to `sf3:`.
- A response may sit in a browser for half a minute, so the web app checks a deal's end again before showing it. What is charged never depends on that.
- Price filters and price sorting go by what a kilogram costs today. So does "Best price" on Explore.

**In the app**

- A tile or a row carries one small label. Money off comes first, then fresh today, then new, then the store's own tag; on a row "Best price" sits between the first two. The store's page has room for all of them, and says when the deal ends.
- The percentage is rounded down, and a deal of under one percent has no label, only the two prices.
- Home has three more rails: Today's deals (every shop's, deepest first), Just in today and New in the market (one per fish). A rail with nothing in it is not shown.
- Explore has three switches, On offer, Fresh today and New, any number on at once, and two more orders, biggest saving and newest. They live in the address bar like the rest (`deals=1`, `fresh=1`, `new=1`).
- Stores set a deal through the API (`deal` on a listing). The store-side screens are not built yet; when they are, this needs a control there.
- `seed-demo` gives the demo stores the day's deals and arrivals each day it is run, so a local demo has something in these rails.

## Voice search (2026-12-24)

The owner asked for a voice assistant to search by voice.

- It uses the browser's own speech recognition (the Web Speech API): no service of ours, no key, no dependency. Chrome and Safari send the audio to their maker to be turned into text. MAACH never receives audio, only the words, and only after a tap on the microphone. Firefox has no recognition, and there the microphone is not shown.
- It listens for one sentence. What has been made out so far is shown in the field and not searched: half a sentence is not a search.
- The words that carry a request and name no fish are taken off before searching (`lib/spoken.ts`), in English, Bengali and Hindi. The catalogue search matches every word it is given: "rohu fish" also finds surmai and topse, and "show me ilish" finds nothing. If nothing would be left, the sentence is searched as it was said.
- It listens in English as spoken in India (`en-IN`) for now. Listening in Bengali or Hindi returns text in those scripts; Bengali names are in the catalogue and Hindi ones are not, so this follows the language setting when that is built.
- It searches, and does nothing else. Adding to the cart or ordering by voice was left out: a misheard search costs a second, a misheard order costs somebody money.
- Checked in a browser with the recogniser replaced by a stand-in, because a headless browser has none that works: that covers our side (the button, the field, the search, each failure's wording), not a real microphone. It needs trying on a phone.

## English, Bengali and Hindi (2026-12-24)

The owner asked for the app in full English, Bengali and Hindi.

**What is translated**

- Everything a customer sees: every screen under the customer's routes, the browser-tab titles, error sentences, and the words read out by a screen reader. The store's and the admin's screens stay in English; they are staff tools and were not asked for.
- Fish and cuts have a Hindi name beside their English and Bengali ones (`names.hi`, migration 19), so they are read, and found by search, in Hindi. Most Bengal fish have no Hindi name of their own; a Hindi speaker at a Kolkata stall asks for them by the Bengali name, so that is what is written, in Devanagari, with Hindi's own word where one is in common use (हिल्सा, बांगड़ा, केकड़ा, झींगा).
- A fish is shown under its name in the customer's language with a second name beside it: Bengali under English, as before, and English under Bengali and Hindi.
- Shop names, shop descriptions, addresses, a shop's reason for declining and review text are what somebody typed, and are shown as typed.
- Digits stay Latin in all three languages. Prices are chalked up that way at the stalls, and two notations for one number on one screen would be worse than either.

**How**

- The choice is a cookie (`maach.lang`), not localStorage like the theme, because the server has to know it: every page is already rendered per request for its content policy, so it is rendered in the right language and does not arrive in English and change. Someone who has not chosen gets the first of the three languages their browser asks for.
- No library. A dictionary is a typed object per part of the app (`apps/web/src/messages/<language>/<part>.ts`), a value being a string or a function where something has to be fitted in. Bengali and Hindi are typed against English, so a missing sentence is a compile error; a test fails on a sentence left in English or written in the wrong script.
- The unit is the sentence. Nothing on screen is joined from translated pieces, because the three languages order their words differently.
- All three dictionaries are in the JavaScript every customer downloads. They are small next to the rest of it, and loading one on demand would mean a moment with no words.
- The API's error messages are English. The app chooses its own sentence by the error's code, in the customer's language, and never shows the API's wording outside English.
- The language setting is on the account screen and on the first screen a new visitor sees, each language named in itself so that it can be found by someone who cannot read the one showing.
- Voice search listens in the chosen language.
- A neighbourhood from the list, and a place found from the device's position, are stored under fixed names and worded on screen, so a place chosen in one language is the same place in another.
- A problem with a line of the cart reaches the app as the API's English phrase ("has only 2 kg left"). English shows it as it comes. The other two recognise the five phrases the API writes by their shape and say the same in a sentence of their own, with one general sentence for anything else. The API should send a code and the figures instead; until it does, a new phrase there shows as the general sentence here.

**Left as it is**

- A notification is stored in the words it was written in when it happened, which are English. On screen the app rewords it by its kind for Bengali and Hindi; the push notification the phone shows, and the SMS with the sign-in code, are still English. Sending those in the customer's language needs the account to remember a language, which is a small change to the API not made here.
- For the same reason a translated notification says less than the English one: which shop, and why an order was declined or cancelled, are in the English sentence and not in the data beside it. The order it opens says both.
- Shop owners write their shop's description in whatever language they like, once. There is no way to give it in three.
- The translations were written by the same hand as the code and checked for completeness by test, not by a native reader of each language. They should be read by one before launch.

## A located place is named after its neighbourhood (2026-12-24)

The owner asked for location to be part of a smooth experience. Finding the device's position and listing who delivers there was already built.

- A place found from the device's position used to be called "Current location" and nothing more. It is now called after the neighbourhood it is in ("Near Gariahat"), when it is within 2.5 km of the middle of one of the fifteen on the list; elsewhere it is still "Current location". It tells someone the app has understood roughly where they are.
- This is a name for a pin, never an address. Turning a position into a street address needs a geocoding service: Google's needs the key that is still owed, and the free ones either forbid this kind of use or would be sent every customer's position. That is the owner's decision to make, and the address form still asks for the address to be typed.

## Reviews with photographs (2026-12-24)

The owner asked for customer reviews with photographs, and feedback on the food and on the delivery.

**What a review holds**

- The overall rating, as before, is the one thing asked of everyone and the one that makes a shop's rating. A rating each for the fish and for the delivery are optional and are shown beside the review; they are not averaged into anything yet. A second average per shop would need enough of them to mean something.
- Up to three photographs. A review is still written once and cannot be edited.
- A shop's reviews are public on its page, newest first, without who wrote them or which order they were for.

**Photographs**

- The browser shrinks a photograph to 1600 pixels on its longer side and sends it straight to the bucket through a URL that takes one JPEG of a stated size. Nothing that large should pass through the API, and a phone's camera file is several megabytes.
- The API then reads each upload, decodes it and writes it out again as a new JPEG, and deletes the upload. The copy it made is the one kept and shown. A phone writes where a photograph was taken into the file, to a few metres, and a review is public and usually written at home; a re-encoded image has pixels and nothing else. It also means whatever is served was produced by our encoder, not sent by a stranger. The browser's own shrinking does the same, and is not relied on.
- Limits the API holds: JPEG only, 1.5 MB, 2048 pixels a side (checked from the header before any memory is set aside for the pixels), three to a review, thirty upload URLs an hour per account, two decodes at a time per process.
- The work on photographs is done before the transaction that writes the review, never under its row locks. If the transaction then fails (the order was reviewed a moment before), the copies are removed.
- The bucket is private, and separate from the one holding stores' KYC documents; the API will not start if the two are the same. A photograph is seen through a link good for fifteen minutes. That means a browser cannot keep one between visits; when there is a CDN in front of the bucket, review photographs should move to stable addresses behind it.
- The page's content policy now names the bucket's origin for images and uploads (`NEXT_PUBLIC_MEDIA_ORIGIN`), and still nothing else outside the site and the API.

**Moderation**

- An admin can take a review down and put it back, from its order in the admin screen. A review that is down is not listed and does not count towards the shop's rating; its author still sees it on their order, told that it was taken down. Nothing is deleted.
- There is no queue of new photographs for an admin to look through, and no automatic check of what a photograph shows. Reviews are tied to delivered orders, which bounds who can write one, but before launch someone has to decide who looks at new photographs and how often.

**Caching**

- The first page of a shop's reviews is cached per shop for thirty seconds and dropped when a review is written or taken down. Later pages are read each time: a cursor is the caller's to invent, and a cache keyed on one would be theirs to fill. The cache holds a photograph's key, not its link, so a cached review never carries a link that has run out.

## What the quick apps do, and what was taken from them (2026-12-24)

The owner asked for whatever makes today's delivery apps (Blinkit, Zepto, Licious and the like) feel smooth to be built here. Their own engineering posts and help pages were read for it; where a practice could only be found in a third party's teardown, or was an inference, it was treated as a suggestion and not as evidence. What follows in this file under later headings came out of that. Two things said plainly:

- Several things commonly credited to those apps had no source from the companies themselves: skeleton screens, haptics, carts kept on the device, free-delivery progress bars. They are judged here on their own merits.
- Much of what those companies describe is about a fleet of riders and thousands of items: live maps, ETA models, stress-based throttling by locality. MAACH's shops deliver their own orders. Those parts are not copied.

## A screen seen before comes back at once (2026-12-24)

- The lists the storefront shows (what is on sale, the shops, a shop's page, its reviews) are remembered in the tab's memory for five minutes, eighty answers at most, least recently used out first (`lib/remembered.ts`). A screen that has an answer shows it immediately and asks the API again behind it; the screen changes if the answer did. Going from the home screen into a shop and back used to be two waits with grey boxes; now neither is.
- Only a first page is remembered, and only what is the same for everybody. Nothing of the person's own (orders, addresses, the cart's price) goes in, so there is nothing to clear when they sign out, and nothing remembered is trusted for more than showing: the cart is priced and the order placed by the API.
- If the refresh fails and there is something on screen, it stays, with no error over it. A list a minute old is more use than a message where it was. A screen with nothing to fall back on still says it could not be loaded.
- No data-fetching library was added for this. It is about seventy lines and the four places that use it.

## On the home screen, and with no connection (2026-12-24)

- MAACH can be put on a phone's home screen: a manifest, icons at the sizes asked for and a maskable one, drawn from the mark the app already uses (the owner's logo, when it comes, replaces them). The account screen offers it while the browser is willing, and never nags: Chrome's own banner is held back, and the card is gone once the offer is used.
- The service worker, which until now only showed order notifications, also answers a page request that cannot reach the network with a page of our own, kept on the device, that says so in the three languages. It keeps nothing else. Prices and stock are only worth showing fresh, and an order is somebody's own; neither belongs in a cache that outlives the tab.
- The worker is now registered for every visitor, not only those who switch notifications on.
- Pictures go out as AVIF or WebP at widths that stop at what a phone's column can show, and are kept by browsers for a month.
- Not done: adjusting picture quality to the connection, as Swiggy describes. The pictures here are few and already small; it would be effort with nothing to measure it against until there are real users on slow phones.

## Buy again, steppers on the lists, and what the cart is short of (2026-12-24)

- **Buy again.** A signed-in customer's home screen opens with the fish they have had delivered before that are on sale near them now (`GET /v1/orders/bought-before`: one entry per fish, as last taken, from delivered orders only). Each is offered from the same shop where that shop still has it and from the nearest otherwise, in the cut and weight of last time where the shop still sells it that way, and at today's price. Where it does not, the tile falls back to the plain pack and does not pretend. A visitor, or someone who has bought nothing, sees no such row.
- The API says what was bought. Whether it can be bought now is worked out in the app against what is on sale, which it has already asked for; a second catalogue query on the server would only repeat that.
- **The "+" becomes a stepper.** Once a fish is in the cart, its tile or row shows "− 1.25 kg +" in place of the "+", and its weight and price follow the cart. Stepping below the least the shop sells takes it out. The stepper needs a row of its own, so the tile grows by one while it shows.
- **What the cart is short of.** The cart screen says, from the API's quote, how much more would meet the shop's minimum, and once that is met, how much more would save the delivery fee (`free_delivery_above_paise` is now in the quote, and null where there is no fee to save). The bar that follows the customer round the app says the same, reckoned from the shop's page as the tab last saw it with the API's own arithmetic; where that page has not been seen there is nothing to reckon from and the bar says nothing. It never invents a figure.
- A minimum comes before free delivery: until it is met there is no order to deliver.
- None of the quick-commerce companies describes a free-delivery progress bar in its own words; teardowns criticise Blinkit for not showing its threshold while adding. This is built because not being told is the worse experience, not because someone else does it.

## The typefaces are in the repository (2026-12-24)

- DM Sans, Noto Sans Bengali and Noto Sans Devanagari were fetched from Google's servers each time the app was built. A build in CI failed when one of those fetches came back malformed; nothing in the change being built was wrong. A build should not depend on another company's server answering, least of all a deploy made in a hurry.
- The four files the app uses are now in `apps/web/src/fonts`, with their licences (all SIL Open Font License 1.1) and a note of where each came from. They are the published files, unchanged.
- Each is declared with the range of characters it covers, so a browser fetches a file only when a page has a character from it: an English page fetches DM Sans alone, a Bengali page one more, a Hindi page one more.
- Bengali and Hindi share the sentence-ending danda, and both fonts have it. The font list is ordered per language so that a Hindi page draws it from the Devanagari font it already has.
- No font package was added as a dependency; four files that change once in years are not worth a place in the lockfile.

## Ordering on a bad connection (2026-12-24)

- **An order that gets no answer is sent again by the app**, twice at most, a moment apart, under the same idempotency key, so however many arrive one order is made. Only if all three get no answer is the person told, and told the thing they are wondering: "We could not tell whether your order went through. Press the button again: it will not be placed twice." The key was already reused on a second press; what is new is not making the person press, and not answering a lost connection with a sentence about their connection.
- Only a request that got no answer at all is sent again. A refusal from the API is an answer and is shown.
- **An order page whose live stream cannot get through still moves.** After two failures in a row the order is also asked for in the ordinary way each time round, and its steps applied, until the stream works again. Some networks hold back a response that never ends; on those the page used to sit still.
- **Reconnecting is spread out.** The wait before trying the stream again doubles with each failure up to fifteen seconds, and within that has an element of chance (`lib/backoff.ts`). When the API restarts, every open order page loses its stream at once; without the chance they would all come back in the same instant, and again a second later.
- The wait ends early when the phone comes back online or the tab is brought to the front, which is when someone is looking again.
- **The rule for cancelling is said.** While an order can be cancelled the page says until when (the shop starting to prepare the fish) and that nothing is owed. Once it cannot, the page says so and says to call the shop, instead of the button simply not being there.
- Taken from the research with a correction: Swiggy's own documentation says its checkout is not idempotent and tells callers to look at the order list before retrying after an error. Ours has been idempotent since M4, so the retry is safe to do without asking.

## What a cut leaves (2026-12-24)

- **Fish is still weighed and priced whole.** Nothing about a price changed. What is new is that a store can say, for each cut it offers, roughly what share of the weight paid for is left after it and roughly how many pieces a kilogram makes, and the customer is told what their chosen weight comes to. The most common complaint about buying fish through an app is paying for 500 g and receiving 380 g; the answer is not a different price but being told before paying.
- **Both figures are a range and both are the store's.** A fishmonger can honestly say "75 to 80 per cent", not "77". One of the two may be given without the other, and neither is required. We publish no figures of our own for a species or a cut: a platform-wide table would be wrong for most fish most days, and it would be our promise instead of the store's.
- **A store that has said nothing is not guessed for.** The line is simply absent. Whole fish says nothing because it leaves all of itself.
- **The weight after cutting is given to the nearest 5 g, the pieces in whole pieces and never fewer than one** (`lib/after-cut.ts`). An estimate to the gram would claim more than a knife can deliver.
- **It is said in the same words in three places**: where the weight is chosen, in the cart (from the API's quote, not from what the browser remembers of the shop's page), and on the order. One component does all three (`components/after-cut.tsx`), so they cannot drift apart.
- **The order keeps what the customer was told.** The four figures are copied onto the order's line with the price when it is placed (`order_items`, migration 21). If the store changes its estimate the next day, yesterday's order still shows yesterday's. The admin's view of an order shows it too, since it is the first thing to look at when a customer says the weight was short.
- Limits: a share from 1 to 100 per cent; pieces from 1 to 500 a kilogram (small prawns run to a few hundred). A range must run upwards. Checked in the handler and again by the table.
- The demo stores' cuts carry plausible shares (cleaned 80 to 85, Bengali cut 75 to 80, curry cut 70 to 75, steaks 65 to 70, fillet 40 to 45). They are demo data for a demo store, not advice; a real store enters its own.
- **Not built here:** the store's own screen for entering these. The store-side screens are a later milestone; until then the figures go in through the listing API (`cuts[].after_cut_percent`, `cuts[].pieces_per_kg`), which is what that screen will call.

## Reporting a problem with an order (2026-12-24)

- **A customer can say what was wrong with a delivered order**, once per order: short weight, not fresh, wrong fish, wrong cut, something missing, arrived damaged, or something else, with their own words and up to three photographs. It is a separate thing from a review. A review is public and is about the shop; a report is private, is about one order, and is waiting for somebody to do something.
- **For a day after delivery** (`orders.IssueWindow`). Fish does not keep: a day later nobody can tell from a photograph how it arrived. After that the order says the day has passed and offers the shop's number. The length is ours to change; the owner may want it shorter.
- **A photograph is required where a photograph is the evidence** (not fresh, wrong fish, wrong cut, damaged) and words where the problem is "something else". A missing line cannot be photographed and few kitchens have scales, so those two need neither. Without this whoever settles a complaint has nothing to go on but two people's word.
- **Photographs are kept exactly as a review's are**: uploaded straight to the bucket, decoded and written out again without their metadata, the upload deleted. They share the review's limits and its thirty upload URLs an hour. A key handed out for a review cannot be attached to a report or the other way round; each has its own folder.
- **The customer, the store and an admin all see the report on the order.** The store's owner is notified in general terms ("the customer says the fish was not fresh"); the customer's own words are not put into a notification.
- **An admin answers, once, in words written for the customer**, who is notified with exactly those words, in whatever language they were written; the app's other languages translate the title and leave the answer alone. The answer cannot be changed afterwards and the form says so. Of two admins answering at once the first one's words stand.
- **No money moves here.** There is no refund path yet (online payment is not live), and when there is, a refund is a decision with its own record, not a side effect of typing an answer. The admin does whatever was decided and then says so.
- **Each list of orders can be narrowed with `?issue=open` or `?issue=resolved`**, which is how the admin's "Problems waiting" works. No separate queue or table of tickets: the unit of work is still the order.
- **Not built here:** the store's own screen showing the report (the store-side screens are a later milestone; the API already returns it to the store), a second message from the customer after the answer, and any automatic outcome. Who answers reports, and how fast, is the owner's to decide.

## The spellings people type (2026-12-24)

- **Search was measured, not assumed.** 151 ways of typing 34 fish were tried: the Bengali name in Roman letters the several ways that is done, with "mach" or "fish" after it, Hindi and English names, slips of a thumb. 24 did not bring the fish up first. All 151 now do, and the list is a test (`cmd/api/search_spellings_test.go`): a spelling found later that fails is added to it.
- **A word that only says it is a fish is not searched for**: fish, mach in its spellings, মাছ, मछली (`catalog.NormaliseQuery`). "koi fish" used to find surmai and topse, whose aliases are "seer fish" and "mango fish", and not koi. It is dropped only when something else is left to search for; "macher" alone is searched as it is and still finds nothing. Voice search already did this in the browser for whole sentences; typed search had not.
- **The other misses got aliases, not a lower bar** (migration 23). "pomplet" is 0.38 from "pomfret" and "toona" 0.22 from "tuna", against a line of 0.5 that was set where the catalogue separates cleanly. Lowering it for everyone lets unrelated fish in; an alias says this spelling means this fish.
- "bangra" is one letter from Tangra and from "bangda" (mackerel). As a typo it went to Tangra, by the rule that a fish's own name outranks an alias. It is a real spelling of bangda, so it is now an alias of mackerel and goes there.

## How long a shop usually takes (2026-12-24)

- **A shop's delivery time is measured, not promised.** It is the median, over the shop's most recent deliveries (up to twenty, in the last thirty days), of the time from the order being placed to its arriving, to the nearest five minutes. Nobody types it in, so nobody can type in ten minutes; and the platform makes no promise on a rider's behalf that it has no way of keeping, since shops deliver themselves.
- **From placing, not from accepting.** That is the wait the customer has. A shop that is slow to accept is slow to deliver.
- **The median**, because one order that sat for three hours on a festival evening should not become the shop's usual time. With fewer than five recent deliveries there is no figure and nothing is said: a new shop is not marked down for being new.
- **Worked out when an order is delivered**, in the same transaction, and kept on the shop's row (migration 24), as its rating is. Reading it costs nothing. The shop's row is locked first so that of two deliveries at once the second counts the first (`LockVendorFigures`, which the rating now shares).
- **A figure worked out more than thirty days ago is not shown** (`vendors.UsualDeliveryMinutes`): a shop that has stopped delivering has no usual time. The check is made when an answer is written, not when the shop is cached.
- **Never under five minutes**, the unit it is rounded to. Only test and demonstration orders are delivered faster.
- **Said where the decision is made and where the wait is**: beside the shop's rating in lists ("about 45 min"), on its page, under the address in the cart, and on an order until it arrives. It is always "usually" and "about". No clock time is promised on an order.
- Not done: a time by distance. The same shop takes longer to reach the far edge of its area; with one figure per shop the customer at the edge is told slightly too little. It needs more deliveries per shop than a new platform has before a second variable can be trusted.

## Without a connection (2026-12-24)

- **The app says when the phone has no connection**, in a small notice over the top of every screen for as long as there is none, and "Back online" for a moment when it returns. A screen that stops changing without a word looks like a broken app. The notice takes no presses: whatever is under it (a list already loaded, the cart, an order) still works.
- **It goes by what the browser is sure of.** A browser that says "offline" is right; one that says "online" means only that a network is attached. So the notice appears on "offline" alone, and "online again" is treated as a reason to ask once more, not as proof it will work.
- **A list that failed asks again by itself when the connection comes back** (`useAgainWhenOnline`): the shops nearby, the fish on sale, a shop's page, the orders and the notifications. The "Try again" button stays for the failures a returning connection does not explain.
- **The offline page tries again by itself too.** It is what the service worker shows when a page is asked for and cannot be fetched, at that page's own address. It now asks for that address again every eight seconds with a plain refresh, no script: without a connection the same page comes back from the device at no cost; with one, the person is where they were going.
- **Web Vitals are not reported yet.** Measuring how fast the app is on real phones needs somewhere to send the numbers, and the handoff puts metrics (Prometheus, OpenTelemetry) in the infrastructure milestone. A reporting endpoint that only writes log lines would be thrown away then, so it waits for that milestone.

## Regular orders (2026-12-24)

- **A customer can have a cart ordered for them on chosen days of the week**, at a time of day they pick: the owner's "a customer who would like to buy fish every day". It is set up from the cart ("Get this regularly"), which already holds the shop, the address and the lines, and is managed under the account.
- **At that day's prices.** Fish is priced every morning; a regular order at a fixed price would be a contract the shop cannot keep. The customer's guard is a limit: a day that would cost more is not ordered and they are told. The form offers a fifth above today's total and can be left empty.
- **Cash on delivery only, and no monthly bill.** There is no online payment yet and nothing to charge a month against. When there is, paying monthly is a decision about credit that belongs to the owner.
- **The worker places it as the customer would have** (`Service.Place`, once a minute), so every rule an order has applies with no second copy of it: the shop's hours and stock, its minimum, the delivery area, three open orders at most. The shop gets an ordinary order and has to accept it.
- **One order a day, whatever happens.** The day's order is placed under one idempotency key (`regular-<id>-<date>`) and its outcome written once (`regular_order_runs`, unique on the day). Several workers, a restart half-way, a retry: one order, one notification.
- **The customer is told every day it comes due**: that the order was placed, with its number and total, or that it was not and why. They pressed nothing that day; silence would mean either fish at the door they forgot about or no fish and no explanation. Ten reasons are named.
- **A shop that is closed at the time is tried each minute for an hour, then the day is given up.** Fish asked for at seven is not sent for at noon. For the same reason a day the worker did not run is recorded as missed and apologised for, not placed late.
- **Setting one up, changing it or starting it again never places an order at once.** Its first day is today only if its time is still to come; otherwise the next of its days. Without that, starting a paused seven-o'clock order at ten would order fish at ten.
- **Times are on the half hour from six to eight in the evening**; five regular orders a person. What one orders cannot be edited: end it and set up another from the cart, which is the screen that knows how to choose fish.
- **An address that has been removed pauses it** the first day it comes due, since it can never be placed again as it is.
- Not built: the shop seeing that an order is a regular one (it is an ordinary order to them), skipping a single day in advance, and anything by the month.

## A receipt for an order (2026-12-24)

- **An order has a receipt**: one page with both parties, each line's weight, rate and amount, and the totals, that prints or saves as a PDF. It is offered from the moment the shop accepts the order; an order that was declined or cancelled has none.
- **Every amount on it is the order's own.** The page adds nothing up: the line totals, the fish and cutting subtotals, the delivery fee and the total are the figures the API stored when the order was placed. A receipt that recomputed them could one day disagree with the order by a paisa.
- **It is not a tax invoice and says so.** It shows no GST, no rate and no registration number. Fresh fish, cutting and delivery are taxed differently from one another, and whether the shop or the platform is the supplier decides who would issue an invoice at all. Those are the owner's accountant's to settle; until they are, a document that looked like a tax invoice would be a false one. When they are settled, the tax lines belong on the order (worked out by the API and stored), and this page will show them like any other amount.
- **Printing is the browser's.** "Print or save as PDF" calls the browser's own print, which on a phone offers saving as a PDF. No PDF is generated on the server. What is round a page on screen (the bars, the cart, the connection notice, the button itself) is left off the paper.

## Photographs of particular fish (2026-12-24)

- **Sixteen more fish have their own photograph**: rohu, koi, magur, shol, pangas, tilapia, bhetki, pomfret, mackerel, surmai, tuna, lote, golda chingri, tiger prawn, sea crab and dried shrimp, beside ilish. The other twenty-eight are still shown by a picture of their kind, small, as before.
- **Only pictures nobody owns**: CC0 or public domain, read from Wikimedia Commons' own record of each file on the day it was taken, not from a search result. Where each came from, who took it and under what terms is in `apps/web/src/photos/SOURCES.md`, a row a file.
- **Only pictures that are certainly that fish.** Every candidate was looked at. Several were left out because the fish did not match its label or its place: the one filed as chitol has the row of eye-spots of a clown featherback, a different fish; the one filed as katla shows rohu; the one filed as mrigal was caught in a river that species does not live in. A wrong fish under a right name is worse than no photograph, on a shop's counter most of all.
- **Why not all forty-five.** For most Bengali river fish (pabda, tangra, parshe, topse, aar, boal and others) every good photograph found is under a licence that asks for credit and share-alike, which is not "no copyright". Those need pictures of the owner's own: a morning at a market with a phone would cover them, and would look more like Kolkata than anything from a library.
- Photographs are cropped square to 800 pixels and re-encoded, which also drops whatever the camera wrote into them.

## The shop's own app (2026-12-24)

- **Shops now have screens.** Until this a shop could only work through the API. `/vendor` is its app: Home, Products, Orders and Account behind one sign-in at `/vendor/login`. It was built on one branch and merged whole, so that no tab ever led nowhere.
- **Only Products has an approved frame** (`04 / My Products`), and that screen follows it: title and "Listing" button, the search box, a chip for each state with its count, the sort, and a card with photograph, name, cut, price, stock and pencil. Home, Orders, Account, the listing form and an order's page have no frame yet. They are made of the same tokens and components and nothing else, and are for the owner to look at and send frames for where they want them different.
- **A gate, for the person and not for security.** `StoreGate` loads the shop once and tells anyone the screens are not for where they stand: a customer's session, no shop on the number, a shop being checked, turned down (with MAACH's reason), or suspended. Every `/v1/vendor` route still decides for itself.
- **Signing in at the shop's door makes the account a shop's.** That is the API's rule, not new: a number that signs in there is a vendor's from then on, and can still buy fish.
- **Registering a shop is not here.** It needs the onboarding frames (documents, address, map pin). Until then a shop is registered by MAACH, which is what the gate tells a number without one.
- **The whole list of listings is on the phone.** A fish shop has a few dozen. Search, the chips' counts and the sort are done there (`lib/listings.ts`), with no request per keystroke.
- **The listing form takes what a shopkeeper says and sends what the API takes**: rupees and kilograms in, paise and grams out; a range typed in one box means that figure to itself; it is checked before it is sent, in words (`lib/listing-draft.ts`, tested apart from the screen). A deal ends at the shop's closing time, today or on the third or seventh day; within the hour before closing "today" means tomorrow.
- **Orders are in three piles and each card has one button**: the next step. An ordinary order never needs opening. A new order shows the minutes left to answer; declining needs a reason because the customer is told it. The piles are asked for again every fifteen seconds while the screen is in front of someone and whenever the phone comes back to it; there is no live stream for a shop yet, and at one request a quarter-minute per open shop none is needed.
- **An order's page is what the person packing needs**, in the order they need it: what and how cut, what the customer was told the cut would leave, their note, where and whom to ring, the cash to take.
- **Cash on delivery cannot be switched off from the app**, though the API has the switch. Cash is the only way to pay today; a shop that switched it off could not be ordered from at all.
- **The shop's name, address and number are shown and not edited.** They were checked when the shop was approved; changing them is MAACH's to do.
- The shop's screens are in English, Bengali and Hindi like the customer's. The admin's are still English only.

## The shop's notifications (2026-12-24)

- **One inbox, two doors.** A person has one inbox whatever they are doing; a shopkeeper who also buys has both kinds of notice in it. The same list is now reached from the shop's Home (a bell with the unread count) and from the customer's account, and each notice opens where it belongs: one written for the shop opens the order in the shop's app, one written for the customer opens it in the customers'. Before this, a shop's notices could be read but led nowhere.
- **The shop's Account has the switch for notifications on this phone**, the one the customer's account has. A new order has ten minutes; the shopkeeper should not have to be looking at the app to learn of it. It shows only where the browser and the API can do it.

## A shop registers itself (2026-12-25)

- **A shop can now register from its phone.** Until this the API could register a shop and no screen could; a new shop had to be put in by hand. A number with no shop is offered the form; once sent, the shop adds its documents; MAACH approves or turns it down as before, in the admin's screens.
- **Where the shop is comes from the phone standing in it.** There is no map to drop a pin on (a map needs a provider and a key, which is the owner's to choose). The shopkeeper stands at the stall and presses one button. How far the shop delivers is measured from that spot, so it has to be the stall and not a typed address's guess. A spot outside the cities MAACH serves is refused by the API and the form says so in its words.
- **Documents go from the phone to the bucket**, through an address the API gives for one file of one size, and are then filed by the API as before. What is not a PDF, JPEG or PNG of up to 10 MB is refused on the phone, before anything is asked of the API. The page's content policy names the documents bucket as somewhere a file may be sent (`NEXT_PUBLIC_DOCUMENTS_ORIGIN`) and shows nothing from it.
- **A shop can see which documents it has on file** (`GET /v1/vendor/documents`: the kind and where it stands, never a link). Only an admin could list them before, so a shop coming back to the screen could not tell what had arrived.
- **None of the five documents is required by the form.** Which a shop must have is MAACH's rule to make when it reviews one, and may differ for a market stall and a company; the form says to send what there is. Each kind has a line saying what counts as it.
- **A shop that was turned down corrects itself in the same form**, opened on what it sent, under MAACH's reason. That is the API's own rule: registering again is how a rejected shop is resubmitted.
- **The registration screen is outside the gate** the shop's other screens are behind, because it is for exactly the people that gate turns away. An approved shop that opens it is taken to its own screens.
- No frame exists for these screens either; like the rest of the shop's app beyond Products they are made of the approved tokens and components.

## The launch audit (2026-12-25)

The audit itself is in `docs/audit/`. These are the choices made while fixing what it found.

**Load tests**

- **A made-up city, written through the API's own services** (`api seed-load`), and a file of half-day access tokens for it. Signing thousands of simulated phones in through a mail catcher was why no load test had ever carried more than forty customers. The command refuses to run in production.
- **A virtual user is a person, not a request rate.** `journeys.js` has people read the screen between taps; how long they read is a setting, because "100,000 concurrent users" is 5,000 requests a second or 25,000 depending on it.
- **The database gives its own account of every run** (`load/integrity.sql`). A load script can only count the answers it was given.

**The read path**

- **What a shop has on sale is cached once per shop**, not once per map cell and category. Kept per cell, every listing was stored once for each of the hundred or so cells its shop reaches and fetched whole by every request in each.
- **A process keeps the documents it has read, decoded** (`redis.Local`), until the moment written inside each one. Redis and every process drop a document at the same time, so nothing is staler than the thirty seconds it was given.
- **Except when it cannot be loaded again.** With the database not answering, a process serves its own expired copy for up to five minutes. This is the one place something older than thirty seconds is shown. Nothing can be bought on the strength of it: with the database away there are no orders.
- **Offers are sorted by their keys**, and each offer is moved once. Sorting the offers themselves was a quarter of the home screen's cost.

**Ordering**

- **A cart that cannot be bought is refused on a read that takes no lock**, shared by everyone asking in the same quarter of a second (`glances`). The price is that fish given back by a cancelled order may be refused for up to a quarter of a second on other processes. The process that did the giving back forgets its own look at once.
- **Orders for one shop wait their turn in memory, four at a time per process** (`counters`). A rush on one stall used to occupy every database connection the process had.
- **A regular order's day whose order exists is always recorded as placed**, and a day already recorded as skipped is corrected by the worker that placed the order. The customer may then be told twice, wrongly and then rightly; the alternative was being told wrongly once.
- **A suspended account's regular orders are not placed**, and nothing is recorded for the day: restored within the hour, the day's order is placed.
- **The customer's row is locked `FOR NO KEY UPDATE`.** `FOR UPDATE` also refused the lock every foreign-key check takes, which deadlocked placing an order against declining another of the same customer's.
- **What follows a commit does not depend on the request.** Announcing the order and reading it back have a context of their own (five seconds). An order that committed is never answered as a failure because the customer's connection dropped in that instant.
- **A shop's stock edit says what the shop was looking at** (`stock_seen_grams`). A figure typed from a stale one is refused with the true one; a figure the shop did not touch is left as it truly is. The second rule exists because the shop's form sends every field on every save. A request without the field is taken as given, so nothing that already calls the API breaks.
- **Twenty submissions with photographs an hour per person**, counted before anything is read and whether or not they succeed, failing closed.

**When something is slow or gone**

- **Every request has ten seconds** (live streams excepted). The slowest thing a request does by design takes a few.
- **"Busy" is a 503 with `Retry-After`, not a 500**: a request that ran out of time, a statement the database gave up on, a database or Redis that cannot be reached. A 500 tells the app not to retry and tells monitoring the code is broken; neither is true.
- **The API turns away what it cannot answer**: past 64 requests in flight for each processor, the next is refused at once. 64 is where, measured, taking on more made everything slower. Without it the API did not degrade past its capacity, it collapsed.
- **Redis gets one second**, one retry, and a circuit breaker: three failures in a row and the client stops asking for two seconds at a time.
- **`/readyz` no longer fails for want of Redis.** *This departs from the handoff*, which says "`/readyz` (DB + Redis ping)". Redis is still pinged and still reported, as `degraded`. But the cache, the throttles and the push queue are all done without when Redis is away, and saying "not ready" took every process out of service together for something each could do without. Measured with Redis stopped: one request took two seconds, and then browsing and ordering went on at their usual speed. What does stop is signing in, since codes are kept in Redis; that is said in the runbook.
- **Told to stop, the server says "not ready" and serves five more seconds** (`SHUTDOWN_DELAY`; none on a developer's machine).

**What can be seen**

- **Prometheus metrics and the Go profiler on an address of their own** (`METRICS_ADDR`), required in production. Requests are labelled by route pattern, never by path: a path carries ids and a query can carry a phone number. This is not the OpenTelemetry tracing `docs/PLAN.md` names; tracing waits for somewhere to send it.

**Production settings**

- **Production refuses plain-text connections** to Postgres (`sslmode=require` or stricter) and Redis (`rediss://`), and refuses the signing secret CI uses as it already refused the Makefile's.

**Web**

- **A request is given up on after twenty seconds**, twice what the API gives itself.
- **The key an order is placed under is kept beside the cart for ten minutes**, with the address and note it was sent with. Long enough for a lost answer, a reload and a second press; short enough that the same cart tomorrow is a new order and not yesterday's handed back.
- **Only the refresh endpoint ends a session.** A refused token, an API that cannot be reached and a failed restore each leave the person's cart and place alone.

## After the audit: the database connection budget (2026-12-25)

Roadmap findings N1 and N2 (`docs/audit/NEXT_IMPLEMENTATION_ROADMAP.md`).

- **Pool sizes are settings** (`DB_MAX_CONNS`, `DB_BROWSE_CONNS`, `DB_WORKER_CONNS`), with the handoff's twenty a process as the default. A worker opens ten where it opened fourteen: it runs a handful of statements at a time.
- **A process that asks for more than half of what the server can spare does not start.** There are always at least two of everything, and twice that for a moment during a release. The log line at start-up says how many processes of this size fit.
- **No pooler at launch.** *This departs from `docs/PLAN.md`*, which puts PgBouncer in from the start. The arithmetic does not ask for it: the stated target needs about ten API processes by the measured 1,900 reads a second each, which is 200 connections; a `db.m6g.large` allows about 900. A pooler would be one more thing that can fail in front of every query, to solve a problem the sizing does not have. It is added when processes times pool size passes about 60% of `max_connections`.
- **PgBouncer in transaction mode is supported and is tested, so that adding it is a change of settings and not a project.** `DATABASE_POOLING=transaction` makes the process ask for nothing at connection start-up. The statement timeout, the plan mode and the read-only browse lane then come from the database roles (`api db-roles`), and **the process checks that they are in force and refuses to start if they are not**. The check runs when connected directly as well; there it only confirms what was asked for.
- **PgBouncer must be 1.21 or later with `max_prepared_statements` set.** pgx keeps its prepared statements; nothing in the query path was changed for the pooler. The Go suite runs through it in CI (`pooled`).
- **Migrations never go through the pooler** (`DATABASE_MIGRATE_URL`): they hold a session lock, which transaction pooling cannot keep. `api migrate` refuses to guess.
- **Two database roles**, `maach_app` (rows only, no schema changes, cannot switch off the trigger that keeps order history append-only) and `maach_browse` (read-only). The pooled test run signs in as `maach_app`, so the whole suite is also the test that the application needs nothing more than that role has.
- **The role scripts are compiled into the binary** (`api db-roles`, `api db-roles apply`) so that what is tested is what is run.

## After the audit: cash and the ledger (2026-12-25)

Roadmap findings N7 and N8.

- **Delivered is not paid.** *This changes behaviour the handoff implies*: a cash order used to become `paid` in the statement that marked it delivered. It now stays `cod_due` until whoever took the cash records the amount (`POST /v1/vendor/orders/{id}/cash`). The record is made once, names who made it, and the customer is told the figure. A different amount afterwards is refused; correcting one is for an admin, through the ledger.
- **Less than the bill needs a reason** and leaves the order `cod_short`. Zero is allowed: the customer took the fish and paid nothing.
- **Commission is on the goods, at the rate the order was placed under** (`orders.commission_bps`, copied from the shop when the order is created). The delivery fee is the shop's own. When less than the bill was collected, what was handed over is taken to have paid for the goods first.
- **For a cash order the shop holds the money, so the commission is a debt of the shop to the platform.** It is a debit to the shop's balance in the ledger, booked in the transaction that records the collection. Nothing collects it yet; settlement is roadmap N12.
- **The ledger is double-entry and append-only, and the database enforces both.** A transfer whose entries do not add up to nothing cannot be committed (a deferred constraint trigger); a row cannot be updated, deleted or truncated (triggers that refuse it, for the owner too). The application's own role cannot switch those triggers off. A balance is always a sum, never a stored figure.
- **One fact is booked once.** A transfer carries the fact it records (`cash_collection:<id>`) under a unique constraint, so a retry finds the first booking.
- **A shop's "taken today" is cash recorded today**, not the total of orders delivered. Delivered orders with no cash recorded are counted separately, as work still to do.
- **Orders already delivered were given the collection the old rule assumed**, in full, by the migration, marked as recorded by the system. Nothing had been deployed; the rule that a paid order has a collection has to hold for every row.
