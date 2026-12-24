import assert from "node:assert/strict";
import { test } from "node:test";
import type { Schemas } from "@maach/api-client";

import { bodyOf, dealEnd, draftOf, emptyDraft, gramsTyped, problemsOf, type ListingDraft } from "./listing-draft.ts";

const NOW = Date.parse("2026-12-24T04:30:00Z"); // ten in the morning in India, a Thursday
const week: Schemas["StoreHours"][] = [0, 1, 2, 3, 4, 5, 6].map((weekday) => ({ weekday, opens: "06:00:00", closes: "21:00:00", closed: false }));

function filled(change: (draft: ListingDraft) => void = () => undefined): ListingDraft {
  const draft = emptyDraft();
  draft.price = "320";
  draft.stock = "12";
  change(draft);
  return draft;
}

test("a new form is a fish sold whole, from half a kilogram, by the quarter", () => {
  const draft = emptyDraft();
  assert.equal(draft.cuts.whole.offered, true);
  assert.equal(draft.cuts.fillet.offered, false);
  assert.deepEqual([draft.minGrams, draft.stepGrams, draft.status], [500, 250, "in_stock"]);
  assert.deepEqual(problemsOf(draft), ["price", "needs-stock"]);
});

test("weights are typed in kilograms and kept in grams", () => {
  assert.equal(gramsTyped("24"), 24000);
  assert.equal(gramsTyped("2.5"), 2500);
  assert.equal(gramsTyped(" 0.75 "), 750);
  assert.equal(gramsTyped("0.125"), 125);
  assert.equal(gramsTyped("0.1"), 100, "not 100.00000000000001");
  assert.equal(gramsTyped("1.2345"), null);
  assert.equal(gramsTyped("two"), null);
  assert.equal(gramsTyped("-1"), null);
  assert.equal(gramsTyped(""), null);
});

test("a filled form becomes what the API takes", () => {
  const draft = filled((d) => {
    d.cuts.bengali_cut = { offered: true, surcharge: "20", leavesFrom: "75", leavesTo: "80", piecesFrom: "10", piecesTo: "12" };
    d.cuts.curry_cut = { offered: true, surcharge: "", leavesFrom: "70", leavesTo: "", piecesFrom: "", piecesTo: "" };
    d.sku = " RH-01 ";
  });
  assert.deepEqual(problemsOf(draft), []);
  assert.deepEqual(bodyOf(draft, "unused"), {
    price_per_kg_paise: 32000,
    stock_grams: 12000,
    min_order_grams: 500,
    step_grams: 250,
    status: "in_stock",
    sku: "RH-01",
    cuts: [
      { code: "whole", surcharge_per_kg_paise: 0 },
      { code: "bengali_cut", surcharge_per_kg_paise: 2000, after_cut_percent: { min: 75, max: 80 }, pieces_per_kg: { min: 10, max: 12 } },
      // One figure given alone is that figure to itself.
      { code: "curry_cut", surcharge_per_kg_paise: 0, after_cut_percent: { min: 70, max: 70 } },
    ],
    deal: null,
  });
});

test("each thing that can be wrong is named", () => {
  const wrong = (change: (draft: ListingDraft) => void) => problemsOf(filled(change));
  assert.deepEqual(wrong((d) => { d.price = ""; }), ["price"]);
  assert.deepEqual(wrong((d) => { d.price = "0"; }), ["price"]);
  assert.deepEqual(wrong((d) => { d.price = "320.50"; }), ["price"]);
  assert.deepEqual(wrong((d) => { d.price = "50001"; }), ["price"]);
  assert.deepEqual(wrong((d) => { d.stock = "lots"; }), ["stock"]);
  assert.deepEqual(wrong((d) => { d.stock = "2001"; }), ["stock"]);
  assert.deepEqual(wrong((d) => { d.cuts.whole.offered = false; }), ["no-cut"]);
  assert.deepEqual(wrong((d) => { d.cuts.whole.surcharge = "5001"; }), ["surcharge"]);
  assert.deepEqual(wrong((d) => { d.cuts.whole.surcharge = "ten"; }), ["surcharge"]);
  assert.deepEqual(wrong((d) => { d.cuts.whole.leavesFrom = "80"; d.cuts.whole.leavesTo = "75"; }), ["leaves"]);
  assert.deepEqual(wrong((d) => { d.cuts.whole.leavesFrom = "90"; d.cuts.whole.leavesTo = "101"; }), ["leaves"]);
  assert.deepEqual(wrong((d) => { d.cuts.whole.leavesFrom = "0"; }), ["leaves"]);
  assert.deepEqual(wrong((d) => { d.cuts.whole.piecesFrom = "12"; d.cuts.whole.piecesTo = "501"; }), ["pieces"]);
  assert.deepEqual(wrong((d) => { d.sku = "has space"; }), ["sku"]);
  // What is wrong with a cut that is not offered is nobody's business.
  assert.deepEqual(wrong((d) => { d.cuts.fillet.leavesFrom = "500"; }), []);
});

test("a fish cannot be shown as in stock with less than one smallest order of it", () => {
  assert.deepEqual(problemsOf(filled((d) => { d.stock = "0.25"; })), ["needs-stock"]);
  assert.deepEqual(problemsOf(filled((d) => { d.stock = "0.5"; })), []);
  assert.deepEqual(problemsOf(filled((d) => { d.stock = ""; d.status = "out_of_stock"; })), []);
  assert.deepEqual(problemsOf(filled((d) => { d.stock = "0"; d.status = "hidden"; })), []);
});

test("a deal has to be a price, and below the price", () => {
  const withDeal = (price: string) => filled((d) => { d.deal = { on: true, price, until: "today" }; });
  assert.deepEqual(problemsOf(withDeal("")), ["deal-price"]);
  assert.deepEqual(problemsOf(withDeal("320")), ["deal-not-below"]);
  assert.deepEqual(problemsOf(withDeal("400")), ["deal-not-below"]);
  assert.deepEqual(problemsOf(withDeal("280")), []);
  assert.deepEqual(bodyOf(withDeal("280"), "2026-12-24T15:30:00.000Z").deal, { price_per_kg_paise: 28000, ends_at: "2026-12-24T15:30:00.000Z" });
});

test("a listing comes back into the form as it was typed, and a kept deal is not sent again", () => {
  const item: Schemas["Item"] = {
    id: "1",
    fish: { id: "f", slug: "rohu", names: { en: "Rohu", bn: "রুই" }, category: "freshwater", habitat: "pond" },
    sku: "RH-01",
    names_override: null,
    price_per_kg_paise: 32000,
    deal: { price_per_kg_paise: 28000, ends_at: "2026-12-24T15:30:00Z" },
    stock_grams: 2500,
    stocked_at: null,
    status: "sold_out",
    min_order_grams: 250,
    step_grams: 50,
    grade: null,
    tags: [],
    cuts: [
      { code: "bengali_cut", surcharge_per_kg_paise: 2000, after_cut_percent: { min: 75, max: 80 }, pieces_per_kg: null },
      { code: "fillet", surcharge_per_kg_paise: 0, after_cut_percent: null, pieces_per_kg: null },
    ],
    created_at: "2026-12-01T00:00:00Z",
    updated_at: "2026-12-01T00:00:00Z",
  };
  const draft = draftOf(item, NOW);
  assert.deepEqual([draft.price, draft.stock, draft.minGrams, draft.stepGrams, draft.status, draft.sku], ["320", "2.5", 250, 50, "out_of_stock", "RH-01"]);
  assert.equal(draft.cuts.whole.offered, false);
  assert.deepEqual(draft.cuts.bengali_cut, { offered: true, surcharge: "20", leavesFrom: "75", leavesTo: "80", piecesFrom: "", piecesTo: "" });
  assert.deepEqual(draft.deal, { on: true, price: "280", until: "keep" });
  assert.deepEqual(problemsOf(draft), []);
  // Kept as it is: the deal is left out of what is sent, so the API does not touch it.
  assert.equal("deal" in bodyOf(draft, "unused"), false);
  // Switched off: sent as null, which ends it.
  assert.equal(bodyOf({ ...draft, deal: { ...draft.deal, on: false } }, "unused").deal, null);
  // A deal that has run out is not carried into the form.
  assert.equal(draftOf(item, Date.parse("2026-12-24T15:30:00Z")).deal.on, false);
});

test("a deal ends at the shop's closing time", () => {
  assert.equal(dealEnd("today", week, NOW), "2026-12-24T15:30:00.000Z"); // nine tonight
  assert.equal(dealEnd("three", week, NOW), "2026-12-26T15:30:00.000Z");
  assert.equal(dealEnd("week", week, NOW), "2026-12-30T15:30:00.000Z");
  // Within the hour before closing, and after it, "today" is tomorrow.
  assert.equal(dealEnd("today", week, Date.parse("2026-12-24T14:29:00Z")), "2026-12-24T15:30:00.000Z");
  assert.equal(dealEnd("today", week, Date.parse("2026-12-24T14:31:00Z")), "2026-12-25T15:30:00.000Z");
  assert.equal(dealEnd("today", week, Date.parse("2026-12-24T17:00:00Z")), "2026-12-25T15:30:00.000Z");
  // Half past midnight in India is already Friday there, though still Thursday in UTC.
  assert.equal(dealEnd("today", week, Date.parse("2026-12-24T19:00:00Z")), "2026-12-25T15:30:00.000Z");
  // A day the shop is shut, or has given no hours for, ends at nine.
  const shutThursdays = week.map((h) => (h.weekday === 4 ? { ...h, closed: true } : h));
  assert.equal(dealEnd("today", shutThursdays, NOW), "2026-12-24T15:30:00.000Z");
  const early = week.map((h) => ({ ...h, closes: "13:00:00" }));
  assert.equal(dealEnd("today", early, NOW), "2026-12-24T07:30:00.000Z");
  assert.equal(dealEnd("today", [], NOW), "2026-12-24T15:30:00.000Z");
});
