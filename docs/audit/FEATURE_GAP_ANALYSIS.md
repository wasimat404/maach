# Feature gap analysis

What a fresh-fish delivery business needs that this platform does not do
yet, ranked by what it is worth against what it costs. Nothing here was
built by the audit: the rule was to fix what is wrong before adding what is
missing.

Cost is in weeks of one engineer who knows the code. Value is a judgement,
stated so it can be disagreed with.

## What exists

So the gaps are read against the right baseline:

- **Selling by weight**: price per kilogram, minimum order and step in
  grams, stock in grams, money in paise.
- **Cuts**: each listing offers its own cuts with a surcharge, and the shop
  says what each cut leaves of the weight paid for and how many pieces it
  makes. The customer sees it before paying and the order keeps it.
- **Freshness, as the shop states it**: when a listing was last stocked
  ("fresh today"), when it was first listed ("new"), a grade and tags.
- **Deals** until a time, **search** in Bengali, Hindi and English across
  151 real spellings, **saved** fish and shops, **reviews** with
  photographs, **problem reports** with photographs within a day of
  delivery, **regular orders** on chosen weekdays with a price limit,
  **receipts**, **web push**, **three languages**.
- **Delivery area** as a circle around each shop, opening hours, a holiday
  switch, and each shop's usual delivery time measured from its own orders.
- **The shop's app** and **the admin's screens**.

## Gaps, ranked

### 1. Must have before taking money or scaling

| # | Gap | Why it matters | Cost |
|---|---|---|---|
| G1 | **Online payment and refunds** (Razorpay): pay on order, webhook with signature check and deduplication, refund on decline, cancel or a reported problem, daily reconciliation. | Cash only caps order value and leaves the shop carrying the risk of a customer who is not home. A "refund" for a spoiled order today is the shop handing cash back, with no record. | 3 to 4. Needs test keys. |
| G2 | **Settling with shops.** With cash on delivery the shop holds the money and owes the platform its commission; nothing records or collects it. With online payment the platform holds the money and owes the shop. | The business model. | 2, after the owner decides how. |
| G3 | **An order's weight is whatever the customer asked for.** A fish is not 1,000 g. There is no way for the shop to record what it actually weighed and adjust the bill, in either direction. | The most common dispute in this trade. Licious and FreshToHome both bill on final weight within a stated tolerance. | 2. Needs G1 for the adjustment to mean anything online; with cash it is a number on the receipt. |
| G4 | ~~The shop's stock edit can overwrite orders placed meanwhile~~ (`ARCHITECTURE_AUDIT.md`, A16). | **Done during the audit**, because it was a correctness defect and not a feature. | |
| G5 | **Nothing closes an order the shop forgot to mark delivered** (A17). After three, the customer cannot order. | A support call per occurrence, and a customer who cannot buy. | 0.5 to 1, after the owner picks: the customer confirms, or it closes itself after a day. |

### 2. Should have soon after launch

| # | Gap | Why it matters | Cost |
|---|---|---|---|
| G6 | **Delivery slots and cutoffs.** Orders are "now", within the shop's hours. No "tomorrow 7 to 9", no last-order time for a slot, no cap on orders per slot. | Fish is bought for a meal. Morning delivery ordered the night before is the habit the regular-order feature already points at. Slot capacity is also what protects a small shop from a rush. | 3 |
| G7 | **Riders.** Delivery is the shop's own affair: no rider account, no assignment, no location, no proof of delivery. "Out for delivery" is a button. | Live tracking is what the customer expects from any delivery app; a delivered photograph or code settles "I never got it". | 4 to 6 for own riders; less to integrate a partner, which the owner would choose. |
| G8 | **Substitutions.** If the rohu ran out after the order was accepted, the shop can only decline the whole order. | Half-filled baskets are the norm in fresh food. Needs the customer's consent per order ("replace with katla, same price or less", or "leave it out"). | 2 |
| G9 | **Partial fulfilment and line-level problems.** A problem report is about the whole order, and its resolution is a note; nothing records "refund 300 g of prawns". | Needed for G1's refunds to be exact. | 1.5, with G1 |
| G10 | **Admin alerts.** No one is told about: an order nearing its ten-minute timeout, a shop that has declined several in a row, a delivery far past the shop's usual time, a listing sold out for days, a spike in problem reports for one shop. | These are how an operations team finds trouble before customers do. All of it is derivable from data that exists. | 1.5, with the alerting of `RELIABILITY_RUNBOOK.md` |
| G11 | **Suspending a user from the admin screens** (today: a database update that does not end their sessions). | Abuse handling. | 0.5 |
| G12 | **Customer support.** A problem report is the only channel. No contact for an order in progress, no conversation, no escalation. | "Where is my order" has no answer but the shop's phone number. | 1 for a contact path; more for chat. |

### 3. The cold chain and provenance

The request asks for these specifically. They are grouped because they share
one fact: **the platform does not hold stock, shops do.** A neighbourhood
stall has no batch numbers and no data logger. What can be built honestly is
what a stall can actually report.

| # | Gap | What is realistic | Cost |
|---|---|---|---|
| G13 | **Batch or lot tracking.** One stock figure per listing; nothing says which morning's catch an order came from. | A "catch" per restock (when, how much, from where), with orders drawing from the oldest. It gives real freshness timestamps and a recall list. Worth it only if shops will enter it. | 2 to 3 |
| G14 | **Shelf life and expiry.** "Fresh today" is a label that fades at midnight; stock from yesterday stays on sale at full price with no warning. | With G13: stock older than a set age per fish is flagged to the shop and hidden unless re-confirmed. Without G13: a daily "is this still good?" prompt that zeroes unconfirmed stock. | 1 without G13 |
| G15 | **Storage and temperature.** Nothing is recorded. | For a platform of stalls, a declared storage method per listing (on ice, live, chilled, frozen). Temperature logging needs hardware and applies to a dark-store model, not this one. | 0.5 for the declaration |
| G16 | **Provenance.** A fish has a category and a habitat; a listing has free-text tags. | A source per catch (which market, river or farm), shown to the customer. Unverifiable, so it must be presented as the shop's statement. | 1 with G13 |
| G17 | **Spoilage returns.** Reported with photographs within a day; the admin writes a resolution. No return, no stock write-off, no link to money. | With G1 and G9: resolution as an amount refunded, and a write-off against the catch. | With G9 |

### 4. Customer experience

From the front-end review; measured where a number is given.

| # | Gap | Evidence | Cost |
|---|---|---|---|
| G18 | **First screen needs 220 kB of script before it shows fish.** Home, explore and the shop page are fetched by the browser after the app starts. | First-load script, gzip: home 222 kB, shop 221 kB, cart 208 kB (framework baseline 101 kB). Server HTML for home is a wordmark and a skeleton. | 2: render the first screen on the server from a place kept in a cookie. |
| G19 | **All three languages ship to everyone**: 48 kB gzip of every page's script, including the shop's words for customers. | Measured chunk. | 1 |
| G20 | **Every tap on a tab or filter waits for the server** before anything changes, because every page renders per request and there are no loading states. | Code. | 1 |
| G21 | **Contrast.** Muted text on white is 2.2:1 and is used for real content (the shop's name on every tile); success, warning and danger pairs are 3.1 to 3.8:1. WCAG AA asks 4.5:1. | Computed from `packages/design-tokens/tokens.json`. | A design decision first: the palette is the client's approved one. |
| G22 | **Touch targets** of 36 px (hearts, quick-add, cut chips) and 20 to 28 px ("Remove", "See all", "Resend"). | Code. | 0.5 |
| G23 | **Web vitals are not measured anywhere.** | None collected. | 0.5 to report them; then real devices. |
| G24 | **A native app.** | The web app installs and takes push. Not needed to launch. | Large |

## Deliberately not recommended now

- **Coupons, wallets, referrals, loyalty.** Each is a way to lose money to a
  bug, and none matters before G1.
- **Microservices, a message broker, a search engine.** The measurements say
  one Go service is not the limit; the database connection budget is.
- **Temperature telemetry** (G15), until the business holds stock itself.

## Suggested order

G5 now (small, and it is correctness). Then G1 with G9 and G2,
because everything about refunds, weight adjustment and spoilage waits on
money moving. Then G3, G6 and G8, which are what make the product fit how
fish is actually bought. G7 is its own project and the owner's call on
build or partner. G18 to G22 can run alongside by whoever owns the front
end.
