// The name an order is placed under, kept where a reload cannot lose it.
//
// "Place order" sends a key with the order, and the API makes one order per
// key however many times the request arrives. That only protects a customer
// for as long as the app remembers the key. Kept in the screen's memory it
// was gone the moment the page reloaded or Android put the tab to sleep,
// which is exactly when a request has gone unanswered: the cart was still
// there, the next press sent a new key, and the customer had two orders.
//
// So the key is kept in the browser's storage, beside the cart, together
// with what it was for. Pressing the button again for the same order, on
// this visit or after a reload, sends the same key.

const STORAGE_KEY = "maach.order-attempt";

/**
 * How long a key goes on standing for "this order". Long enough to cover a
 * lost answer, a reload and a second press; short enough that the same cart
 * ordered again tomorrow is a new order and not yesterday's handed back.
 */
export const ATTEMPT_LIFE_MS = 10 * 60 * 1000;

/** What was being ordered, apart from the total it was expected to come to. */
export type AttemptOrder = {
  vendor_id: string;
  address_id: string;
  items: { vendor_item_id: string; cut_code: string; quantity_grams: number }[];
  payment_method: string;
  customer_note: string | null;
};

export type Attempt = { key: string; order: AttemptOrder; at: number };

/** Where the attempt is kept. The browser's localStorage, or a test's own. */
export type Keep = Pick<Storage, "getItem" | "setItem" | "removeItem">;

function same(a: AttemptOrder, b: AttemptOrder): boolean {
  return JSON.stringify(a) === JSON.stringify(b);
}

/** The attempt still standing at `now`, if there is one. */
export function standingAttempt(keep: Keep, now: number): Attempt | null {
  try {
    const raw = keep.getItem(STORAGE_KEY);
    if (!raw) {
      return null;
    }
    const kept = JSON.parse(raw) as Partial<Attempt>;
    if (typeof kept.key !== "string" || typeof kept.at !== "number" || !kept.order || !Array.isArray(kept.order.items)) {
      return null;
    }
    if (now - kept.at >= ATTEMPT_LIFE_MS || now < kept.at) {
      return null;
    }
    return kept as Attempt;
  } catch {
    // No storage, or something in it that is not ours: no attempt.
    return null;
  }
}

/**
 * The key to place `order` under at `now`: the one already standing for this
 * same order, or a new one from `newKey`, which is then kept in its place.
 */
export function keyFor(order: AttemptOrder, keep: Keep, now: number, newKey: () => string): string {
  const standing = standingAttempt(keep, now);
  if (standing && same(standing.order, order)) {
    return standing.key;
  }
  const attempt: Attempt = { key: newKey(), order, at: now };
  try {
    keep.setItem(STORAGE_KEY, JSON.stringify(attempt));
  } catch {
    // Without storage the key lasts as long as the page does, as it used to.
  }
  return attempt.key;
}

/** Called when the order has been placed: the attempt has done its work. */
export function forgetAttempt(keep: Keep) {
  try {
    keep.removeItem(STORAGE_KEY);
  } catch {
    // Nothing was kept.
  }
}

/**
 * Whether a standing attempt was for what is in the cart now: the same shop
 * and the same lines. The screen then puts back the address and the note it
 * was sent with, so that pressing the button again is that same order.
 */
export function attemptIsFor(attempt: Attempt, vendorId: string, items: AttemptOrder["items"]): boolean {
  return attempt.order.vendor_id === vendorId && JSON.stringify(attempt.order.items) === JSON.stringify(items);
}
