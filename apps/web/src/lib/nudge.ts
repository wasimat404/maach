// What a cart is short of: the shop's minimum order, or the amount above
// which the shop delivers free. Said while fish is still being added, so that
// neither comes as a surprise at the end.
import type { Schemas } from "@maach/api-client";

import type { CartLine } from "./cart.ts";
import { amount } from "./format.ts";
import { payPerKg } from "./offer.ts";

type Item = Schemas["ShopItem"];
type Terms = Pick<Schemas["Shop"], "min_order_paise" | "delivery_fee_paise" | "free_delivery_above_paise">;

/** What to tell someone about their cart, with the paise it is short by. */
export type Nudge =
  // Under the shop's minimum: the order cannot be placed yet.
  | { kind: "minimum"; morePaise: number }
  // Over the minimum, under the amount at which delivery is free.
  | { kind: "free-delivery"; morePaise: number }
  // Delivery was chargeable and no longer is.
  | { kind: "free-delivery-reached" };

/**
 * The value of the fish and cutting in a cart, worked out from a shop's
 * listings the way the API works it out (the same rounding, a deal counted).
 * Null if any line is of something the listings do not have, or in a cut it is
 * no longer offered in: then there is no figure worth showing.
 */
export function goodsPaise(lines: CartLine[], items: Item[], now?: number): number | null {
  let goods = 0;
  for (const line of lines) {
    const item = items.find((listed) => listed.id === line.itemId);
    const cut = item?.cuts.find((offered) => offered.code === line.cutCode);
    if (!item || !cut) {
      return null;
    }
    goods += amount(line.grams, payPerKg(item, now)) + amount(line.grams, cut.surcharge_per_kg_paise);
  }
  return goods;
}

/**
 * What a cart worth goods paise should be told, given the shop's terms. The
 * minimum comes first: until it is met there is no order to deliver, free or
 * otherwise. Null when there is nothing to say: a shop with no minimum that
 * delivers free anyway, or one that charges its fee on every order.
 */
export function nudgeFor(goods: number, shop: Terms): Nudge | null {
  if (goods < shop.min_order_paise) {
    return { kind: "minimum", morePaise: shop.min_order_paise - goods };
  }
  if (shop.delivery_fee_paise === 0 || shop.free_delivery_above_paise === null) {
    return null;
  }
  return goods < shop.free_delivery_above_paise
    ? { kind: "free-delivery", morePaise: shop.free_delivery_above_paise - goods }
    : { kind: "free-delivery-reached" };
}
