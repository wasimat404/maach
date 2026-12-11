// k6 smoke test: the API is up, its dependencies are reachable, and the probes
// answer quickly. Run by CI on every push and by `make smoke` locally.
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

  sleep(0.1);
}
