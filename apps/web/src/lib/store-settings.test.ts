import assert from "node:assert/strict";
import { test } from "node:test";
import type { Schemas } from "@maach/api-client";

import { backwardsDays, deliveryBody, deliveryDraftOf, deliveryProblems, HALF_HOURS, hoursBody, today, weekOf } from "./store-settings.ts";

const hours: Schemas["StoreHours"][] = [
  { weekday: 0, opens: "06:00", closes: "13:00", closed: true },
  { weekday: 1, opens: "06:00", closes: "21:00", closed: false },
  { weekday: 2, opens: "06:30", closes: "21:00", closed: false },
  { weekday: 3, opens: "06:00", closes: "21:00", closed: false },
  { weekday: 4, opens: "06:00", closes: "21:00", closed: false },
  { weekday: 5, opens: "06:00", closes: "21:00", closed: false },
  { weekday: 6, opens: null, closes: null, closed: false },
];

test("the half hours of a day", () => {
  assert.equal(HALF_HOURS.length, 48);
  assert.deepEqual([HALF_HOURS[0], HALF_HOURS[1], HALF_HOURS[13], HALF_HOURS.at(-1)], ["00:00", "00:30", "06:30", "23:30"]);
});

test("delivery terms come into the form in rupees, with nothing for none", () => {
  assert.deepEqual(deliveryDraftOf({ delivery_radius_m: 5000, delivery_fee_paise: 3000, free_delivery_above_paise: 80000, min_order_paise: 20000 }), {
    radiusM: 5000, fee: "30", freeAbove: "800", minimum: "200",
  });
  assert.deepEqual(deliveryDraftOf({ delivery_radius_m: 3000, delivery_fee_paise: 0, free_delivery_above_paise: null, min_order_paise: 0 }), {
    radiusM: 3000, fee: "", freeAbove: "", minimum: "",
  });
});

test("and go back in paise", () => {
  assert.deepEqual(deliveryBody({ radiusM: 5000, fee: "30", freeAbove: "800", minimum: "200" }), {
    delivery_radius_m: 5000, delivery_fee_paise: 3000, free_delivery_above_paise: 80000, min_order_paise: 20000,
  });
  // A charge that is never waived.
  assert.equal(deliveryBody({ radiusM: 5000, fee: "30", freeAbove: "", minimum: "" }).free_delivery_above_paise, null);
  // No charge: there is nothing to waive, whatever was left in the box.
  assert.deepEqual(deliveryBody({ radiusM: 2000, fee: "", freeAbove: "800", minimum: "0" }), {
    delivery_radius_m: 2000, delivery_fee_paise: 0, free_delivery_above_paise: null, min_order_paise: 0,
  });
});

test("what is not an amount of rupees, or is past what the API takes, is named", () => {
  assert.deepEqual(deliveryProblems({ radiusM: 5000, fee: "30", freeAbove: "800", minimum: "200" }), []);
  assert.deepEqual(deliveryProblems({ radiusM: 5000, fee: "", freeAbove: "", minimum: "" }), []);
  assert.deepEqual(deliveryProblems({ radiusM: 5000, fee: "501", freeAbove: "", minimum: "" }), ["fee"]);
  assert.deepEqual(deliveryProblems({ radiusM: 5000, fee: "30.50", freeAbove: "", minimum: "" }), ["fee"]);
  assert.deepEqual(deliveryProblems({ radiusM: 5000, fee: "30", freeAbove: "100001", minimum: "" }), ["free-above"]);
  assert.deepEqual(deliveryProblems({ radiusM: 5000, fee: "30", freeAbove: "", minimum: "ten" }), ["minimum"]);
});

test("the week is read from Monday, and a day without hours is closed", () => {
  const week = weekOf(hours);
  assert.deepEqual(week.map((day) => day.weekday), [1, 2, 3, 4, 5, 6, 0]);
  assert.deepEqual(week[1], { weekday: 2, closed: false, opens: "06:30", closes: "21:00" });
  // Saturday has no times on record; Sunday is marked closed and keeps its times.
  assert.deepEqual(week[5], { weekday: 6, closed: true, opens: "06:00", closes: "21:00" });
  assert.deepEqual(week[6], { weekday: 0, closed: true, opens: "06:00", closes: "13:00" });
  assert.equal(weekOf([]).every((day) => day.closed), true);
  assert.deepEqual(hoursBody(week)[6], { weekday: 0, opens: "06:00", closes: "13:00", closed: true });
});

test("a day that closes before it opens is found, unless it is closed anyway", () => {
  const week = weekOf(hours);
  assert.deepEqual(backwardsDays(week), []);
  assert.deepEqual(backwardsDays(week.map((day) => (day.weekday === 3 ? { ...day, opens: "21:00", closes: "06:00" } : day))), [3]);
  assert.deepEqual(backwardsDays(week.map((day) => (day.weekday === 3 ? { ...day, opens: "09:00", closes: "09:00" } : day))), [3]);
  assert.deepEqual(backwardsDays(week.map((day) => (day.weekday === 0 ? { ...day, opens: "21:00", closes: "06:00" } : day))), []);
});

test("today is the day it is in India", () => {
  // Thursday evening in UTC is already Friday there.
  assert.equal(today(hours, Date.parse("2026-12-24T19:00:00Z"))?.weekday, 5);
  assert.equal(today(hours, Date.parse("2026-12-24T04:30:00Z"))?.weekday, 4);
  assert.equal(today([], Date.parse("2026-12-24T04:30:00Z")), undefined);
});
