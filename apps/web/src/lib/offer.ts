import type { Schemas } from "@maach/api-client";

import { amount } from "@/lib/format";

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
  /** What the pack costs, fish and cutting together, in paise. */
  pricePaise: number;
}

function starterPack(item: Item): Pack | null {
  const cut = item.cuts[0];
  if (!cut) {
    return null;
  }
  const grams = item.min_order_grams;
  return {
    cut,
    grams,
    pricePaise: amount(grams, item.price_per_kg_paise) + amount(grams, cut.surcharge_per_kg_paise),
  };
}

export { starterPack };
export type { Pack };
