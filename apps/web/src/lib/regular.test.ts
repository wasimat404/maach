import assert from "node:assert/strict";
import { test } from "node:test";

import { everyDay, inWeekOrder, suggestedLimit, TIMES } from "./regular.ts";

test("the times of day run from six to eight on the half hour", () => {
  assert.equal(TIMES.length, 29);
  assert.equal(TIMES[0], "06:00");
  assert.equal(TIMES[1], "06:30");
  assert.equal(TIMES[2], "07:00");
  assert.equal(TIMES.at(-1), "20:00");
  assert.ok(TIMES.every((time) => /^([01][0-9]|20):[03]0$/.test(time)));
});

test("the suggested limit is a fifth above today, up to the next ten rupees", () => {
  assert.equal(suggestedLimit(32000), 39000); // 384 becomes 390
  assert.equal(suggestedLimit(50000), 60000); // 600 exactly
  assert.equal(suggestedLimit(16000), 20000); // 192 becomes 200
  assert.equal(suggestedLimit(12345), 15000);
});

test("a week is read from Monday", () => {
  assert.deepEqual(inWeekOrder([0, 2, 4]), [2, 4, 0]);
  assert.deepEqual(inWeekOrder([6, 0, 1]), [1, 6, 0]);
  assert.ok(everyDay([0, 1, 2, 3, 4, 5, 6]));
  assert.ok(!everyDay([1, 2, 3, 4, 5, 6]));
});
