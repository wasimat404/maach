import type { Schemas } from "@maach/api-client";

// A listing as the shopkeeper's form holds it, and the way between that and
// what the API takes. The form holds what was typed, as typed: rupees and
// kilograms, in text boxes that may be empty or half-filled. The API takes
// paise and grams. Everything that turns one into the other, and everything
// that can be wrong with a form before it is sent, is here and tested, so
// that the screen itself only draws.

type Listing = Schemas["Item"];
export type CutCode = Schemas["CutCode"];
export type ListingStatus = "in_stock" | "out_of_stock" | "hidden";

/** The cuts in the order a counter offers them, which is the catalogue's. */
export const CUTS: readonly CutCode[] = ["whole", "cleaned", "bengali_cut", "curry_cut", "steaks", "fillet"];

/** The smallest orders and the steps a shop can choose between, in grams. */
export const MINIMUMS: readonly number[] = [250, 500, 1000, 2000];
export const STEPS: readonly number[] = [50, 100, 250, 500, 1000];

/** How long a deal set from the form runs: to closing time today, or on the third or seventh day. */
export type DealUntil = "keep" | "today" | "three" | "week";

export interface CutDraft {
  offered: boolean;
  /** The cutting charge in whole rupees a kilogram; empty for none. */
  surcharge: string;
  /** What the cut leaves of the weight, in per cent, as a range; both empty for unsaid. */
  leavesFrom: string;
  leavesTo: string;
  /** How many pieces a kilogram makes, as a range; both empty for unsaid. */
  piecesFrom: string;
  piecesTo: string;
}

export interface ListingDraft {
  /** Rupees a kilogram. */
  price: string;
  /** Kilograms in stock; may have a decimal point. */
  stock: string;
  minGrams: number;
  stepGrams: number;
  status: ListingStatus;
  cuts: Record<CutCode, CutDraft>;
  deal: { on: boolean; price: string; until: DealUntil };
  sku: string;
}

const NO_CUT: CutDraft = { offered: false, surcharge: "", leavesFrom: "", leavesTo: "", piecesFrom: "", piecesTo: "" };

/** A form for a fish not yet listed: sold whole, from half a kilogram, by the quarter. */
export function emptyDraft(): ListingDraft {
  const cuts = Object.fromEntries(CUTS.map((code) => [code, { ...NO_CUT }])) as Record<CutCode, CutDraft>;
  cuts.whole.offered = true;
  return { price: "", stock: "", minGrams: 500, stepGrams: 250, status: "in_stock", cuts, deal: { on: false, price: "", until: "today" }, sku: "" };
}

/** Kilograms as a shopkeeper would type them: 24, 2.5, 0.75. */
function kilograms(grams: number): string {
  return String(grams / 1000);
}

/** The form for a listing that exists. A deal that has run out is not carried over. */
export function draftOf(item: Listing, now: number): ListingDraft {
  const draft = emptyDraft();
  draft.price = String(item.price_per_kg_paise / 100);
  draft.stock = kilograms(item.stock_grams);
  draft.minGrams = item.min_order_grams;
  draft.stepGrams = item.step_grams;
  // "Sold out" is the API's word for the last of it having gone; in the form it is out of stock.
  draft.status = item.status === "sold_out" ? "out_of_stock" : item.status;
  draft.sku = item.sku ?? "";
  draft.cuts.whole.offered = false;
  for (const cut of item.cuts) {
    draft.cuts[cut.code] = {
      offered: true,
      surcharge: cut.surcharge_per_kg_paise > 0 ? String(cut.surcharge_per_kg_paise / 100) : "",
      leavesFrom: cut.after_cut_percent ? String(cut.after_cut_percent.min) : "",
      leavesTo: cut.after_cut_percent ? String(cut.after_cut_percent.max) : "",
      piecesFrom: cut.pieces_per_kg ? String(cut.pieces_per_kg.min) : "",
      piecesTo: cut.pieces_per_kg ? String(cut.pieces_per_kg.max) : "",
    };
  }
  if (item.deal && new Date(item.deal.ends_at).getTime() > now) {
    draft.deal = { on: true, price: String(item.deal.price_per_kg_paise / 100), until: "keep" };
  }
  return draft;
}

/** A whole number typed into a box, or null if it is not one. */
function whole(text: string): number | null {
  return /^[0-9]{1,7}$/.test(text.trim()) ? Number(text.trim()) : null;
}

/** Kilograms typed into a box, as grams, or null if it is not a weight. Up to three decimals: a gram. */
export function gramsTyped(text: string): number | null {
  return /^[0-9]{1,4}(\.[0-9]{1,3})?$/.test(text.trim()) ? Math.round(Number(text.trim()) * 1000) : null;
}

/**
 * A range typed into two boxes. Both empty is "not said" (null); both whole
 * numbers running upwards within the limits is the range; anything else is
 * wrong ("bad"). One box filled alone copies itself to the other: a shop that
 * says "leaves 75 per cent" means 75 to 75.
 */
function range(from: string, to: string, least: number, most: number): { min: number; max: number } | null | "bad" {
  if (from.trim() === "" && to.trim() === "") {
    return null;
  }
  const low = whole(from.trim() === "" ? to : from);
  const high = whole(to.trim() === "" ? from : to);
  if (low === null || high === null || low < least || high > most || low > high) {
    return "bad";
  }
  return { min: low, max: high };
}

/** What can be wrong with a form before it is sent. Each has a sentence in the dictionary. */
export type ListingProblem =
  | "price"
  | "stock"
  | "no-cut"
  | "surcharge"
  | "leaves"
  | "pieces"
  | "needs-stock"
  | "deal-price"
  | "deal-not-below"
  | "sku";

/** Everything wrong with the form, in the order the form is read; empty when it can be sent. */
export function problemsOf(draft: ListingDraft): ListingProblem[] {
  const problems: ListingProblem[] = [];
  const price = whole(draft.price);
  if (price === null || price < 1 || price > 50_000) {
    problems.push("price");
  }
  const stock = gramsTyped(draft.stock === "" ? "0" : draft.stock);
  if (stock === null || stock > 2_000_000) {
    problems.push("stock");
  }
  const offered = CUTS.filter((code) => draft.cuts[code].offered);
  if (offered.length === 0) {
    problems.push("no-cut");
  }
  if (offered.some((code) => draft.cuts[code].surcharge.trim() !== "" && (whole(draft.cuts[code].surcharge) ?? 5001) > 5000)) {
    problems.push("surcharge");
  }
  if (offered.some((code) => range(draft.cuts[code].leavesFrom, draft.cuts[code].leavesTo, 1, 100) === "bad")) {
    problems.push("leaves");
  }
  if (offered.some((code) => range(draft.cuts[code].piecesFrom, draft.cuts[code].piecesTo, 1, 500) === "bad")) {
    problems.push("pieces");
  }
  // The API will not show a fish as in stock that nobody could order the least of.
  if (draft.status === "in_stock" && stock !== null && stock < draft.minGrams) {
    problems.push("needs-stock");
  }
  if (draft.deal.on) {
    const deal = whole(draft.deal.price);
    if (deal === null || deal < 1) {
      problems.push("deal-price");
    } else if (price !== null && deal >= price) {
      problems.push("deal-not-below");
    }
  }
  if (draft.sku.trim() !== "" && !/^[A-Za-z0-9][A-Za-z0-9._-]{0,31}$/.test(draft.sku.trim())) {
    problems.push("sku");
  }
  return problems;
}

/**
 * A listing's details as the API takes them: everything a new listing needs
 * but its fish, and what a change to one may carry. `deal` is null to end a
 * deal and left out to leave one alone, which only a change can mean.
 */
export type ListingBody = Omit<Schemas["NewItem"], "fish_id" | "deal"> & { deal?: Schemas["Deal"] | null };

/**
 * The form as the API takes a listing's details, for a form with no problems.
 * `dealEndsAt` is when a deal set or changed now would end; it is not used
 * when the deal is off or is being kept as it is.
 */
export function bodyOf(draft: ListingDraft, dealEndsAt: string): ListingBody {
  const cuts = CUTS.filter((code) => draft.cuts[code].offered).map((code) => {
    const cut = draft.cuts[code];
    const leaves = range(cut.leavesFrom, cut.leavesTo, 1, 100);
    const pieces = range(cut.piecesFrom, cut.piecesTo, 1, 500);
    return {
      code,
      surcharge_per_kg_paise: (whole(cut.surcharge) ?? 0) * 100,
      ...(leaves && leaves !== "bad" ? { after_cut_percent: leaves } : {}),
      ...(pieces && pieces !== "bad" ? { pieces_per_kg: pieces } : {}),
    };
  });
  const body: ListingBody = {
    price_per_kg_paise: (whole(draft.price) ?? 0) * 100,
    stock_grams: gramsTyped(draft.stock === "" ? "0" : draft.stock) ?? 0,
    min_order_grams: draft.minGrams,
    step_grams: draft.stepGrams,
    status: draft.status,
    sku: draft.sku.trim() === "" ? null : draft.sku.trim(),
    cuts,
  };
  if (!draft.deal.on) {
    // Sent as null, which ends a deal that is running and is nothing to a listing without one.
    body.deal = null;
  } else if (draft.deal.until !== "keep") {
    body.deal = { price_per_kg_paise: (whole(draft.deal.price) ?? 0) * 100, ends_at: dealEndsAt };
  }
  return body;
}

type Hours = Schemas["StoreHours"];

/** A calendar day in India, as "2026-12-24", so many days after the one `now` falls on there. */
function indianDay(now: number, daysOn: number): { date: string; weekday: number } {
  // India keeps one time all year, five and a half hours ahead of UTC.
  const there = new Date(now + 5.5 * 3_600_000 + daysOn * 86_400_000);
  return { date: there.toISOString().slice(0, 10), weekday: there.getUTCDay() };
}

/** Closing time when a shop has not said one for the day. */
const USUAL_CLOSE = "21:00";

/**
 * When a deal set now would end: at the shop's closing time today, or on the
 * third or the seventh day counting today. "Today" after closing time, or
 * within the hour before it, means tomorrow: a deal with minutes left to run
 * is no deal.
 */
export function dealEnd(until: Exclude<DealUntil, "keep">, hours: readonly Hours[], now: number): string {
  const closing = (daysOn: number): string => {
    const day = indianDay(now, daysOn);
    const kept = hours.find((h) => h.weekday === day.weekday);
    const closes = kept && !kept.closed && kept.closes ? kept.closes.slice(0, 5) : USUAL_CLOSE;
    return new Date(`${day.date}T${closes}:00+05:30`).toISOString();
  };
  if (until === "three") {
    return closing(2);
  }
  if (until === "week") {
    return closing(6);
  }
  const tonight = closing(0);
  return new Date(tonight).getTime() - now < 3_600_000 ? closing(1) : tonight;
}
