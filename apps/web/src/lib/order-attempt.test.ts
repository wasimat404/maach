import assert from "node:assert/strict";
import { test } from "node:test";

import { ATTEMPT_LIFE_MS, attemptIsFor, forgetAttempt, keyFor, standingAttempt, type AttemptOrder, type Keep } from "./order-attempt.ts";

// A browser's storage, as far as this module uses it. Each test gets its own;
// handing the same one to a second "visit" is a reload.
function storage(): Keep & { held: Map<string, string> } {
  const held = new Map<string, string>();
  return {
    held,
    getItem: (key) => held.get(key) ?? null,
    setItem: (key, value) => void held.set(key, value),
    removeItem: (key) => void held.delete(key),
  };
}

function keys() {
  let n = 0;
  return () => `key-${++n}`;
}

const rohu = { vendor_item_id: "rohu", cut_code: "whole", quantity_grams: 1000 };
const order: AttemptOrder = {
  vendor_id: "shop-1",
  address_id: "home",
  items: [rohu],
  payment_method: "cod",
  customer_note: null,
};
const NOON = Date.UTC(2026, 11, 25, 6, 30);

test("pressing again for the same order sends the same key", () => {
  const keep = storage();
  const newKey = keys();
  const first = keyFor(order, keep, NOON, newKey);
  assert.equal(keyFor(order, keep, NOON + 5_000, newKey), first);
  assert.equal(keyFor({ ...order }, keep, NOON + 60_000, newKey), first, "an equal order is the same order");
});

test("and so does pressing again after a reload", () => {
  const keep = storage();
  const first = keyFor(order, keep, NOON, keys());
  // The page is gone and with it everything in memory; the storage is not.
  const afterReload = keyFor(order, keep, NOON + 30_000, () => "a-new-key");
  assert.equal(afterReload, first, "a reload after an unanswered request must not make a second order");
});

test("anything different about the order is a different order", () => {
  for (const [what, changed] of Object.entries({
    "another weight": { ...order, items: [{ ...rohu, quantity_grams: 1500 }] },
    "another cut": { ...order, items: [{ ...rohu, cut_code: "curry" }] },
    "one more fish": { ...order, items: [...order.items, { vendor_item_id: "katla", cut_code: "whole", quantity_grams: 500 }] },
    "another address": { ...order, address_id: "office" },
    "another shop": { ...order, vendor_id: "shop-2" },
    "a note": { ...order, customer_note: "Ring the bell twice" },
  } satisfies Record<string, AttemptOrder>)) {
    const keep = storage();
    const newKey = keys();
    const first = keyFor(order, keep, NOON, newKey);
    assert.notEqual(keyFor(changed, keep, NOON + 1_000, newKey), first, what);
  }
});

test("a key stands for its order for ten minutes and no longer", () => {
  const keep = storage();
  const newKey = keys();
  const first = keyFor(order, keep, NOON, newKey);
  assert.equal(keyFor(order, keep, NOON + ATTEMPT_LIFE_MS - 1, newKey), first);

  // The same cart ordered again tomorrow is a new order. Sent under
  // yesterday's key, the API would hand yesterday's order back as if it had
  // just been placed.
  const tomorrow = keyFor(order, keep, NOON + 24 * 60 * 60 * 1000, newKey);
  assert.notEqual(tomorrow, first);
  assert.equal(keyFor(order, keep, NOON + 24 * 60 * 60 * 1000 + 1_000, newKey), tomorrow, "and that one stands in its turn");
});

test("a placed order's key is not used again", () => {
  const keep = storage();
  const newKey = keys();
  const first = keyFor(order, keep, NOON, newKey);
  forgetAttempt(keep);
  assert.equal(standingAttempt(keep, NOON + 1_000), null);
  assert.notEqual(keyFor(order, keep, NOON + 2_000, newKey), first);
});

test("what is in storage is not trusted", () => {
  for (const junk of ["", "not json", "null", "[]", '{"key":7}', '{"key":"k","at":"noon","order":{}}', '{"key":"k","at":1,"order":{"items":"all"}}']) {
    const keep = storage();
    keep.held.set("maach.order-attempt", junk);
    assert.equal(standingAttempt(keep, NOON), null, junk);
    assert.equal(keyFor(order, keep, NOON, () => "fresh"), "fresh", junk);
  }
  // A clock set back does not make an attempt from the future stand.
  const keep = storage();
  keyFor(order, keep, NOON, keys());
  assert.equal(standingAttempt(keep, NOON - 60_000), null);
});

test("a browser with no storage still gets a key", () => {
  const broken: Keep = {
    getItem: () => {
      throw new Error("storage is disabled");
    },
    setItem: () => {
      throw new Error("storage is disabled");
    },
    removeItem: () => {
      throw new Error("storage is disabled");
    },
  };
  assert.equal(keyFor(order, broken, NOON, () => "only-in-memory"), "only-in-memory");
  assert.doesNotThrow(() => forgetAttempt(broken));
});

test("an attempt is recognised by the shop and the lines of the cart it was for", () => {
  const keep = storage();
  keyFor(order, keep, NOON, keys());
  const attempt = standingAttempt(keep, NOON + 1_000);
  assert.ok(attempt);
  assert.equal(attemptIsFor(attempt, "shop-1", order.items), true);
  assert.equal(attemptIsFor(attempt, "shop-2", order.items), false);
  assert.equal(attemptIsFor(attempt, "shop-1", [{ ...rohu, quantity_grams: 500 }]), false);
});
