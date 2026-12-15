// k6 load test for the M3 gate: GET /v1/vendors at 500 requests a second with
// p95 under 150 ms, against a single API process.
//
// Requests come from random points across central Kolkata, so they spread
// over a couple of hundred cache cells: most are answered from Redis, and each
// cell goes back to Postgres about twice a minute when its entry expires.
//
// The API caps requests per client address, and a load generator is one
// address. So each request names a different client in X-Forwarded-For, which
// is what a load balancer would do in production, and the API must be started
// with TRUSTED_PROXY_HOPS=1 to believe it. That way the cap is exercised as
// real traffic exercises it, rather than switched off for the test.
//
//   make seed && TRUSTED_PROXY_HOPS=1 make api      one terminal
//   make load-nearby                                another
//
//   RATE=1000 DURATION=2m k6 run load/nearby.js     to push harder
import http from "k6/http";
import { check } from "k6";

const BASE_URL = __ENV.API_URL || "http://localhost:8080";

// The part of the launch area the demo stores cover.
const AREA = { minLat: 22.5, maxLat: 22.6, minLng: 88.33, maxLng: 88.47 };

export const options = {
  scenarios: {
    nearby: {
      executor: "constant-arrival-rate",
      rate: Number(__ENV.RATE || 500),
      timeUnit: "1s",
      duration: __ENV.DURATION || "1m",
      preAllocatedVUs: 100,
      maxVUs: 500,
    },
  },
  thresholds: {
    http_req_duration: ["p(95)<150"],
    http_req_failed: ["rate==0"],
    checks: ["rate==1"],
    // An arrival the generator could not start means the API fell behind.
    dropped_iterations: ["count==0"],
  },
};

function between(min, max) {
  return min + Math.random() * (max - min);
}

// One of about sixty thousand addresses in a private range.
function someClient() {
  return `10.${Math.floor(Math.random() * 240)}.${Math.floor(Math.random() * 250)}.7`;
}

export default function () {
  const lat = between(AREA.minLat, AREA.maxLat).toFixed(5);
  const lng = between(AREA.minLng, AREA.maxLng).toFixed(5);
  const res = http.get(`${BASE_URL}/v1/vendors?lat=${lat}&lng=${lng}`, {
    headers: { "X-Forwarded-For": someClient() },
    tags: { name: "GET /v1/vendors" },
  });
  check(res, {
    "responds 200": (r) => r.status === 200,
    "returns a list": (r) => Array.isArray(r.json("items")),
  });
}
