import type { Schemas } from "@maach/api-client";

// An order as the shop works on it: which pile it is in, what the shop does
// to it next, and how long a new one has before it is declined for the shop.

type Status = Schemas["OrderStatus"];

/**
 * The piles the shop's orders are sorted into. Three follow an order's life:
 * new, in hand, done. The fourth cuts across "done": delivered orders whose
 * cash the shop has not yet said it took, which is work still to do.
 */
export type Pile = "new" | "in-hand" | "cash" | "done";

/** The statuses in each pile, as the API's list is asked for them. */
export const PILES: Record<Pile, readonly Status[]> = {
  new: ["placed"],
  "in-hand": ["accepted", "preparing", "ready_for_pickup", "out_for_delivery"],
  cash: ["delivered"],
  done: ["delivered", "declined", "cancelled"],
};

/** What the API's list is asked for to fill a pile. */
export function pileQuery(pile: Pile): { status: Status[]; payment?: "cod_due" } {
  return pile === "cash" ? { status: [...PILES.cash], payment: "cod_due" } : { status: [...PILES[pile]] };
}

/** The pile a link names (?pile=cash), or "new" for anything else. */
export function pileNamed(name: string | undefined): Pile {
  return name !== undefined && Object.hasOwn(PILES, name) ? (name as Pile) : "new";
}

/** The steps a shop takes an order through, by the last word of each route under /v1/vendor/orders/{id}/. */
export type Step = "accept" | "preparing" | "ready" | "out-for-delivery" | "delivered";

/**
 * What the shop does next to an order in a status: one thing, or nothing
 * once it has arrived or fallen through. Declining is the other thing a shop
 * can do to a new order, and is asked for separately because it needs a reason.
 */
export function nextStep(status: Status): Step | null {
  switch (status) {
    case "placed":
      return "accept";
    case "accepted":
      return "preparing";
    case "preparing":
      return "ready";
    case "ready_for_pickup":
      return "out-for-delivery";
    case "out_for_delivery":
      return "delivered";
    default:
      return null;
  }
}

/** How long a shop has to answer a new order (orders.VendorTimeout in the API). */
export const ANSWER_WITHIN_MS = 10 * 60_000;

/**
 * The whole minutes a new order has left before it is declined on the shop's
 * behalf, never less than nothing. A minute that has begun counts as gone:
 * "2 min left" must not turn out to have been one.
 */
export function minutesToAnswer(placedAt: string, now: number): number {
  return Math.max(0, Math.floor((new Date(placedAt).getTime() + ANSWER_WITHIN_MS - now) / 60_000));
}
