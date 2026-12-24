import assert from "node:assert/strict";
import { test } from "node:test";

import { RETRY_MAX_MS, retryWait } from "./backoff.ts";

test("the first wait is between half a second and a second", () => {
  assert.equal(retryWait(1, 0), 500);
  assert.equal(retryWait(1, 0.5), 750);
  assert.equal(retryWait(1, 0.999999), 1000);
});

test("the ceiling doubles with each failure", () => {
  assert.equal(retryWait(2, 0), 1000);
  assert.equal(retryWait(2, 0.999999), 2000);
  assert.equal(retryWait(3, 0.5), 3000);
  assert.equal(retryWait(4, 0), 4000);
});

test("and stops at fifteen seconds, however long it goes on", () => {
  for (const failures of [5, 6, 20, 1000]) {
    assert.equal(retryWait(failures, 0), RETRY_MAX_MS / 2);
    assert.equal(retryWait(failures, 0.999999), RETRY_MAX_MS);
  }
});

test("two people who fail together do not come back together", () => {
  assert.notEqual(retryWait(3, 0.1), retryWait(3, 0.9));
});

test("nonsense in is still a wait", () => {
  assert.equal(retryWait(0, 0), 500);
  assert.equal(retryWait(-3, 0), 500);
});
