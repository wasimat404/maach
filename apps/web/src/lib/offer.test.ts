import assert from "node:assert/strict";
import { test } from "node:test";

import type { Schemas } from "@maach/api-client";

import { dealOn, payPerKg, percentOff, starterPack } from "./offer.ts";

type Item = Schemas["ShopItem"];

const NOON = Date.parse("2026-12-24T12:00:00+05:30");
const TONIGHT = "2026-12-24T21:00:00+05:30";

/** Ilish at Rs 1,800/kg, whole or as a Bengali cut for Rs 50/kg more, from 500 g. */
function ilish(change: Partial<Item> = {}): Item {
  return {
    id: "0b7f6c7e-1f0e-4f3a-9b62-5d6f0c1a2b3c",
    fish: {
      id: "5c1d2e3f-4a5b-4c6d-8e7f-9a0b1c2d3e4f",
      slug: "ilish",
      names: { en: "Ilish" },
      category: "freshwater",
      habitat: "river",
    },
    names: { en: "Ilish" },
    price_per_kg_paise: 180000,
    deal: null,
    stocked_at: null,
    listed_at: "2026-12-01T06:00:00+05:30",
    fresh_today: false,
    new: false,
    available: true,
    available_grams: 6000,
    min_order_grams: 500,
    step_grams: 250,
    grade: null,
    tags: [],
    cuts: [
      { code: "whole", names: { en: "Whole" }, surcharge_per_kg_paise: 0 },
      { code: "bengali_cut", names: { en: "Bengali cut" }, surcharge_per_kg_paise: 5000 },
    ],
    ...change,
  };
}

test("with no deal a fish costs its own price", () => {
  const item = ilish();
  assert.equal(dealOn(item, NOON), null);
  assert.equal(payPerKg(item, NOON), 180000);
  assert.equal(percentOff(item, NOON), null);
  assert.deepEqual(starterPack(item, NOON), { cut: item.cuts[0], grams: 500, pricePaise: 90000, usualPaise: null });
});

test("a running deal is what is paid, with the usual price kept beside it", () => {
  const item = ilish({ deal: { price_per_kg_paise: 153000, ends_at: TONIGHT } });
  assert.equal(payPerKg(item, NOON), 153000);
  assert.equal(percentOff(item, NOON), 15);
  const pack = starterPack(item, NOON);
  assert.equal(pack?.pricePaise, 76500);
  assert.equal(pack?.usualPaise, 90000);
});

test("a deal stops at its end even if the list on screen still holds it", () => {
  const item = ilish({ deal: { price_per_kg_paise: 153000, ends_at: TONIGHT } });
  const end = Date.parse(TONIGHT);
  assert.notEqual(dealOn(item, end - 1), null);
  assert.equal(dealOn(item, end), null);
  assert.equal(payPerKg(item, end), 180000);
  assert.equal(percentOff(item, end), null);
  assert.equal(starterPack(item, end)?.usualPaise, null);
});

test("the percentage is rounded down, and under one percent is not a label", () => {
  // Rs 1,800 to Rs 1,501 is 16.6%: "16% off", never 17.
  assert.equal(percentOff(ilish({ deal: { price_per_kg_paise: 150100, ends_at: TONIGHT } }), NOON), 16);
  assert.equal(percentOff(ilish({ deal: { price_per_kg_paise: 90000, ends_at: TONIGHT } }), NOON), 50);
  const sliver = ilish({ deal: { price_per_kg_paise: 179000, ends_at: TONIGHT } });
  assert.equal(percentOff(sliver, NOON), null);
  // It is still a deal, and still what is paid.
  assert.equal(payPerKg(sliver, NOON), 179000);
});

test("cutting is charged in full during a deal", () => {
  const item = ilish({
    deal: { price_per_kg_paise: 153000, ends_at: TONIGHT },
    cuts: [{ code: "bengali_cut", names: { en: "Bengali cut" }, surcharge_per_kg_paise: 5000 }],
  });
  // 500 g: 76500 for the fish at the deal's price, 2500 for the cut.
  assert.deepEqual(starterPack(item, NOON), { cut: item.cuts[0], grams: 500, pricePaise: 79000, usualPaise: 92500 });
});

test("a fish with no cuts has no pack", () => {
  assert.equal(starterPack(ilish({ cuts: [] }), NOON), null);
});
