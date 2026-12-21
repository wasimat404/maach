// The cart: what the customer means to buy, kept in this browser until they
// order it.
//
// A cart belongs to one store, because an order does. It holds only what the
// customer chose (which listing, which cut, how much) and enough of the names
// to draw itself. It holds no prices: the server prices the cart every time it
// is shown, from the store's listings as they are at that moment.
import type { Schemas } from "@maach/api-client";

export interface CartLine {
  itemId: string;
  cutCode: Schemas["CutCode"];
  grams: number;
  /** For display while the server's quote is loading, and if it fails. */
  names: Schemas["Names"];
  cutNames: Schemas["Names"];
  /** The listing's own rules, so the cart can step a weight without asking. */
  minGrams: number;
  stepGrams: number;
}

export interface Cart {
  store: { id: string; slug: string; name: string };
  lines: CartLine[];
}

const STORAGE_KEY = "maach.cart";

// Cached because useSyncExternalStore compares snapshots by identity.
let cart: Cart | null | undefined;
const listeners = new Set<() => void>();

function isCart(value: unknown): value is Cart {
  if (typeof value !== "object" || value === null) {
    return false;
  }
  const c = value as { store?: { id?: unknown; slug?: unknown; name?: unknown }; lines?: unknown };
  return (
    typeof c.store?.id === "string" &&
    typeof c.store.slug === "string" &&
    typeof c.store.name === "string" &&
    Array.isArray(c.lines) &&
    c.lines.every(
      (l: Partial<CartLine>) =>
        typeof l.itemId === "string" &&
        typeof l.cutCode === "string" &&
        Number.isInteger(l.grams) &&
        Number.isInteger(l.minGrams) &&
        Number.isInteger(l.stepGrams) &&
        hasEnglishName(l.names) &&
        hasEnglishName(l.cutNames),
    )
  );
}

// Names are shown on every screen the cart appears on, so a stored cart whose
// names are missing or null is not a cart: reading one would break them all.
function hasEnglishName(names: unknown): boolean {
  return typeof names === "object" && names !== null && typeof (names as { en?: unknown }).en === "string";
}

function read(): Cart | null {
  try {
    const raw = window.localStorage.getItem(STORAGE_KEY);
    const parsed: unknown = raw ? JSON.parse(raw) : null;
    return isCart(parsed) && parsed.lines.length > 0 ? parsed : null;
  } catch {
    return null;
  }
}

function write(next: Cart | null) {
  cart = next && next.lines.length > 0 ? next : null;
  try {
    if (cart) {
      window.localStorage.setItem(STORAGE_KEY, JSON.stringify(cart));
    } else {
      window.localStorage.removeItem(STORAGE_KEY);
    }
  } catch {
    // Without storage the cart still holds for this visit.
  }
  for (const listener of listeners) {
    listener();
  }
}

export function getCart(): Cart | null {
  if (cart === undefined) {
    cart = read();
  }
  return cart;
}

/** The server cannot see the browser's cart; it renders as if there were none. */
export function getServerCart(): Cart | null {
  return null;
}

export function subscribeToCart(listener: () => void): () => void {
  listeners.add(listener);
  const onStorage = (event: StorageEvent) => {
    if (event.key === STORAGE_KEY) {
      cart = read();
      listener();
    }
  };
  window.addEventListener("storage", onStorage);
  return () => {
    listeners.delete(listener);
    window.removeEventListener("storage", onStorage);
  };
}

/** Whether adding from this store would mean giving up a cart from another. */
export function belongsToAnotherStore(storeId: string): boolean {
  const current = getCart();
  return current !== null && current.store.id !== storeId;
}

/**
 * Puts a weight of an item in a cut into the cart. The same item in the same
 * cut is one line, so adding it again adds to the weight. A cart from another
 * store is replaced; callers ask the customer first (belongsToAnotherStore).
 */
export function addToCart(store: Cart["store"], line: CartLine) {
  const current = getCart();
  const lines = current && current.store.id === store.id ? [...current.lines] : [];
  const same = lines.find((l) => l.itemId === line.itemId && l.cutCode === line.cutCode);
  if (same) {
    write({ store, lines: lines.map((l) => (l === same ? { ...line, grams: same.grams + line.grams } : l)) });
  } else {
    write({ store, lines: [...lines, line] });
  }
}

/** Sets a line's weight. Below the item's minimum, the line is removed. */
export function setLineGrams(itemId: string, cutCode: string, grams: number) {
  const current = getCart();
  if (!current) {
    return;
  }
  const lines = current.lines
    .map((l) => (l.itemId === itemId && l.cutCode === cutCode ? { ...l, grams } : l))
    .filter((l) => l.grams >= l.minGrams);
  write({ ...current, lines });
}

export function clearCart() {
  write(null);
}

/** Makes the cart exactly these lines from this store, in place of whatever it held. */
export function replaceCart(store: Cart["store"], lines: CartLine[]) {
  write(lines.length > 0 ? { store, lines } : null);
}

/** The cart as the API wants it. */
export function cartLines(c: Cart): Schemas["CartLine"][] {
  return c.lines.map((l) => ({
    vendor_item_id: l.itemId,
    cut_code: l.cutCode,
    quantity_grams: l.grams,
  }));
}
