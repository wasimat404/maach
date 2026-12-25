import assert from "node:assert/strict";
import { test } from "node:test";

import { minutesToAnswer, nextStep, pileNamed, pileQuery, PILES } from "./store-orders.ts";

test("each status has one next step, until the order has arrived or fallen through", () => {
  assert.equal(nextStep("placed"), "accept");
  assert.equal(nextStep("accepted"), "preparing");
  assert.equal(nextStep("preparing"), "ready");
  assert.equal(nextStep("ready_for_pickup"), "out-for-delivery");
  assert.equal(nextStep("out_for_delivery"), "delivered");
  for (const over of ["delivered", "declined", "cancelled", "created", "payment_failed"] as const) {
    assert.equal(nextStep(over), null);
  }
});

test("every status a shop sees is in one pile, and a pile with a next step is not done", () => {
  const piled = [...PILES.new, ...PILES["in-hand"], ...PILES.done];
  assert.equal(new Set(piled).size, piled.length);
  assert.ok([...PILES.new, ...PILES["in-hand"]].every((status) => nextStep(status) !== null));
  assert.ok(PILES.done.every((status) => nextStep(status) === null));
});

test("the cash pile is delivered orders with cash still owed, and the others ask for no payment", () => {
  assert.deepEqual(pileQuery("cash"), { status: ["delivered"], payment: "cod_due" });
  for (const pile of ["new", "in-hand", "done"] as const) {
    assert.deepEqual(pileQuery(pile), { status: [...PILES[pile]] });
  }
});

test("a link can name a pile, and anything else is the new orders", () => {
  assert.equal(pileNamed("cash"), "cash");
  assert.equal(pileNamed("in-hand"), "in-hand");
  for (const other of [undefined, "", "paid", "toString", "__proto__"]) {
    assert.equal(pileNamed(other), "new");
  }
});

test("the minutes left to answer are whole ones that have not begun", () => {
  const placed = "2026-12-24T04:30:00Z";
  const at = (minutes: number, seconds = 0) => Date.parse(placed) + minutes * 60_000 + seconds * 1000;
  assert.equal(minutesToAnswer(placed, at(0)), 10);
  assert.equal(minutesToAnswer(placed, at(0, 1)), 9);
  assert.equal(minutesToAnswer(placed, at(7, 30)), 2);
  assert.equal(minutesToAnswer(placed, at(9, 59)), 0);
  assert.equal(minutesToAnswer(placed, at(10)), 0);
  assert.equal(minutesToAnswer(placed, at(25)), 0);
});
