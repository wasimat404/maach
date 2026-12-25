import assert from "node:assert/strict";
import { test } from "node:test";

import { fetchWithin } from "../../../../packages/api-client/src/index.ts";

// A server that never answers: the promise settles only when the request is
// aborted, as a stalled connection's does.
const silent: typeof fetch = (input) =>
  new Promise((_, reject) => {
    const { signal } = input as Request;
    signal.addEventListener("abort", () => reject(signal.reason), { once: true });
  });

test("a request nobody answers is given up on", async () => {
  const began = Date.now();
  await assert.rejects(fetchWithin(50, silent)("https://api.maach.invalid/v1/orders"), (reason: unknown) => {
    assert.ok(reason instanceof DOMException && reason.name === "TimeoutError", String(reason));
    return true;
  });
  assert.ok(Date.now() - began < 2_000, "it should not have waited long past its 50 ms");
});

test("an answer in time is passed on untouched, and the timer is put away", async () => {
  const answered: typeof fetch = async (input) => {
    const request = input as Request;
    return new Response(JSON.stringify({ method: request.method, body: await request.text(), key: request.headers.get("Idempotency-Key") }), { status: 201 });
  };
  const response = await fetchWithin(50, answered)("https://api.maach.invalid/v1/orders", {
    method: "POST",
    body: '{"vendor_id":"x"}',
    headers: { "Idempotency-Key": "k-1" },
  });
  assert.equal(response.status, 201);
  assert.deepEqual(await response.json(), { method: "POST", body: '{"vendor_id":"x"}', key: "k-1" });
  // Long after the limit, nothing has been aborted behind the caller's back.
  await new Promise((resolve) => setTimeout(resolve, 120));
});

test("the caller can still cancel a request themselves", async () => {
  const controller = new AbortController();
  const pending = fetchWithin(5_000, silent)("https://api.maach.invalid/v1/vendors", { signal: controller.signal });
  controller.abort(new DOMException("the screen was closed", "AbortError"));
  await assert.rejects(pending, (reason: unknown) => reason instanceof DOMException && reason.name === "AbortError");
});
