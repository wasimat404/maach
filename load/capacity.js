// k6: how many requests a second the read path carries, and where it stops.
//
// journeys.js asks "how does it feel with N people using it". This asks the
// other question: requests arrive at a fixed rate whether or not the last one
// was answered, as they do from a city of phones, and the rate goes up in
// steps until the API can no longer keep up. The step before that is the
// capacity of whatever it is running on.
//
//   FIXTURE=... RATE=500 DURATION=2m k6 run load/capacity.js       hold one rate
//   FIXTURE=... PEAK=4000 STEPS=8 STEP=1m k6 run load/capacity.js  climb to find the limit
//
// ONLY picks one kind of request instead of the mix, to price each on its own:
//
//   ONLY=nearby   GET /v1/vendors            shops near a point
//   ONLY=shop     GET /v1/vendors/{slug}     one shop's page
//   ONLY=search   GET /v1/search?q=          a search
//   ONLY=browse   GET /v1/search             everything near a point (the home screen)
//
// The mix is what the app's screens add up to: opening it asks for the shops
// nearby and everything on sale nearby; most taps after that open a shop.
//
// Bodies are thrown away unread. The generator's job here is to be faster than
// the thing it measures; journeys.js is where answers are read and checked.
// Even so, watch the generator's own processor: if k6 is the busy one, the
// number it reports is its own limit and not the API's.
import http from "k6/http";
import { check } from "k6";
import exec from "k6/execution";

import { API, SEARCHES, addressOf, around, customers, expect, pick, shops } from "./lib/city.js";

const ONLY = __ENV.ONLY || "";
const PEAK = Number(__ENV.PEAK || 0);
const STEPS = Number(__ENV.STEPS || 8);

function climb() {
  const stages = [];
  for (let i = 1; i <= STEPS; i++) {
    const rate = Math.round((PEAK * i) / STEPS);
    stages.push({ duration: "10s", target: rate }, { duration: __ENV.STEP || "1m", target: rate });
  }
  return stages;
}

const arrival = PEAK
  ? { executor: "ramping-arrival-rate", startRate: Math.round(PEAK / STEPS), timeUnit: "1s", stages: climb() }
  : { executor: "constant-arrival-rate", rate: Number(__ENV.RATE || 200), timeUnit: "1s", duration: __ENV.DURATION || "1m" };

export const options = {
  discardResponseBodies: true,
  scenarios: {
    readers: Object.assign({ preAllocatedVUs: Number(__ENV.VUS || 500), maxVUs: Number(__ENV.MAX_VUS || 5000) }, arrival),
  },
  thresholds: {
    http_req_duration: ["p(95)<500", "p(99)<2000"],
    http_req_failed: ["rate<0.001"],
    throttled: ["rate<0.001"],
    unexpected_answers: ["count==0"],
    // An arrival k6 could not start means every virtual user was still
    // waiting for an answer: the API has fallen behind.
    dropped_iterations: ["count==0"],
    "http_req_duration{name:GET /v1/vendors}": ["p(95)<500"],
    "http_req_duration{name:GET /v1/vendors/{slug}}": ["p(95)<500"],
    "http_req_duration{name:GET /v1/search}": ["p(95)<500"],
    "http_req_duration{name:GET /v1/search (browse)}": ["p(95)<500"],
  },
  summaryTrendStats: ["avg", "min", "med", "p(90)", "p(95)", "p(99)", "max"],
};

const KINDS = {
  nearby(at, from) {
    return http.get(`${API}/v1/vendors?lat=${at.lat}&lng=${at.lng}`, { headers: from, tags: { name: "GET /v1/vendors" } });
  },
  shop(at, from, who) {
    return http.get(`${API}/v1/vendors/${shops[who.shop].slug}`, { headers: from, tags: { name: "GET /v1/vendors/{slug}" } });
  },
  search(at, from) {
    const q = encodeURIComponent(pick(SEARCHES));
    return http.get(`${API}/v1/search?q=${q}&lat=${at.lat}&lng=${at.lng}`, { headers: from, tags: { name: "GET /v1/search" } });
  },
  browse(at, from) {
    return http.get(`${API}/v1/search?lat=${at.lat}&lng=${at.lng}&limit=100`, { headers: from, tags: { name: "GET /v1/search (browse)" } });
  },
};

function someKind() {
  const roll = Math.random();
  if (roll < 0.3) {
    return "nearby";
  }
  if (roll < 0.5) {
    return "browse";
  }
  if (roll < 0.85) {
    return "shop";
  }
  return "search";
}

export default function () {
  // Each arrival is a different person somewhere in the city.
  const who = customers[Math.floor(Math.random() * customers.length)];
  const from = { "X-Forwarded-For": addressOf(1 + Math.floor(Math.random() * 4_000_000)) };
  const res = KINDS[ONLY || someKind()](around(who), from, who);
  expect(res, 200);
  check(res, { "answered 200": (r) => r.status === 200 });
}
