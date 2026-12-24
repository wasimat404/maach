import type { Schemas } from "@maach/api-client";

// A shop's own listings, as its Products screen sorts and sifts them. The
// shop has a few dozen at most, so the whole list is on the phone and all of
// this is done there, at once, with no request per keystroke.

export type Listing = Schemas["Item"];

/** The chips above the list. */
export type Shelf = "all" | "active" | "out" | "hidden";
export type ListingSort = "recent" | "name" | "price" | "stock";

/**
 * Which chip a listing is under. "Out of stock" is both the shop saying so
 * and the last of it having been sold: to the shopkeeper it is one thing, a
 * fish there is none of.
 */
export function shelfOf(item: Pick<Listing, "status">): Exclude<Shelf, "all"> {
  switch (item.status) {
    case "in_stock":
      return "active";
    case "hidden":
      return "hidden";
    default:
      return "out";
  }
}

/** How many listings each chip holds. */
export function countByShelf(items: readonly Pick<Listing, "status">[]): Record<Shelf, number> {
  const counts: Record<Shelf, number> = { all: items.length, active: 0, out: 0, hidden: 0 };
  for (const item of items) {
    counts[shelfOf(item)] += 1;
  }
  return counts;
}

/** What the shop calls the fish: its own name for it where it has given one. */
export function namesOf(item: Pick<Listing, "names_override" | "fish">): Schemas["Names"] {
  return item.names_override ?? item.fish.names;
}

/**
 * Whether a listing answers to what was typed: part of its name in any
 * language, or of its SKU, whatever the case. Nothing typed matches everything.
 */
export function matches(item: Pick<Listing, "names_override" | "fish" | "sku">, typed: string): boolean {
  const wanted = typed.trim().toLowerCase();
  if (wanted === "") {
    return true;
  }
  const names = namesOf(item);
  return [names.en, names.bn, names.hi, item.fish.names.en, item.sku].some((text) => text?.toLowerCase().includes(wanted));
}

/**
 * The percentage a listing is marked down by today, or null if it has no
 * deal running at the given moment.
 */
export function markedDown(item: Pick<Listing, "deal" | "price_per_kg_paise">, now: number): number | null {
  if (!item.deal || new Date(item.deal.ends_at).getTime() <= now) {
    return null;
  }
  return Math.round((1 - item.deal.price_per_kg_paise / item.price_per_kg_paise) * 100);
}

/**
 * The listings under one chip that answer to what was typed, in the order
 * asked for. `nameOf` gives a listing's name in the language on screen, which
 * is the one "by name" must sort in.
 */
export function arrange<T extends Listing>(
  items: readonly T[],
  want: { shelf: Shelf; typed: string; sort: ListingSort },
  nameOf: (item: T) => string,
): T[] {
  const kept = items.filter((item) => (want.shelf === "all" || shelfOf(item) === want.shelf) && matches(item, want.typed));
  switch (want.sort) {
    case "name":
      return kept.sort((a, b) => nameOf(a).localeCompare(nameOf(b)));
    case "price":
      return kept.sort((a, b) => a.price_per_kg_paise - b.price_per_kg_paise);
    case "stock":
      // Least first: what is running out is what the shopkeeper came to see.
      return kept.sort((a, b) => a.stock_grams - b.stock_grams);
    default:
      return kept.sort((a, b) => b.created_at.localeCompare(a.created_at));
  }
}
