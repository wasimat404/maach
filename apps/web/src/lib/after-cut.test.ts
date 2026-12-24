import assert from "node:assert/strict";
import { test } from "node:test";

import { piecesIn, weightAfterCut } from "./after-cut.ts";

test("what a cut leaves, to the nearest five grams", () => {
  assert.deepEqual(weightAfterCut(500, { min: 75, max: 80 }), { min: 375, max: 400 });
  assert.deepEqual(weightAfterCut(1500, { min: 75, max: 80 }), { min: 1125, max: 1200 });
  // 750 g at 70 to 75%: 525 and 562.5, which is given as 565.
  assert.deepEqual(weightAfterCut(750, { min: 70, max: 75 }), { min: 525, max: 565 });
  // 1 kg of fillet at 43%: 430 exactly.
  assert.deepEqual(weightAfterCut(1000, { min: 43, max: 43 }), { min: 430, max: 430 });
  assert.deepEqual(weightAfterCut(500, { min: 100, max: 100 }), { min: 500, max: 500 });
});

test("how many pieces, in whole pieces", () => {
  assert.deepEqual(piecesIn(500, { min: 10, max: 12 }), { min: 5, max: 6 });
  assert.deepEqual(piecesIn(1500, { min: 10, max: 12 }), { min: 15, max: 18 });
  // 750 g at 10 to 12 a kilogram: 7.5 and 9.
  assert.deepEqual(piecesIn(750, { min: 10, max: 12 }), { min: 8, max: 9 });
  assert.deepEqual(piecesIn(500, { min: 8, max: 8 }), { min: 4, max: 4 });
});

test("a small weight of a large fish is still at least a piece", () => {
  // 250 g of a fish cut three to the kilogram.
  assert.deepEqual(piecesIn(250, { min: 1, max: 3 }), { min: 1, max: 1 });
});
