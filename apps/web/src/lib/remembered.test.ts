import assert from "node:assert/strict";
import { beforeEach, test } from "node:test";

import { forgetEverything, keyFor, memoryChanges, recall, remember, watchMemory } from "./remembered.ts";

beforeEach(forgetEverything);

const MINUTE = 60_000;

test("what was remembered is recalled, and what was not is not", () => {
  remember("shop?slug=a", { name: "A" }, 0);
  assert.deepEqual(recall("shop?slug=a", MINUTE), { name: "A" });
  assert.equal(recall("shop?slug=b", MINUTE), undefined);
});

test("an answer is worth showing for five minutes and no longer", () => {
  remember("k", 1, 0);
  assert.equal(recall("k", 5 * MINUTE), 1);
  assert.equal(recall("k", 5 * MINUTE + 1), undefined);
  // And it is gone, not waiting to be recalled by an earlier clock.
  assert.equal(recall("k", 0), undefined);
});

test("remembering again replaces the answer and its age", () => {
  remember("k", "old", 0);
  remember("k", "new", 4 * MINUTE);
  assert.equal(recall("k", 8 * MINUTE), "new");
});

test("the least recently used goes when there are more than eighty", () => {
  for (let i = 0; i < 80; i++) {
    remember(`k${i}`, i, 0);
  }
  // Reading the first makes it the most recently used.
  assert.equal(recall("k0", 1), 0);
  remember("one more", "x", 2);
  assert.equal(recall("k0", 3), 0, "the one just read was kept");
  assert.equal(recall("k1", 3), undefined, "the oldest unread one went");
  assert.equal(recall("k79", 3), 79);
  assert.equal(recall("one more", 3), "x");
});

test("a key does not depend on the order of the question or on what was left out", () => {
  assert.equal(keyFor("offers", { lat: 22.5, lng: 88.3, q: undefined, sort: "price_asc" }), keyFor("offers", { sort: "price_asc", lng: 88.3, lat: 22.5 }));
  assert.equal(keyFor("offers", { lat: 22.5, on_deal: true }), "offers?lat=22.5&on_deal=true");
  assert.notEqual(keyFor("offers", { lat: 22.5 }), keyFor("shops", { lat: 22.5 }));
  assert.notEqual(keyFor("offers", { q: "ilish" }), keyFor("offers", { q: "ilis" }));
  // False is an answer; undefined is no answer.
  assert.notEqual(keyFor("offers", { fresh: false }), keyFor("offers", { fresh: undefined }));
});

test("a watcher is told of everything remembered, until it stops watching", () => {
  let told = 0;
  const before = memoryChanges();
  const stop = watchMemory(() => told++);
  remember("a", 1, 0);
  remember("a", 2, 0);
  assert.equal(told, 2);
  assert.equal(memoryChanges(), before + 2);
  // Recalling changes nothing.
  recall("a", 0);
  assert.equal(memoryChanges(), before + 2);
  stop();
  remember("b", 1, 0);
  assert.equal(told, 2);
});
