// k6: a city using the app. The main load test.
//
// Every virtual user is one person with the app open: they look at what is
// near them, read a shop's page, search, sometimes buy, sometimes follow an
// order, and they stop to read between every step. Shop owners are there too,
// polling for orders and moving each one along to the door, which is what
// frees a customer to order again.
//
// So a number of virtual users here is a number of concurrent sessions, not a
// request rate. The request rate follows from how long people think for:
//
//   THINK_MIN=3 THINK_MAX=13   a request every 8 s per session (docs/PLAN.md)
//   THINK_MIN=1 THINK_MAX=7    every 4 s: everyone in a hurry
//   THINK_MIN=10 THINK_MAX=30  every 20 s: the app open in a pocket
//
// Shapes (SHAPE=...):
//
//   steady   ramp to SESSIONS over RAMP, hold for HOLD                (default)
//   spike    a fifth of SESSIONS, then all of them within ten seconds,
//            then back to a fifth: does it recover, and how fast
//
//   FIXTURE=/tmp/fixture.json SESSIONS=50 HOLD=1m k6 run load/journeys.js      smoke
//   FIXTURE=... SESSIONS=1000 RAMP=1m HOLD=5m k6 run load/journeys.js          baseline
//   FIXTURE=... SESSIONS=5000 RAMP=3m HOLD=10m k6 run load/journeys.js         an ordinary evening
//   FIXTURE=... SESSIONS=5000 SHAPE=spike k6 run load/journeys.js              a notification goes out
//   FIXTURE=... SESSIONS=2000 RAMP=5m HOLD=6h k6 run load/journeys.js          soak
//
// The thresholds are the launch criteria: reads under 500 ms and writes under
// one second at the 95th percentile, everything under two at the 99th, and
// fewer than one request in a thousand failing on the server's side.
//
// Run it against a scratch database (it places real orders) and an API
// started with TRUSTED_PROXY_HOPS=1; see load/README.md.
import http from "k6/http";
import { check, sleep } from "k6";
import exec from "k6/execution";
import { Counter } from "k6/metrics";

import { API, SEARCHES, around, asAccount, asAnyone, between, cartFor, customers, expect, newKey, orderOf, perEndpoint, pick, shops, think } from "./lib/city.js";

const SESSIONS = Number(__ENV.SESSIONS || 50);
const RAMP = __ENV.RAMP || "30s";
const HOLD = __ENV.HOLD || "1m";
// How many shop owners have their app open. Every shop by default: an order
// placed with a shop nobody is minding stays "placed" for ever.
const SHOPKEEPERS = Number(__ENV.SHOPKEEPERS || shops.length);
// How often a shop's app asks for its orders, in seconds.
const SHOP_POLL = Number(__ENV.SHOP_POLL || 10);

const placed = new Counter("orders_placed");
const refusedForLimit = new Counter("orders_refused_account_limit");
const refusedForCart = new Counter("orders_refused_cart");
const delivered = new Counter("orders_delivered");

function customerStages() {
  if ((__ENV.SHAPE || "steady") === "spike") {
    const few = Math.max(1, Math.floor(SESSIONS / 5));
    return [
      { duration: "30s", target: few },
      { duration: "2m", target: few },
      { duration: "10s", target: SESSIONS },
      { duration: __ENV.HOLD || "3m", target: SESSIONS },
      { duration: "10s", target: few },
      { duration: "3m", target: few },
    ];
  }
  return [
    { duration: RAMP, target: SESSIONS },
    { duration: HOLD, target: SESSIONS },
  ];
}

function seconds(duration) {
  const units = { s: 1, m: 60, h: 3600 };
  let total = 0;
  for (const [, n, unit] of duration.matchAll(/(\d+)([smh])/g)) {
    total += Number(n) * units[unit];
  }
  return total;
}

const stages = customerStages();
const wholeRun = stages.reduce((sum, s) => sum + seconds(s.duration), 0);

export const options = {
  scenarios: {
    customers: { executor: "ramping-vus", exec: "customer", startVUs: 0, stages, gracefulRampDown: "20s", gracefulStop: "20s" },
    shopkeepers: { executor: "constant-vus", exec: "shopkeeper", vus: SHOPKEEPERS, duration: `${wholeRun}s`, gracefulStop: "20s" },
  },
  thresholds: Object.assign(
    {
      "http_req_duration{kind:read}": ["p(95)<500", "p(99)<2000"],
      "http_req_duration{kind:write}": ["p(95)<1000", "p(99)<2000"],
      http_req_failed: ["rate<0.001"],
      unexpected_answers: ["count==0"],
      throttled: ["rate<0.001"],
      checks: ["rate>0.999"],
    },
    perEndpoint(
      [
        "GET /v1/vendors",
        "GET /v1/vendors/{slug}",
        "GET /v1/vendors/{slug}/reviews",
        "GET /v1/search",
        "POST /v1/cart/price",
        "GET /v1/orders",
        "GET /v1/orders/{id}",
        "GET /v1/me/addresses",
        "GET /v1/me/notifications",
        "GET /v1/me/saved",
        "GET /v1/vendor/orders",
      ],
      ["POST /v1/orders", "POST /v1/vendor/orders/{id}/accept", "POST /v1/vendor/orders/{id}/delivered"],
    ),
  ),
  summaryTrendStats: ["avg", "min", "med", "p(90)", "p(95)", "p(99)", "max"],
};

// --- what a customer does ----------------------------------------------------

function lookNearby(me, vu) {
  const at = around(me);
  const res = http.get(`${API}/v1/vendors?lat=${at.lat}&lng=${at.lng}`, asAnyone(vu, "GET /v1/vendors", "read"));
  expect(res, 200);
  // Only the slugs are taken out of the answer. Turning every list into
  // objects would make the generator the busiest process in the test.
  const slugs = res.status === 200 ? res.json("items.#.slug") : [];
  check(res, { "nearby lists shops": () => slugs.length > 0 });
  return slugs;
}

function readShop(slug, vu) {
  const res = http.get(`${API}/v1/vendors/${slug}`, asAnyone(vu, "GET /v1/vendors/{slug}", "read"));
  expect(res, 200);
  check(res, { "shop page has its listings": (r) => r.status === 200 && r.json("items.#") > 0 });
}

function browse(me, vu) {
  const near = lookNearby(me, vu);
  if (near.length === 0) {
    return;
  }
  think();
  const slug = pick(near);
  readShop(slug, vu);
  if (Math.random() < 0.3) {
    think();
    expect(http.get(`${API}/v1/vendors/${slug}/reviews`, asAnyone(vu, "GET /v1/vendors/{slug}/reviews", "read")), 200);
  }
  if (Math.random() < 0.4) {
    think();
    readShop(pick(near), vu);
  }
}

function search(me, vu) {
  const at = around(me);
  const q = encodeURIComponent(pick(SEARCHES));
  const res = http.get(`${API}/v1/search?q=${q}&lat=${at.lat}&lng=${at.lng}`, asAnyone(vu, "GET /v1/search", "read"));
  expect(res, 200);
  const found = res.status === 200 ? res.json("items.#.shop.slug") : [];
  if (found.length > 0) {
    think();
    readShop(pick(found), vu);
  }
}

function buy(me, vu) {
  const shop = shops[me.shop];
  readShop(shop.slug, vu);
  think();

  const cart = cartFor(shop, me.address_id);
  const priced = http.post(`${API}/v1/cart/price`, JSON.stringify(cart), asAccount(me.token, vu, "POST /v1/cart/price", "read"));
  // 422 is the cart no longer being buyable as it stands, which the app shows.
  expect(priced, 200, 422);
  think();

  const res = http.post(`${API}/v1/orders`, orderOf(cart), {
    headers: Object.assign({ "Idempotency-Key": newKey(vu, exec.vu.iterationInScenario) }, asAccount(me.token, vu).headers),
    tags: { name: "POST /v1/orders", kind: "write" },
  });
  expect(res, 201, 409, 422, 429);
  if (res.status === 201) {
    placed.add(1);
    check(res, { "a placed order says so": (r) => r.json("status") === "placed" });
    sleep(between(1, 3));
    expect(http.get(`${API}/v1/orders/${res.json("id")}`, asAccount(me.token, vu, "GET /v1/orders/{id}", "read")), 200);
  } else if (res.status === 422) {
    refusedForCart.add(1);
  } else {
    // Three orders under way, or ten placed in ten minutes: the account's own limits.
    refusedForLimit.add(1);
  }
}

function follow(me, vu) {
  const res = http.get(`${API}/v1/orders?limit=10`, asAccount(me.token, vu, "GET /v1/orders", "read"));
  expect(res, 200);
  const mine = res.status === 200 ? res.json("items.#.id") : [];
  if (mine.length > 0) {
    think();
    expect(http.get(`${API}/v1/orders/${mine[0]}`, asAccount(me.token, vu, "GET /v1/orders/{id}", "read")), 200);
  }
}

function account(me, vu) {
  expect(http.get(`${API}/v1/me/addresses`, asAccount(me.token, vu, "GET /v1/me/addresses", "read")), 200);
  think();
  expect(http.get(`${API}/v1/me/notifications`, asAccount(me.token, vu, "GET /v1/me/notifications", "read")), 200);
  if (Math.random() < 0.5) {
    think();
    expect(http.get(`${API}/v1/me/saved`, asAccount(me.token, vu, "GET /v1/me/saved", "read")), 200);
  }
}

// One visit: mostly looking, sometimes buying. The shares are a judgement
// about a grocery app at dinner time, not a measurement; they are here to be
// changed when there is real traffic to copy.
export function customer() {
  const vu = exec.vu.idInTest;
  const me = customers[(vu - 1) % customers.length];
  const roll = Math.random();
  if (roll < 0.55) {
    browse(me, vu);
  } else if (roll < 0.75) {
    search(me, vu);
  } else if (roll < 0.85) {
    buy(me, vu);
  } else if (roll < 0.95) {
    follow(me, vu);
  } else {
    account(me, vu);
  }
  think();
}

// --- what a shop does --------------------------------------------------------

const NEXT_STEP = {
  placed: "accept",
  accepted: "preparing",
  preparing: "ready",
  ready_for_pickup: "out-for-delivery",
  out_for_delivery: "delivered",
};

// A shop's app asks for its orders every few seconds and the shopkeeper moves
// each one a step: accepted, being cut, packed, on its way, at the door. One
// order in twenty is turned down, which puts its fish back on the slab.
export function shopkeeper() {
  const vu = exec.vu.idInTest;
  const shop = shops[(exec.vu.idInInstance - 1) % shops.length];
  const as = (name, kind) => asAccount(shop.owner_token, vu, name, kind);
  // Shops do not open their apps in the same second. Without this every one
  // of them would ask at once, every ten seconds, for the whole run.
  if (exec.vu.iterationInScenario === 0) {
    sleep(between(0, SHOP_POLL));
  }

  const res = http.get(`${API}/v1/vendor/orders?limit=50`, as("GET /v1/vendor/orders", "read"));
  expect(res, 200);
  const ids = res.status === 200 ? res.json("items.#.id") : [];
  const statuses = res.status === 200 ? res.json("items.#.status") : [];
  for (let i = 0; i < ids.length; i++) {
    const order = { id: ids[i], status: statuses[i] };
    const step = NEXT_STEP[order.status];
    if (!step) {
      continue;
    }
    if (order.status === "placed" && Math.random() < 0.05) {
      const declined = http.post(`${API}/v1/vendor/orders/${order.id}/decline`, JSON.stringify({ reason: "Sold out at the stall" }), as("POST /v1/vendor/orders/{id}/decline", "write"));
      expect(declined, 200, 409);
      continue;
    }
    const moved = http.post(`${API}/v1/vendor/orders/${order.id}/${step}`, null, as(`POST /v1/vendor/orders/{id}/${step}`, "write"));
    // 409: the customer cancelled it in the meantime.
    expect(moved, 200, 409);
    if (step === "delivered" && moved.status === 200) {
      delivered.add(1);
    }
  }
  sleep(SHOP_POLL * between(0.9, 1.1));
}
