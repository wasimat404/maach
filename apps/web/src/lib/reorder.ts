// Ordering the same again: turning a past order back into a cart.
//
// An order records what was bought; the shop's page says what can be bought
// now. Between the two a fish may have sold out, lost a cut, or changed the
// weights it is sold in, so each line is checked against today's listing and
// the customer is told about any that did not make it.

import type { Schemas } from "@maach/api-client";

import type { CartLine } from "@/lib/cart";

type Order = Schemas["Order"];
type Item = Schemas["ShopItem"];
type Names = Order["items"][number]["names"];

interface Reorder {
  /** What can go in the cart. */
  lines: CartLine[];
  /**
   * The fish that cannot, by the names they had on the order: in each
   * language the order has, for the screen to show in the customer's.
   */
  missing: Names[];
}

/**
 * The largest weight the shop sells that is no more than `wanted` and no more
 * than `left`: on the listing's grid of minimum plus whole steps. Zero when
 * even the minimum is too much.
 */
function sellable(wanted: number, left: number, item: Item): number {
  const most = Math.min(wanted, left);
  if (most < item.min_order_grams) {
    return 0;
  }
  const steps = Math.floor((most - item.min_order_grams) / item.step_grams);
  return item.min_order_grams + steps * item.step_grams;
}

/**
 * Works out the cart that repeats an order, from the shop's listings as they
 * are now. A line is kept at its old weight where the shop still has that
 * much, and at the most it has otherwise; two cuts of one fish share its stock.
 */
function planReorder(order: Order, items: Item[]): Reorder {
  const listed = new Map(items.map((item) => [item.id, item]));
  const left = new Map(items.map((item) => [item.id, item.available ? item.available_grams : 0]));
  const plan: Reorder = { lines: [], missing: [] };

  for (const line of order.items) {
    const item = listed.get(line.vendor_item_id);
    const cut = item?.cuts.find((c) => c.code === line.cut_code);
    const grams = item && cut ? sellable(line.quantity_grams, left.get(item.id) ?? 0, item) : 0;
    if (!item || !cut || grams === 0) {
      plan.missing.push(line.names);
      continue;
    }
    left.set(item.id, (left.get(item.id) ?? 0) - grams);
    plan.lines.push({
      itemId: item.id,
      cutCode: cut.code,
      grams,
      names: item.names,
      cutNames: cut.names,
      minGrams: item.min_order_grams,
      stepGrams: item.step_grams,
    });
  }
  return plan;
}

export { planReorder };
export type { Reorder };
