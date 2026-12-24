import assert from "node:assert/strict";
import { test } from "node:test";

import { units as bnUnits } from "../../messages/bn/units.ts";
import { units as enUnits } from "../../messages/en/units.ts";
import { units as hiUnits } from "../../messages/hi/units.ts";
import { createFormat } from "./format.ts";

const en = createFormat("en", enUnits);
const bn = createFormat("bn", bnUnits);
const hi = createFormat("hi", hiUnits);

// Thursday 24 December 2026, noon in Kolkata.
const NOON = new Date("2026-12-24T12:00:00+05:30");

test("weights", () => {
  assert.equal(en.weight(500), "500 g");
  assert.equal(en.weight(1000), "1 kg");
  assert.equal(en.weight(1500), "1.5 kg");
  assert.equal(en.weight(1250), "1.25 kg");
  assert.equal(bn.weight(750), "750 গ্রাম");
  assert.equal(bn.weight(2000), "2 কেজি");
  assert.equal(hi.weight(1500), "1.5 किलो");
});

test("distances", () => {
  assert.equal(en.distance(40), "under 100 m");
  assert.equal(en.distance(854), "850 m");
  assert.equal(en.distance(1822), "1.8 km");
  assert.equal(bn.distance(1822), "1.8 কিমি");
  assert.equal(bn.distance(40), "100 মিটারের মধ্যে");
  assert.equal(hi.distance(40), "100 मीटर के अंदर");
});

test("English times read as they always have", () => {
  assert.equal(en.opensAt("2026-12-24T18:00:00+05:30", NOON), "Opens at 6:00 pm");
  assert.equal(en.opensAt("2026-12-25T06:00:00+05:30", NOON), "Opens tomorrow at 6:00 am");
  assert.equal(en.opensAt("2026-12-28T05:00:00+05:30", NOON), "Opens Monday at 5:00 am");
  assert.equal(en.until("2026-12-24T21:00:00+05:30", NOON), "until 9:00 pm");
  assert.equal(en.until("2026-12-25T13:00:00+05:30", NOON), "until tomorrow, 1:00 pm");
  assert.equal(en.until("2026-12-26T21:00:00+05:30", NOON), "until Saturday, 9:00 pm");
  assert.equal(en.clockTime("06:00"), "6:00 am");
  assert.equal(en.clockTime("12:30"), "12:30 pm");
  assert.equal(en.clockTime("00:15"), "12:15 am");
  assert.equal(en.dateTime("2026-12-15T10:05:00+05:30"), "15 Dec, 10:05 am");
  assert.equal(en.calendarDay("2026-11-12T10:05:00+05:30"), "12 Nov 2026");
  assert.equal(en.timeOfDay("2026-12-15T10:05:00+05:30"), "10:05 am");
  assert.equal(en.weekday(0), "Sunday");
  assert.equal(en.weekday(6), "Saturday");
  assert.equal(en.weekdayShort(0), "Sun");
  assert.equal(en.weekdayShort(1), "Mon");
  assert.equal(en.dayOfWeekAndDate("2026-12-17"), "Thu, 17 Dec");
});

test("a day is a day in Kolkata, whatever the time zone of the instant", () => {
  // 18:40 UTC on the 24th is ten past midnight on the 25th in Kolkata.
  assert.equal(en.opensAt("2026-12-24T18:40:00Z", NOON), "Opens tomorrow at 12:10 am");
  assert.equal(en.calendarDay("2026-12-31T20:00:00Z"), "01 Jan 2027");
});

test("Bengali and Hindi keep the digits and change the words", () => {
  assert.equal(bn.opensAt("2026-12-25T06:00:00+05:30", NOON), "কাল 6:00 AM-এ খুলবে");
  assert.equal(bn.until("2026-12-26T21:00:00+05:30", NOON), "শনিবার 9:00 PM পর্যন্ত");
  assert.equal(bn.weekday(1), "সোমবার");
  assert.equal(bn.dateTime("2026-12-15T10:05:00+05:30"), "15 ডিসেম্বর, 10:05 AM");
  assert.equal(hi.opensAt("2026-12-28T05:00:00+05:30", NOON), "सोमवार को 5:00 am बजे खुलेगी");
  assert.equal(hi.until("2026-12-24T21:00:00+05:30", NOON), "9:00 pm तक");
  assert.equal(hi.weekday(4), "गुरुवार");
  assert.match(hi.calendarDay("2026-11-12T10:05:00+05:30"), /^12 नवंबर 2026$/);
});
