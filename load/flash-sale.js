// k6: the last few kilograms. Everyone who can be delivered to by one shop
// tries to buy the same fish in the same instant, and there is far less of it
// than there are of them.
//
// The gate is not a latency number. It is that fish which is not there is
// never sold: exactly as many orders are placed as there are kilograms, the
// rest are told it is sold out, and the listing ends at zero, not below it.
// Latency is reported because a customer who waits ten seconds to be told
// "sold out" has also been failed.
//
//   FIXTURE=... STOCK_KG=40 k6 run load/flash-sale.js
//
// BUYERS caps how many try (default: everyone the first shop delivers to, up
// to 5,000). Each buyer is a customer of the fixture who lives inside the
// shop's delivery circle, and orders one kilogram once.
//
// SPREAD is over how many seconds they arrive (default 0: all in the same
// instant, which no real crowd manages and is the worst there is). Each buyer
// has the app open before the sale starts, as people waiting for one do: the
// connection is already made, and what is measured is the order, not five
// thousand phones dialling at once.
//
// Start from an empty database, and run load/integrity.sql afterwards for the
// database's own account of it.
import http from "k6/http";
import { check, fail, sleep } from "k6";
import { SharedArray } from "k6/data";
import exec from "k6/execution";
import { Counter } from "k6/metrics";

import { API, asAccount, expect, shops } from "./lib/city.js";

const STOCK_KG = Number(__ENV.STOCK_KG || 40);
const SPREAD = Number(__ENV.SPREAD || 0);
// How long buyers have to get the app open before the sale starts, in seconds.
const DOORS = Number(__ENV.DOORS || 20);
const shop = shops[Number(__ENV.SHOP || 0)];
const item = shop.items[0];

// Metres between two points near Kolkata. Good to a few metres at this size,
// which the margin below is many times over.
function metres(a, b) {
  const dLat = (a.lat - b.lat) * 111_000;
  const dLng = (a.lng - b.lng) * 111_000 * Math.cos((a.lat * Math.PI) / 180);
  return Math.sqrt(dLat * dLat + dLng * dLng);
}

// Everyone comfortably inside the shop's circle. Worked out once and shared:
// every virtual user runs this file's top level, and thousands of them each
// walking the whole fixture would take longer than the sale.
const buyers = new SharedArray("buyers", () => {
  const everyone = JSON.parse(open(__ENV.FIXTURE)).customers;
  const within = [];
  for (const customer of everyone) {
    if (within.length < Number(__ENV.BUYERS || 5000) && metres(customer, shop) < shop.radius_m - 200) {
      within.push(customer);
    }
  }
  return within;
});

const placed = new Counter("orders_placed");
const soldOut = new Counter("orders_refused_sold_out");

export const options = {
  scenarios: {
    rush: { executor: "per-vu-iterations", vus: buyers.length, iterations: 1, maxDuration: "3m" },
  },
  thresholds: {
    // Exactly what there was to sell, no more and no less.
    orders_placed: [`count==${STOCK_KG}`],
    orders_refused_sold_out: [`count==${buyers.length - STOCK_KG}`],
    http_req_failed: ["rate==0"],
    unexpected_answers: ["count==0"],
    checks: ["rate==1"],
    "http_req_duration{name:POST /v1/orders}": ["p(95)<1000", "p(99)<2000"],
  },
  setupTimeout: "2m",
  summaryTrendStats: ["avg", "min", "med", "p(90)", "p(95)", "p(99)", "max"],
};

function stockNow() {
  const res = http.get(`${API}/v1/vendor/items/${item.id}`, asAccount(shop.owner_token, 1, "GET /v1/vendor/items/{id}", "read"));
  if (res.status !== 200) {
    fail(`the shop cannot read its listing: ${res.status} ${res.body}`);
  }
  return res.json("stock_grams");
}

export function setup() {
  if (buyers.length <= STOCK_KG) {
    fail(`only ${buyers.length} customers live within reach of ${shop.slug}: fewer than the ${STOCK_KG} kg on sale`);
  }
  const set = http.patch(`${API}/v1/vendor/items/${item.id}`, JSON.stringify({ stock_grams: STOCK_KG * 1000 }), asAccount(shop.owner_token, 1, "PATCH /v1/vendor/items/{id}", "write"));
  if (set.status !== 200) {
    fail(`could not set the stock: ${set.status} ${set.body}`);
  }
  console.log(`${buyers.length} buyers for ${STOCK_KG} kg of ${item.fish} at ${shop.slug}`);
  return { stockBefore: stockNow(), opensAt: Date.now() + DOORS * 1000 };
}

export default function (data) {
  const me = buyers[exec.vu.idInTest - 1];
  // Open the app, then wait for the sale with everyone else.
  http.get(`${API}/v1/vendors/${shop.slug}`, asAccount(me.token, exec.vu.idInTest, "GET /v1/vendors/{slug}", "read"));
  sleep(Math.max(0, (data.opensAt - Date.now()) / 1000) + Math.random() * SPREAD);

  const body = JSON.stringify({
    vendor_id: shop.id,
    address_id: me.address_id,
    payment_method: "cod",
    items: [{ vendor_item_id: item.id, cut_code: "whole", quantity_grams: 1000 }],
  });
  const res = http.post(`${API}/v1/orders`, body, {
    headers: Object.assign({ "Idempotency-Key": `flash-${exec.vu.idInTest}-${Date.now()}` }, asAccount(me.token, exec.vu.idInTest).headers),
    tags: { name: "POST /v1/orders", kind: "write" },
    timeout: "120s",
  });
  // 422 cart_invalid is the shop saying "none left".
  expect(res, 201, 422);
  if (res.status === 201) {
    placed.add(1);
  } else if (res.status === 422) {
    soldOut.add(1);
  }
  check(res, { "placed, or told it is sold out": (r) => r.status === 201 || (r.status === 422 && r.json("error.code") === "cart_invalid") });
}

export function teardown(data) {
  const left = stockNow();
  console.log(`stock: ${data.stockBefore} g before, ${left} g after`);
  if (left !== 0) {
    fail(`the listing ends at ${left} g: it should be exactly sold out`);
  }
}
