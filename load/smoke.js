// k6 smoke test: the API is up, its dependencies are reachable, and the probes
// and the public catalogue answer quickly. Run by CI on every push and by
// `make smoke` locally. It needs a migrated database, nothing more: the
// catalogue is seeded by migration.
//
//   k6 run load/smoke.js                       against http://localhost:8080
//   API_URL=https://api.example k6 run load/smoke.js
import http from "k6/http";
import { check, sleep } from "k6";

const BASE_URL = __ENV.API_URL || "http://localhost:8080";

export const options = {
  vus: 5,
  duration: "10s",
  thresholds: {
    checks: ["rate==1"],
    http_req_failed: ["rate==0"],
    http_req_duration: ["p(95)<200"],
  },
};

export default function () {
  const health = http.get(`${BASE_URL}/healthz`);
  check(health, {
    "healthz responds 200": (r) => r.status === 200,
    "healthz reports ok": (r) => r.json("status") === "ok",
    "healthz carries a request id": (r) => Boolean(r.headers["X-Request-Id"]),
  });

  const ready = http.get(`${BASE_URL}/readyz`);
  check(ready, {
    "readyz responds 200": (r) => r.status === 200,
    "readyz sees postgres": (r) => r.json("checks.postgres") === "ok",
    "readyz sees redis": (r) => r.json("checks.redis") === "ok",
  });

  const catalogue = http.get(`${BASE_URL}/v1/fish?limit=100`);
  check(catalogue, {
    "catalogue responds 200": (r) => r.status === 200,
    "catalogue is seeded": (r) => r.json("items").length >= 40,
    "catalogue is cacheable": (r) => (r.headers["Cache-Control"] || "").includes("max-age"),
  });

  // A misspelling in Latin script and the name in Bengali must both land on ilish.
  for (const q of ["hilsha", "ইলিশ"]) {
    const search = http.get(`${BASE_URL}/v1/fish?q=${encodeURIComponent(q)}`);
    check(search, {
      "search responds 200": (r) => r.status === 200,
      "search finds ilish first": (r) => r.json("items.0.slug") === "ilish",
    });
  }

  // The storefront needs no seed data to answer: with no stores it says so.
  const nearby = http.get(`${BASE_URL}/v1/vendors?lat=22.5177&lng=88.3653`);
  check(nearby, {
    "nearby responds 200": (r) => r.status === 200,
    "nearby returns a list": (r) => Array.isArray(r.json("items")),
  });
  const offers = http.get(`${BASE_URL}/v1/search?q=ilish&lat=22.5177&lng=88.3653`);
  check(offers, {
    "storefront search responds 200": (r) => r.status === 200,
    "storefront search returns a list": (r) => Array.isArray(r.json("items")),
  });
  // Delhi is a refusal, and must not be counted as a failed request.
  const elsewhere = http.get(`${BASE_URL}/v1/vendors?lat=28.6139&lng=77.2090`, {
    responseCallback: http.expectedStatuses(422),
  });
  check(elsewhere, {
    "outside the service area is refused": (r) => r.status === 422 && r.json("error.code") === "outside_service_area",
  });

  // Ordering is for signed-in customers. Without a token the routes must
  // exist and must refuse.
  const expectUnauthorized = { responseCallback: http.expectedStatuses(401) };
  check(http.get(`${BASE_URL}/v1/orders`, expectUnauthorized), {
    "orders need a sign-in": (r) => r.status === 401,
  });
  check(http.post(`${BASE_URL}/v1/cart/price`, "{}", Object.assign({ headers: { "Content-Type": "application/json" } }, expectUnauthorized)), {
    "pricing a cart needs a sign-in": (r) => r.status === 401,
  });

  sleep(0.1);
}
