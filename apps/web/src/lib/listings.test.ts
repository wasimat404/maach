import assert from "node:assert/strict";
import { test } from "node:test";

import { arrange, countByShelf, markedDown, matches, shelfOf, type Listing } from "./listings.ts";

function listing(slug: string, over: Partial<Listing> = {}): Listing {
  return {
    id: slug,
    fish: { id: slug, slug, names: { en: slug[0]?.toUpperCase() + slug.slice(1), bn: "মাছ" }, category: "freshwater", habitat: "pond" },
    sku: null,
    names_override: null,
    price_per_kg_paise: 30000,
    deal: null,
    stock_grams: 5000,
    stocked_at: null,
    status: "in_stock",
    min_order_grams: 500,
    step_grams: 250,
    grade: null,
    tags: [],
    cuts: [{ code: "whole", surcharge_per_kg_paise: 0, after_cut_percent: null, pieces_per_kg: null }],
    created_at: "2026-12-01T00:00:00Z",
    updated_at: "2026-12-01T00:00:00Z",
    ...over,
  };
}

const rohu = listing("rohu", { created_at: "2026-12-03T00:00:00Z", price_per_kg_paise: 32000, stock_grams: 24000, sku: "RH-01" });
const pomfret = listing("pomfret", { created_at: "2026-12-02T00:00:00Z", price_per_kg_paise: 90000, stock_grams: 0, status: "sold_out" });
const ilish = listing("ilish", { created_at: "2026-12-05T00:00:00Z", price_per_kg_paise: 180000, stock_grams: 3000, names_override: { en: "Padma Ilish", bn: "পদ্মার ইলিশ" } });
const koi = listing("koi", { created_at: "2026-12-04T00:00:00Z", price_per_kg_paise: 60000, stock_grams: 0, status: "out_of_stock" });
const magur = listing("magur", { status: "hidden", stock_grams: 2000 });
const all = [rohu, pomfret, ilish, koi, magur];
const english = (item: Listing) => (item.names_override ?? item.fish.names).en;
const slugs = (items: Listing[]) => items.map((item) => item.id);

test("a listing sold out and one marked out of stock are under the same chip", () => {
  assert.equal(shelfOf(rohu), "active");
  assert.equal(shelfOf(pomfret), "out");
  assert.equal(shelfOf(koi), "out");
  assert.equal(shelfOf(magur), "hidden");
  assert.deepEqual(countByShelf(all), { all: 5, active: 2, out: 2, hidden: 1 });
  assert.deepEqual(countByShelf([]), { all: 0, active: 0, out: 0, hidden: 0 });
});

test("search looks in the shop's own name, the fish's name in any language, and the SKU", () => {
  assert.ok(matches(rohu, "roh"));
  assert.ok(matches(rohu, "  ROHU "));
  assert.ok(matches(rohu, "rh-0"));
  assert.ok(matches(ilish, "padma"));
  assert.ok(matches(ilish, "ilish"), "the catalogue's name still finds it under the shop's own");
  assert.ok(matches(ilish, "পদ্মা"));
  assert.ok(matches(rohu, ""));
  assert.ok(!matches(rohu, "katla"));
  assert.ok(!matches(pomfret, "rh-01"));
});

test("the list is the chip's listings that match, in the order asked for", () => {
  assert.deepEqual(slugs(arrange(all, { shelf: "all", typed: "", sort: "recent" }, english)), ["ilish", "koi", "rohu", "pomfret", "magur"]);
  assert.deepEqual(slugs(arrange(all, { shelf: "all", typed: "", sort: "name" }, english)), ["koi", "magur", "ilish", "pomfret", "rohu"]);
  assert.deepEqual(slugs(arrange(all, { shelf: "all", typed: "", sort: "price" }, english)), ["magur", "rohu", "koi", "pomfret", "ilish"]);
  assert.deepEqual(slugs(arrange(all, { shelf: "active", typed: "", sort: "stock" }, english)), ["ilish", "rohu"]);
  assert.deepEqual(slugs(arrange(all, { shelf: "out", typed: "", sort: "recent" }, english)), ["koi", "pomfret"]);
  assert.deepEqual(slugs(arrange(all, { shelf: "out", typed: "pom", sort: "recent" }, english)), ["pomfret"]);
  assert.deepEqual(slugs(arrange(all, { shelf: "hidden", typed: "rohu", sort: "recent" }, english)), []);
  // The list given is left as it was.
  assert.deepEqual(slugs(all), ["rohu", "pomfret", "ilish", "koi", "magur"]);
});

test("a deal counts only while it runs", () => {
  const now = Date.parse("2026-12-24T10:00:00Z");
  const onDeal = listing("pabda", { price_per_kg_paise: 65000, deal: { price_per_kg_paise: 55200, ends_at: "2026-12-24T15:30:00Z" } });
  assert.equal(markedDown(onDeal, now), 15);
  assert.equal(markedDown(onDeal, Date.parse("2026-12-24T15:30:00Z")), null);
  assert.equal(markedDown(rohu, now), null);
});
