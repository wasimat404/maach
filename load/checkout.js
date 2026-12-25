// k6: checkout. Orders arrive at a fixed rate, from different customers, at
// different shops, and one in ten is sent three times at once.
//
// journeys.js places a few orders a second because most people are looking,
// not buying. This is the write path alone, at whatever rate is asked, to
// find what it costs and where it stops.
//
//   FIXTURE=... RATE=50 DURATION=2m k6 run load/checkout.js
//
// Two things are held besides the launch thresholds:
//
// - The same press of "Place order" is one order. A phone on a bad connection
//   sends the request again, and may send it while the first is still being
//   answered. One arrival in ten here sends its order three times in the same
//   instant under one Idempotency-Key, and all three answers must name the
//   same order.
// - An order the API said it placed exists. The script counts its 201s; the
//   database must hold that many orders from this run, no fewer and no more.
//   load/integrity.sql is the query, to be run when this ends.
//
// A customer may have three orders under way and may place ten in ten
// minutes, so each customer in the fixture is used for at most three orders:
// RATE x DURATION must stay under three times the number of customers.
// Nothing here moves the orders on; start from an empty database.
import http from "k6/http";
import { check } from "k6";
import exec from "k6/execution";
import { Counter } from "k6/metrics";

import { API, asAccount, cartFor, customers, expect, orderOf, shops } from "./lib/city.js";

const RATE = Number(__ENV.RATE || 20);
const placed = new Counter("orders_placed");
const refused = new Counter("orders_refused");
const repeats = new Counter("orders_sent_three_times");

export const options = {
  scenarios: {
    checkout: {
      executor: "constant-arrival-rate",
      rate: RATE,
      timeUnit: "1s",
      duration: __ENV.DURATION || "1m",
      preAllocatedVUs: Math.max(50, RATE * 2),
      maxVUs: Math.max(200, RATE * 20),
    },
  },
  thresholds: {
    "http_req_duration{name:POST /v1/orders}": ["p(95)<1000", "p(99)<2000"],
    http_req_failed: ["rate<0.001"],
    unexpected_answers: ["count==0"],
    checks: ["rate==1"],
    dropped_iterations: ["count==0"],
  },
  summaryTrendStats: ["avg", "min", "med", "p(90)", "p(95)", "p(99)", "max"],
};

export default function () {
  const n = exec.scenario.iterationInTest;
  // Customers in turn, three orders each at most.
  const me = customers[n % customers.length];
  const body = orderOf(cartFor(shops[me.shop], me.address_id));
  const params = {
    headers: Object.assign({ "Idempotency-Key": `checkout-${exec.vu.idInTest}-${n}-${Date.now()}` }, asAccount(me.token, exec.vu.idInTest).headers),
    tags: { name: "POST /v1/orders", kind: "write" },
  };

  if (n % 10 !== 0) {
    const res = http.post(`${API}/v1/orders`, body, params);
    expect(res, 201, 409, 422, 429);
    (res.status === 201 ? placed : refused).add(1);
    return;
  }

  // The impatient phone: three copies of one request, in flight together.
  repeats.add(1);
  const request = ["POST", `${API}/v1/orders`, body, params];
  const answers = http.batch([request, request, request]);
  const ids = new Set();
  let created = 0;
  for (const res of answers) {
    // 201 for the one that placed it, 200 for the ones told it already was.
    expect(res, 201, 200, 409, 422, 429);
    if (res.status === 201 || res.status === 200) {
      ids.add(res.json("id"));
    }
    if (res.status === 201) {
      created++;
    }
  }
  check(answers, {
    "three copies of one order place at most one": () => created <= 1,
    "and every copy that got an order got the same one": () => ids.size <= 1,
  });
  (created === 1 ? placed : refused).add(1);
}
