# End-to-end tests

Playwright drives the running app in Chromium, the way its three kinds of
user meet it: a customer on a phone, a shop's owner on a phone, an admin at a
desk. Nothing is mocked. The API, the worker, Postgres, Redis, the bucket and
the mail catcher are the real ones, and the web app is a production build.

There are three projects:

| Project | What it is |
| --- | --- |
| `walkthroughs` | Nineteen journeys through the app, one spec each. They began as scripts run by hand before each release. |
| `a11y` | axe scans of the main screens of the three roles. |
| `low-end` | The core customer journey on a slowed processor and a slow network, with its timings written down. |

## Running it

The suite needs the whole stack up, and a production build of the web app
(a development build has no content policy to speak of and compiles pages as
they are asked for, which the checks of speed and of the policy would both
trip over).

```sh
make dev                                   # Postgres, Redis, LocalStack, the mail catcher; migrate, seed; the API on :8080
make worker                                # in another terminal: regular orders are placed by the worker
pnpm --filter @maach/web build && pnpm --filter @maach/web start   # in a third: the web app on :3000

pnpm --filter @maach/e2e exec playwright install chromium          # once
make e2e
```

`E2E_ARGS` is passed to Playwright:

```sh
make e2e E2E_ARGS="walkthroughs/orders.spec.ts"    # one spec
make e2e E2E_ARGS="--project=a11y"                 # one project
make e2e E2E_ARGS="--ui"                           # Playwright's own runner, to watch and step
```

A run takes about a quarter of an hour. The report is in
`e2e/playwright-report/` (`pnpm --filter @maach/e2e exec playwright show-report`),
and a failed test leaves a trace in `e2e/test-results/`.

### Where it looks for the stack

| Variable | Default | What it is |
| --- | --- | --- |
| `E2E_WEB_URL` | `http://localhost:3000` | The web app. |
| `E2E_API_URL` | `http://localhost:8080` | The API, at the address the web app was built to call. |
| `E2E_MAIL_URL` | `http://localhost:8025` | The mail catcher's HTTP API (Mailpit), where sign-in codes arrive. |
| `E2E_DATABASE_URL` | `postgres://maach:maach@localhost:5432/maach?sslmode=disable` | The API's database. Fixtures and clean-up write to it. |
| `E2E_REDIS_URL` | `redis://localhost:6379/0` | The API's Redis. Only the counters that ration sign-in codes are cleared. |
| `E2E_S3_URL` | `http://localhost:4566` | Where the browser uploads photographs and documents (LocalStack). |
| `S3_MEDIA_BUCKET`, `S3_KYC_BUCKET` | `maach-media-dev`, `maach-kyc-dev` | The buckets, by the names the API is given. |
| `E2E_ADMIN_PHONE`, `E2E_OWNER_PHONE` | `+919000000001`, `+919000000002` | The admin and the first demo shop's owner, as `make seed` makes them. |

`make e2e` fills the first five in from the Makefile's own settings.

## What each spec covers

### Walkthroughs

| Spec | What it covers |
| --- | --- |
| `customer.spec.ts` | Choosing where to deliver, the list of shops, a shop's page, search and Explore's filters, the address book. |
| `orders.spec.ts` | Cart to door: pricing, stock limits, placing an order, following the shop's steps live, cancelling, a decline, order history, the admin's view. |
| `security.spec.ts` | Sign-in links that try to leave the site, what sign-out leaves behind, the content policy, framing, cross-site requests to the API. |
| `saved.spec.ts` | Hearts on fish and shops, saving while signed out, the Saved screen, a save that fails. |
| `deals.spec.ts` | Today's deals, "just in today" and "new in the market" on the home screen, Explore and a shop's page; a newly listed fish. |
| `languages.spec.ts` | Every customer screen in Bengali and in Hindi with no English left on it; the choice is remembered; voice search listens in the language. |
| `reviews.spec.ts` | Rating a delivered order, photographs made small and uploaded, the review on the shop's page, an admin taking it down and putting it back. |
| `voice.spec.ts` | Voice search on Explore against a stand-in recogniser: hearing, searching, stopping, and each way it can fail. |
| `smooth.spec.ts` | Screens seen before come back at once and survive a failed refresh; the offline page; the manifest and install prompt; picture formats. |
| `buyagain.spec.ts` | "Buy again", the stepper on a tile, and the cart's nudges towards the shop's minimum and free delivery. |
| `resilience.spec.ts` | An order whose answer is lost is sent again and made once; the order page moves with its live stream blocked; when cancelling stops being possible. |
| `aftercut.spec.ts` | What a cut leaves, in weight and pieces, on the shop's page, in the cart and on the order, after the shop changes it too. |
| `issues.spec.ts` | Reporting a problem with a delivered order, with a photograph; the day's limit; an admin's answer reaching the customer. |
| `delivery.spec.ts` | A shop's usual delivery time, worked out from five deliveries and shown on its page, the cart, an order and the list of shops. |
| `connection.spec.ts` | Losing the connection: the notice, what still works, the offline page, and recovering without a press. |
| `regular.spec.ts` | Regular orders: setting one up, pausing and changing it, the worker placing it, a day skipped for costing too much, ending it. |
| `receipt.spec.ts` | An order's receipt: its lines and totals, printing, Bengali, and no receipt for somebody else's order. |
| `store.spec.ts` | The shop's own app: listings added, changed and removed; orders taken to the door and declined; holiday, delivery terms and hours. |
| `register.spec.ts` | A shop registering itself: the form, documents, waiting, approval, and being turned down and sending again. |

### Accessibility

`a11y/screens.spec.ts` scans eleven screens with axe and fails on a
violation axe grades serious or critical:

- a customer's home, Explore, a shop's page, the cart and an order;
- a shop's home, its orders, one order and its products;
- an admin's shops and orders.

One rule is switched off, `color-contrast`, in `support/axe.ts`. The approved
palette does not meet WCAG AA
([G21 of the feature gap analysis](../docs/audit/FEATURE_GAP_ANALYSIS.md)) and
is being settled separately; when it is, empty `RULES_NOT_CHECKED_YET` and
the scans check contrast as well.

A screen with any other serious violation is marked `test.fixme`, with the
violation named beside it, until the screen is fixed. Searching the spec for
`fixme` lists what is outstanding. There is one: the shop's home, whose bell
is labelled in a way that hides its unread count from a screen reader.

### The slow phone

`low-end/journey.spec.ts` opens the home screen, searches for a fish, opens a
shop, adds to the cart, signs in, places a cash order and reads it on the
order screen, in a 360 by 640 viewport with the processor slowed four times
and the network held to slow 3G (400 kbit/s each way, 400 ms of latency).
The service worker is blocked for this project: it fetches for itself,
outside what the page is throttled to.

It passes if the journey can be completed and nothing errors. It also writes
`e2e/results/low-end-timings.json`:

| Timing | From | To |
| --- | --- | --- |
| `open_home_to_first_fish_tile_ms` | opening the home screen on a first visit | the first fish tile showing, the tap that chooses an area included |
| `open_home_to_area_chosen_ms` | the same | the area being tapped |
| `area_chosen_to_first_fish_tile_ms` | the tap | the first fish tile showing |
| `search_typed_to_results_ms` | typing the fish's name | its results showing |
| `place_order_to_order_screen_ms` | tapping "Place order" | the order's own screen opening |
| `place_order_to_confirmation_ms` | the same | "Waiting for the shop" showing on it |

There are no budgets: the numbers are there to be read. CI puts them in the
job's summary and keeps the file as an artifact.

## What a test can count on, and what it leaves

`support/fixtures.ts` gives every test two things.

**The same morning at the demo shops.** Before each test, `support/demo.ts`
puts the two demo shops that deliver to Gariahat into the state the specs
were written against, in the database: open all day, today's deals running
until closing time, this morning's catch stocked today, no listing new, and
stock, delivery terms and cuts as the seed made them. That is what makes the
suite pass at any hour and on a database seeded a minute or a month ago.
Nothing in the API or the web app knows it is being tested.

The API keeps its answers about shops for up to thirty seconds, partly in
its own memory, so after the database has been changed the fixture waits
until the API's answers agree with it before the test begins. This is the
pause a report shows as "the API shows the demo shops as the database has
them"; it is usually nothing and at most half a minute.

A run starts by recording how the two shops stood (`e2e/.run/demo-shops.json`)
and ends by putting them back exactly. If a run is killed, the next one
finds the record and restores from it when it finishes.

**People of its own.** `newPerson()` hands out a phone number beginning
`+9198123` that no account has. When the test ends, pass or fail,
`support/accounts.ts` removes whoever signed in with it and everything they
made: orders with their events, reviews, problem reports and photographs,
the notices the shop was sent about them, regular orders, addresses, saved
fish and shops, and any shop they registered with its documents. The two
specs that list a fish at the demo shop (`deals`, `store`) take it off again
themselves. The seeded admin and owner stay, but the sessions the run signed
them in with are removed when it ends. A run ends by saying so if any
`+9198123` account is left.

Sign-in codes are read from the mail catcher by the number they were sent
to. The API allows a number five codes an hour and an address twenty, which
one machine running the whole suite would exceed, so the counters
(`rl:otp:*` in Redis) are cleared before each test. Nothing else in Redis is
touched.

Two things about time are worth knowing:

- An open day cannot run past midnight, so "open all day" is 00:00 to 23:59
  and the shops are shut for the last minute of the day in India. A test
  that could still be running then waits for midnight before it starts.
- The browser is set to India's time zone, as the customers' are.

## One at a time

Every spec uses the same demo shop, its one owner and the one admin, and
several change its stock, prices and hours, so the suite runs with a single
worker. CI goes faster by splitting the specs between jobs, each with a
whole stack to itself.

## Adding a spec

- Take `test` and `expect` from `support/fixtures.ts`, not from Playwright.
- Make people with `newPerson()`; do not write a phone number down.
- Wait for the thing you are about to assert on. If the wait is for the
  API's cache, say so and allow it its half minute (`toPass` or
  `expect.poll` with a timeout), as `delivery.spec.ts` does.
- If the spec changes a shop in a way `demoDay` does not put back, teach
  `demoDay` to.
