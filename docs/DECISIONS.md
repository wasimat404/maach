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

- Go 1.23 as the handoff specifies, but it is past upstream support (current is 1.27): chi, pgx, go-redis and goose are pinned to their last releases that build on 1.23 (v5.3.2, v5.7.6, v9.18.0, v3.26.0). Recommend raising the Go version before launch; it is a `go.mod` and CI variable change.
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
