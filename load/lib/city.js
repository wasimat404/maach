// What the load tests share: the made-up city from `api seed-load`, and the
// small things every simulated person does the same way.
//
// The fixture file holds access tokens for the API under test, so it is made
// fresh for each environment and is never committed:
//
//   api seed-load -shops 300 -customers 20000 -out /tmp/fixture.json
//   FIXTURE=/tmp/fixture.json k6 run load/journeys.js
import http from "k6/http";
import { sleep } from "k6";
import { SharedArray } from "k6/data";
import { Counter, Rate } from "k6/metrics";

export const API = __ENV.API_URL || "http://localhost:8080";

if (!__ENV.FIXTURE) {
  throw new Error("FIXTURE must name the file written by `api seed-load -out FILE`");
}

// SharedArray keeps one copy of the fixture for every virtual user. Without
// it ten thousand of them would each hold their own.
export const customers = new SharedArray("customers", () => JSON.parse(open(__ENV.FIXTURE)).customers);
export const shops = new SharedArray("shops", () => JSON.parse(open(__ENV.FIXTURE)).shops);

// Anything under 500 is an answer the API meant to give: "sold out", "you
// have three orders under way already" and "slow down" are all correct. So
// http_req_failed counts what it should, the 5xx and the requests that got no
// answer at all, and the acceptance target (under 0.1 %) is set on that.
http.setResponseCallback(http.expectedStatuses({ min: 200, max: 499 }));

// Being told to slow down is not an error, but a test whose customers are
// throttled is not measuring what it claims to. Each test reports the share.
export const throttled = new Rate("throttled");
export const unexpected = new Counter("unexpected_answers");

const JSON_BODY = { "Content-Type": "application/json" };

// The address the load balancer would report for this virtual user. The API
// caps requests per client address and a load generator is one address, so
// each simulated person names their own, as real ones would have. The API
// under test must run with TRUSTED_PROXY_HOPS=1 to believe it.
export function addressOf(vu) {
  return `10.${(vu >> 16) & 255}.${(vu >> 8) & 255}.${vu & 255}`;
}

export function asAnyone(vu, name, kind) {
  return { headers: { "X-Forwarded-For": addressOf(vu) }, tags: { name, kind } };
}

export function asAccount(token, vu, name, kind) {
  return {
    headers: Object.assign({ Authorization: `Bearer ${token}`, "X-Forwarded-For": addressOf(vu) }, JSON_BODY),
    tags: { name, kind },
  };
}

// Records an answer against what the caller said was acceptable.
export function expect(res, ...statuses) {
  throttled.add(res.status === 429);
  if (!statuses.includes(res.status)) {
    unexpected.add(1, { name: res.request ? res.request.method : "", status: String(res.status) });
    return false;
  }
  return true;
}

export function between(min, max) {
  return min + Math.random() * (max - min);
}

export function pick(list) {
  return list[Math.floor(Math.random() * list.length)];
}

// A person reads the screen before they touch it again. THINK_MIN and
// THINK_MAX (seconds) set how long; the default averages eight seconds, which
// is the activity docs/PLAN.md sizes the platform for.
const THINK_MIN = Number(__ENV.THINK_MIN || 3);
const THINK_MAX = Number(__ENV.THINK_MAX || 13);
export function think() {
  sleep(between(THINK_MIN, THINK_MAX));
}

// What people type into the search box: the common fish in the spellings they
// are actually typed in, a couple in Bengali, and one that finds nothing.
export const SEARCHES = ["rui", "rohu", "katla", "ilish", "hilsa", "chingri", "prawn", "bhetki", "pabda", "pomfret", "রুই", "ইলিশ", "tangra", "koi", "salmon"];

// A point within a few hundred metres of a home: the same person does not
// stand on the same square metre every time they open the app.
export function around(place) {
  return { lat: (place.lat + between(-0.003, 0.003)).toFixed(5), lng: (place.lng + between(-0.003, 0.003)).toFixed(5) };
}

// A cart of one fish from a shop, as the app holds it. The same cart is priced
// first and then ordered.
export function cartFor(shop, addressId) {
  const item = pick(shop.items);
  return {
    vendor_id: shop.id,
    address_id: addressId,
    items: [{ vendor_item_id: item.id, cut_code: pick(item.cuts), quantity_grams: pick([500, 750, 1000, 1500]) }],
  };
}

export function orderOf(cart) {
  return JSON.stringify(Object.assign({ payment_method: "cod" }, cart));
}

// The launch criteria, endpoint by endpoint: a read answers within 500 ms and
// a write within a second, 95 times in 100. Naming each one makes k6 report
// each one, so a slow endpoint cannot hide behind nine fast ones.
export function perEndpoint(reads, writes) {
  const thresholds = {};
  for (const name of reads) {
    thresholds[`http_req_duration{name:${name}}`] = ["p(95)<500"];
  }
  for (const name of writes) {
    thresholds[`http_req_duration{name:${name}}`] = ["p(95)<1000"];
  }
  return thresholds;
}

// A key for one press of "Place order". Sent again with the same body it
// names the same order.
export function newKey(vu, iteration) {
  return `load-${vu}-${iteration}-${Date.now()}-${Math.floor(Math.random() * 1e6)}`;
}
