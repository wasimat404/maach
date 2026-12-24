import assert from "node:assert/strict";
import { test } from "node:test";

import type { Schemas } from "@maach/api-client";

import type { CartLine } from "./cart.ts";
import { goodsPaise, nudgeFor } from "./nudge.ts";

type Item = Schemas["ShopItem"];

const NOON = Date.parse("2026-12-24T12:00:00+05:30");

/** Rohu at Rs 320/kg, whole or as a Bengali cut for Rs 20/kg more. */
function rohu(change: Partial<Item> = {}): Item {
  return {
    id: "rohu-listing",
    fish: { id: "rohu", slug: "rohu", names: { en: "Rohu" }, category: "freshwater", habitat: "pond" },
    names: { en: "Rohu" },
    price_per_kg_paise: 32000,
    deal: null,
    stocked_at: null,
    listed_at: "2026-12-01T06:00:00+05:30",
    fresh_today: false,
    new: false,
    available: true,
    available_grams: 12000,
    min_order_grams: 500,
    step_grams: 250,
    grade: null,
    tags: [],
    cuts: [
      { code: "whole", names: { en: "Whole" }, surcharge_per_kg_paise: 0, after_cut_percent: null, pieces_per_kg: null },
      { code: "bengali_cut", names: { en: "Bengali cut" }, surcharge_per_kg_paise: 2000, after_cut_percent: null, pieces_per_kg: null },
    ],
    ...change,
  };
}

const line = (cutCode: CartLine["cutCode"], grams: number, itemId = "rohu-listing"): CartLine => ({
  itemId,
  cutCode,
  grams,
  names: { en: "Rohu" },
  cutNames: { en: cutCode },
  minGrams: 500,
  stepGrams: 250,
});

test("a cart's goods are the fish and the cutting, rounded as the API rounds them", () => {
  // 750 g whole: 24000. 1 kg Bengali cut: 32000 + 2000.
  assert.equal(goodsPaise([line("whole", 750), line("bengali_cut", 1000)], [rohu()], NOON), 58000);
  // 750 g at Rs 333.33/kg is 24999.75 paise, charged as 25000.
  assert.equal(goodsPaise([line("whole", 750)], [rohu({ price_per_kg_paise: 33333 })], NOON), 25000);
  assert.equal(goodsPaise([], [rohu()], NOON), 0);
});

test("a deal counts while it runs", () => {
  const onDeal = rohu({ deal: { price_per_kg_paise: 28000, ends_at: "2026-12-24T21:00:00+05:30" } });
  assert.equal(goodsPaise([line("whole", 1000)], [onDeal], NOON), 28000);
  assert.equal(goodsPaise([line("whole", 1000)], [onDeal], Date.parse("2026-12-24T21:00:00+05:30")), 32000);
});

test("a line the listings cannot price means no figure at all", () => {
  assert.equal(goodsPaise([line("whole", 500), line("whole", 500, "gone")], [rohu()], NOON), null);
  assert.equal(goodsPaise([line("fillet", 500)], [rohu()], NOON), null);
});

test("the minimum comes before free delivery", () => {
  const shop = { min_order_paise: 20000, delivery_fee_paise: 3000, free_delivery_above_paise: 50000 };
  assert.deepEqual(nudgeFor(16000, shop), { kind: "minimum", morePaise: 4000 });
  assert.deepEqual(nudgeFor(19999, shop), { kind: "minimum", morePaise: 1 });
  assert.deepEqual(nudgeFor(20000, shop), { kind: "free-delivery", morePaise: 30000 });
  assert.deepEqual(nudgeFor(49999, shop), { kind: "free-delivery", morePaise: 1 });
  // At the line itself delivery is free, as the API has it.
  assert.deepEqual(nudgeFor(50000, shop), { kind: "free-delivery-reached" });
  assert.deepEqual(nudgeFor(90000, shop), { kind: "free-delivery-reached" });
});

test("there is nothing to say where nothing can change", () => {
  // Delivers free whatever is ordered, no minimum.
  assert.equal(nudgeFor(16000, { min_order_paise: 0, delivery_fee_paise: 0, free_delivery_above_paise: null }), null);
  // Charges its fee on every order.
  assert.equal(nudgeFor(16000, { min_order_paise: 0, delivery_fee_paise: 3000, free_delivery_above_paise: null }), null);
  // A free-delivery line means nothing where delivery is free already.
  assert.equal(nudgeFor(16000, { min_order_paise: 0, delivery_fee_paise: 0, free_delivery_above_paise: 50000 }), null);
  // But a minimum is still a minimum.
  assert.deepEqual(nudgeFor(16000, { min_order_paise: 20000, delivery_fee_paise: 0, free_delivery_above_paise: null }), {
    kind: "minimum",
    morePaise: 4000,
  });
});
