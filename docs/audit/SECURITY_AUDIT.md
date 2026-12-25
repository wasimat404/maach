# Security audit

2026-12-25. A read of the whole API, the web app, the CI workflow and the
local configuration against OWASP ASVS 5.0 and the OWASP API Security Top 10,
by a reviewer who had not written the code, followed by fixes and tests.
OWASP MASVS does not apply: there is no native app, only the installable web
app.

**Result: no critical and no high finding in the API. One high in the web
app (an open redirect), fixed. Three medium, of which two are fixed and one
is the owner's to decide. Seven low, of which two are fixed.**

The last security review was on 2026-12-21 (`docs/DECISIONS.md`, "Security
sweep"). What it recorded as accepted knowingly is not repeated here.

## How it was done, and what was not

| Method | Done? |
|---|---|
| Manual review of every route's authentication and per-object authorization | Yes |
| Manual review of sign-in, sessions, tokens, cookies | Yes |
| Manual review of uploads, outbound requests, SQL | Yes |
| Static analysis: `gosec` (in `golangci-lint`), `go vet`, `eslint` | Yes, in CI on every push; 0 findings |
| Dependency scan: `govulncheck`, `pnpm audit` | Yes, in CI on every push; passing |
| Secret scan: `gitleaks` | Yes, in CI on every push; passing |
| Dynamic tests of authorization (one account trying another's objects, the wrong role on each route group) | Yes: `TestRoleGuards`, `TestVendorsCannotTouchEachOthersListings`, `TestVendorsCannotAttachEachOthersUploads`, `TestEveryTransitionIsAllowedOrRefused` and the per-feature "refused" tests in `services/api/cmd/api`, plus the `security` browser walkthrough (13 steps) |
| Dynamic scan with a tool (OWASP ZAP or similar) | **Not done.** Needs a deployed test environment. Command: `docker run -t zaproxy/zap-stable zap-api-scan.py -t https://<staging-api>/openapi.yaml -f openapi` |
| Penetration test by a third party | **Not done.** Recommended before public launch. |
| Cloud configuration review (bucket policies, network, IAM, encryption at rest) | **Not possible.** No cloud account exists yet. |
| Payment flow review (tampering, webhook replay) | **Not applicable.** Online payment is not built. The requirements are in the handoff, section 8, and must be reviewed when it is. |

## Findings

### S1. High. Open redirect on both sign-in screens. Fixed.

`apps/web/src/lib/safe-next.ts` resolved the `next` parameter as a browser
would and checked it stayed on this site, then returned the resolved path.
Removing dot segments can leave a path beginning with two slashes:
`/login?next=/.//evil.example` resolved to the path `//evil.example`, which
the router then treats as another host. A crafted link to the real sign-in
page sent someone who had just entered their code to a site of the
attacker's choosing.

*Fix:* the answer is resolved once more and must still be on this site.
*Evidence:* five inputs in `safe-next.test.ts`; the test fails on the old
code with `'//evil.example' !== '/'`.

### S2. Medium. Photograph submissions could be repeated to burn the server. Fixed.

`POST /v1/orders/{id}/review` and `/issue` fetch, decode and re-encode the
named photographs before the transaction that makes a submission count. A
request naming two real photographs and one missing key does all that work
and is refused, and may be sent again: the 30-an-hour limit is on asking for
upload addresses, not on submitting. Only two decodes run at once, so a few
accounts can keep honest reviews waiting; each waiting request holds its
photograph in memory. `internal/orders/photos.go:189-270`.

*Fix:* one person may send twenty submissions with photographs an hour, for
reviews and reports together, counted before anything is read and whether or
not they succeed. A limiter that cannot be asked refuses. Every request also
has ten seconds at most now. *Evidence:*
`TestPhotographSubmissionsAreLimitedWhetherOrNotTheySucceed`: twenty refused
submissions, the twenty-first answered 429 with `Retry-After`.

*Still worth doing:* check that every named key exists before reading any,
so that even the allowed twenty cost nothing when they are bound to fail.

### S3. Medium. A stranger can spend someone's sign-in allowance. Owner.

Codes are limited to 5 an hour and 10 a day per phone number, whoever asks.
Anyone can request ten codes for a number and lock its owner out of signing
in for a day (people already signed in are not affected), and the owner
receives ten texts. One address can do this to about 48 numbers a day. The
limits are the handoff's. `internal/auth/service.go:22-31`.

*Options:* a signed device cookie after a successful sign-in, counted
separately from strangers' requests; a challenge after a few requests from
one address; a way for the admin to sign in that does not depend on the
budget. A decision for the owner because each changes the sign-in screen.

### S4. Medium. Production accepted plain-text connections to Postgres and Redis. Fixed.

Nothing checked the two connection strings, and pgx's default is to try TLS
and fall back to plain text without a word. Phone numbers, addresses and
session hashes cross both connections.

*Fix:* production refuses to start unless `DATABASE_URL` and
`DATABASE_READ_URL` say `sslmode=require` or stricter and `REDIS_URL` is
`rediss://`. *Evidence:* `TestValidateServe`, five new cases.

### Low

| # | Finding | Status |
|---|---|---|
| S5 | **Suspending an account stopped sign-in and nothing else.** The worker went on placing a suspended customer's regular orders. | **Fixed** (PR 42): suspended accounts are left out of the worker's list. Test: `TestASuspendedCustomersRegularOrderIsNotPlaced`. Still open: there is no admin action to suspend a user; it is a database update, and it does not revoke sessions or push subscriptions. |
| S6 | **The signing secret CI uses would have been accepted in production.** It is as public as the Makefile's. | **Fixed** (PR 43): both are refused. |
| S7 | **Approving a shop is not tied to its documents.** A shop can be approved with none, and can replace a document between the admin opening it and approving. `reviewed_by` and `reviewed_at` exist and are never written. | **Open.** Approve in a transaction that names the documents seen. |
| S8 | **A shop keeps the phone number and exact address of every customer who ever ordered**, including orders it declined, indefinitely. `GET /v1/vendor/orders` | **Open.** Withhold phone and street until the order is accepted; blank them some days after it ends. Touches the shop's screens, so the owner should agree. |
| S9 | **The key of an attached shop document is checked by prefix only.** No exploit found; photographs are checked by a strict pattern and documents should be too. `internal/vendors/documents.go:157` | **Open.** |
| S10 | **`MAACH_ENV=development` on a public host** accepts the public secret and turns off Secure cookies. Nothing can stop an operator choosing it; production cannot be started by accident without a value, which is the guard that exists. | **Accepted.** |
| S11 | **Admin has no second factor.** One phone number approves shops and cancels orders. Recorded on 2026-12-21. | **Owner.** |

## What was checked and found correct

Each line was traced in the code; the place is given so it can be checked
again.

**Sign-in and sessions**

- Access tokens: HS256 only, issuer checked, expiry required, the role taken
  from the database and never from the request. `internal/auth/token.go:81`
- Sign-in codes: six digits, stored as an HMAC under a per-request
  challenge, three guesses counted atomically in Redis, compared in constant
  time, single use, never logged. `internal/auth/otp.go:124`
- The code limiter fails closed. With Redis away a code request is refused
  (503), not waved through. Confirmed by the failure test.
- Refresh tokens rotate with one winner; reuse of a rotated token revokes
  every session of the account. `queries/sessions.sql:9`
- The refresh cookie is HttpOnly, `SameSite=Strict`, scoped to `/v1/auth`,
  Secure in production. The access token lives in the page's memory only.
- A role is chosen at sign-in only between customer and shop. Admin comes
  from the command line (`api grant-admin`); no HTTP path writes it.

**Authorization**

- Every group of routes has its own authentication and role check
  (`cmd/api/router.go`); a shop's routes load its own shop and nothing else;
  everything beyond registering needs approval.
- An order is only ever read or moved by its customer, its shop or an admin,
  checked on the locked row; someone else's order answers "not found".
  `internal/orders/machine.go:68`
- Every query for addresses, saved items, notifications, listings and
  regular orders carries the owner in its `WHERE`.
- The live order stream is authorized before a byte is sent, takes the token
  from the header only, and is capped at five per user and ten minutes.

**Input and output**

- Request bodies: JSON content type required (which is what stops a
  cross-site form post), 1 MiB limit, unknown fields refused (no mass
  assignment). `internal/platform/httpx/request.go:62`
- No SQL is built by hand; sqlc generates every statement. `LIKE` patterns
  are escaped.
- Prices never come from the client.
- Errors carry a request id and nothing internal. The access log records the
  route pattern, never the URL, so no phone number or coordinate reaches it;
  the new metrics are labelled the same way (tested).
- Client address for rate limits is the right-most trusted hop of
  `X-Forwarded-For`, ignored entirely unless `TRUSTED_PROXY_HOPS` says there
  is a proxy; IPv6 is counted per /64.

**Files and outbound requests**

- Presigned uploads sign the content type and length. Photographs are
  re-encoded on the server (which strips location data) and their keys are
  scoped to the order. Shop documents are locked after approval; the shop
  gets no download link; an admin's link lasts five minutes and each view is
  logged.
- Push endpoints: https only, a list of allowed hosts, no redirects followed,
  never logged. This is the only place the server makes a request to an
  address a user supplied.

**Browser**

- Content policy with a per-request nonce and `strict-dynamic`; no
  third-party scripts; one `dangerouslySetInnerHTML`, a constant.
- The service worker caches one offline page and nothing personal.
- Signing out clears the cart, the saved place and the push subscription,
  and is confirmed by the server before the screen says so.

**Build**

- CI: read-only token, every action pinned to a commit, no secrets in the
  workflow. No credential in any tracked file.

## Before production

1. The owner's decisions on S3 and S11.
2. S7 and S8, which are about what an admin approves and what a shop keeps.
3. A dynamic scan and a third-party test against the staging environment.
4. The cloud review: private buckets with encryption, least-privilege roles
   for the API and the worker, the metrics port not reachable from outside,
   secrets from a secret store with a rotation procedure for `AUTH_SECRET`
   (rotating it signs everyone out; that is the procedure, and it should be
   written down before it is needed).
5. The payment review, when there is payment.
