import assert from "node:assert/strict";
import { test } from "node:test";

import { hoursAndMinutes } from "./delivery-time.ts";

test("minutes as hours and the minutes over", () => {
  assert.deepEqual(hoursAndMinutes(5), { hours: 0, minutes: 5 });
  assert.deepEqual(hoursAndMinutes(45), { hours: 0, minutes: 45 });
  assert.deepEqual(hoursAndMinutes(60), { hours: 1, minutes: 0 });
  assert.deepEqual(hoursAndMinutes(75), { hours: 1, minutes: 15 });
  assert.deepEqual(hoursAndMinutes(120), { hours: 2, minutes: 0 });
  assert.deepEqual(hoursAndMinutes(1440), { hours: 24, minutes: 0 });
});
