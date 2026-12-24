import type { Schemas } from "@maach/api-client";

// A relative path with its extension, so that Node can run this file's tests
// without the bundler's "@/" alias.
import { amount } from "./format.ts";

type Item = Schemas["ShopItem"];

/**
 * The pack a fish is offered in when it is shown as one tile with one price:
 * its first cut (the catalogue lists the plainest first) at the smallest weight
 * the shop sells. Someone who wants another cut or more of it chooses on the
 * shop's page.
 */
interface Pack {
  cut: Item["cuts"][number];
  grams: number;
  /** What the pack costs today, fish and cutting together, in paise. */
  pricePaise: number;
  /** What it costs on a day without the deal; null when there is no deal on. */
  usualPaise: number | null;
}

/**
 * The deal running on an item, or null. The API leaves out a deal that has
 * ended, but a list may sit on the screen past a deal's end, so the time is
 * checked again here. What is charged is the server's sum at the cart either way.
 */
function dealOn(item: Item, now: number = Date.now()): NonNullable<Item["deal"]> | null {
  return item.deal && Date.parse(item.deal.ends_at) > now ? item.deal : null;
}

/** What a kilogram costs today, in paise: the deal's price while one is running. */
function payPerKg(item: Item, now?: number): number {
  return dealOn(item, now)?.price_per_kg_paise ?? item.price_per_kg_paise;
}

/**
 * How far below the usual price a deal is, in whole percent, rounded down so
 * the label never promises more than the price gives. Null with no deal, and
 * for one of under a percent, which is not worth a label.
 */
function percentOff(item: Item, now?: number): number | null {
  const deal = dealOn(item, now);
  if (!deal) {
    return null;
  }
  const percent = Math.floor((100 * (item.price_per_kg_paise - deal.price_per_kg_paise)) / item.price_per_kg_paise);
  return percent >= 1 ? percent : null;
}

function starterPack(item: Item, now?: number): Pack | null {
  const cut = item.cuts[0];
  if (!cut) {
    return null;
  }
  const grams = item.min_order_grams;
  const cutting = amount(grams, cut.surcharge_per_kg_paise);
  return {
    cut,
    grams,
    pricePaise: amount(grams, payPerKg(item, now)) + cutting,
    usualPaise: dealOn(item, now) ? amount(grams, item.price_per_kg_paise) + cutting : null,
  };
}

/**
 * The pack a customer took last time, if the shop still sells the fish that
 * way: the same cut, and the same weight where that is still a weight the
 * shop sells and has. Null when it does not, so the caller can fall back to
 * the starter pack. It is for "buy again", where the point is not to choose
 * the cut a second time.
 */
function packAsBefore(item: Item, cutCode: string, grams: number, now?: number): Pack | null {
  const cut = item.cuts.find((offered) => offered.code === cutCode);
  const sold = grams >= item.min_order_grams && (grams - item.min_order_grams) % item.step_grams === 0;
  if (!cut || !sold || !item.available || grams > item.available_grams) {
    return null;
  }
  const cutting = amount(grams, cut.surcharge_per_kg_paise);
  return {
    cut,
    grams,
    pricePaise: amount(grams, payPerKg(item, now)) + cutting,
    usualPaise: dealOn(item, now) ? amount(grams, item.price_per_kg_paise) + cutting : null,
  };
}

/**
 * A pack at another weight: the same fish in the same cut, priced for grams.
 * A tile whose fish is in the cart shows what the cart holds of it, not the
 * pack it started from.
 */
function packAt(item: Item, pack: Pack, grams: number, now?: number): Pack {
  const cutting = amount(grams, pack.cut.surcharge_per_kg_paise);
  return {
    cut: pack.cut,
    grams,
    pricePaise: amount(grams, payPerKg(item, now)) + cutting,
    usualPaise: dealOn(item, now) ? amount(grams, item.price_per_kg_paise) + cutting : null,
  };
}

export { dealOn, packAsBefore, packAt, payPerKg, percentOff, starterPack };
export type { Pack };
