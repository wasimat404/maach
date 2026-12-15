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

- `openapi.yaml`, `packages/api-client` and the sqlc setup plus its CI diff check: M1, with the first `/v1` endpoints and queries.
- Seed data: admin user in M1, catalogue and demo vendor in M2.
- `cmd/worker`: with the first background job.
- PWA manifest and service worker: M5, with Web Push.
- OpenTelemetry, Prometheus metrics, Sentry, Dockerfiles, Helm, Terraform: M6.
