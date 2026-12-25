import assert from "node:assert/strict";
import { test } from "node:test";

import { cashEntry, paiseFromRupees } from "./cash.ts";

test("rupees typed by a shop become paise without rounding", () => {
  for (const [typed, paise] of [
    ["320", 32000],
    ["320.5", 32050],
    ["320.50", 32050],
    ["300.29", 30029],
    ["0", 0],
    ["0.05", 5],
    ["₹ 1,250.75", 125075],
    [" 99 ", 9900],
    ["100000", 10000000],
  ] as const) {
    assert.equal(paiseFromRupees(typed), paise, typed);
  }
});

test("what is not an amount of money is not turned into one", () => {
  for (const typed of ["", " ", "abc", "-5", "12.345", "1e3", "12..5", ".5", "5.", "३२०", "12345678"]) {
    assert.equal(paiseFromRupees(typed), null, JSON.stringify(typed));
  }
});

test("the bill paid in full needs nothing else, and sends no note", () => {
  assert.deepEqual(cashEntry("320", "", 32000), { collectedPaise: 32000, note: undefined });
  assert.deepEqual(cashEntry("320", "all fine", 32000), { collectedPaise: 32000, note: undefined });
});

test("less than the bill needs the reason", () => {
  assert.deepEqual(cashEntry("300", "", 32000), { problem: "needsNote" });
  assert.deepEqual(cashEntry("300", "   ", 32000), { problem: "needsNote" });
  assert.deepEqual(cashEntry("300", "  60 g under  ", 32000), { collectedPaise: 30000, note: "60 g under" });
  // Nothing at all is an answer too.
  assert.deepEqual(cashEntry("0", "Refused to pay", 32000), { collectedPaise: 0, note: "Refused to pay" });
});

test("more than the bill, or no amount, is a slip", () => {
  assert.deepEqual(cashEntry("320.01", "", 32000), { problem: "tooMuch" });
  assert.deepEqual(cashEntry("3200", "", 32000), { problem: "tooMuch" });
  assert.deepEqual(cashEntry("", "paid", 32000), { problem: "amount" });
  assert.deepEqual(cashEntry("three hundred", "", 32000), { problem: "amount" });
});
