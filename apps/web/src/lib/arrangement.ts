// How a customer has arranged Explore: which water, which kind, which cut,
// what price, how well-rated a shop, what is special today, and in what order. It lives in the
// address bar, so a filtered list can be linked to, reloaded and gone back to.

import type { Schemas } from "@maach/api-client";

import type { OfferFilter, Sort } from "@/lib/use-offers";
import { KINDS, WATERS, type Category, type Habitat } from "@/photos";

type Cut = Schemas["CutCode"];

/**
 * What can be true of a fish today and not tomorrow: a shop has marked it
 * down, a shop took it in this morning, a shop has just started selling it.
 * In the address bar each is its own word set to 1.
 */
const TODAY = [
  { value: "deals", label: "On offer" },
  { value: "fresh", label: "Fresh today" },
  { value: "new", label: "New" },
] as const;

type Today = (typeof TODAY)[number]["value"];

interface Arrangement {
  /** Any of TODAY, in that order; a fish has to be all of those chosen. */
  today: Today[];
  habitat?: Habitat;
  /** A category other than plain fish: prawns, crab or dry fish. */
  kind?: Category;
  cut?: Cut;
  /** Rupees per kilogram, lowest then highest. Null is any price. */
  price: [number, number] | null;
  minRating?: number;
  sort: Sort;
}

const NOTHING: Arrangement = { today: [], price: null, sort: "relevance" };

/** The ends and the step of the price slider, in rupees per kilogram. */
const PRICE = { min: 100, max: 3000, step: 50 } as const;

const SORTS: readonly { value: Sort; label: string; short: string }[] = [
  { value: "relevance", label: "Recommended", short: "Sort" },
  { value: "price_asc", label: "Price: low to high", short: "Price: low" },
  { value: "price_desc", label: "Price: high to low", short: "Price: high" },
  { value: "rating", label: "Top-rated shops first", short: "Top rated" },
  { value: "distance", label: "Nearest shops first", short: "Nearest" },
  { value: "discount", label: "Biggest saving first", short: "Saving" },
  { value: "newest", label: "Newest first", short: "Newest" },
];

/** The cuts a shop may offer, in the catalogue's order, by their English names. */
const CUTS: readonly { value: Cut; label: string }[] = [
  { value: "whole", label: "Whole" },
  { value: "cleaned", label: "Cleaned" },
  { value: "bengali_cut", label: "Bengali cut" },
  { value: "curry_cut", label: "Curry cut" },
  { value: "steaks", label: "Steaks" },
  { value: "fillet", label: "Fillet" },
];

const RATINGS: readonly number[] = [4, 4.5];

const rupeesPlain = (value: number) => `₹${value.toLocaleString("en-IN")}`;

/** "₹200 – ₹500"; the top of the slider reads as "and above". */
function priceLabel([low, high]: [number, number]): string {
  return high >= PRICE.max ? `${rupeesPlain(low)} and above` : `${rupeesPlain(low)} – ${rupeesPlain(high)}`;
}

/**
 * Reads an arrangement out of the address bar. Anything that is not one of the
 * choices on offer is dropped, so a mistyped or stale link shows everything
 * rather than an error.
 */
function arrangementFrom(params: URLSearchParams): Arrangement {
  const one = <T extends string>(name: string, among: readonly { value: T }[]) =>
    among.find((option) => option.value === params.get(name))?.value;
  const whole = (name: string) => {
    const raw = params.get(name);
    return raw !== null && /^\d{1,5}$/.test(raw) ? Number(raw) : undefined;
  };
  const low = whole("min") ?? PRICE.min;
  const high = whole("max") ?? PRICE.max;
  const priced = (params.has("min") || params.has("max")) && low >= PRICE.min && high <= PRICE.max && low < high;
  const rating = Number(params.get("rating"));
  return {
    today: TODAY.filter((option) => params.get(option.value) === "1").map((option) => option.value),
    habitat: one("habitat", WATERS),
    kind: one("kind", KINDS),
    cut: one("cut", CUTS),
    price: priced ? [low, high] : null,
    minRating: RATINGS.includes(rating) ? rating : undefined,
    sort: one("sort", SORTS) ?? "relevance",
  };
}

/** Writes an arrangement and a search into the address bar's form. */
function toParams(arrangement: Arrangement, query: string): URLSearchParams {
  const params = new URLSearchParams();
  const put = (name: string, value: string | number | undefined) => {
    if (value !== undefined && value !== "") {
      params.set(name, String(value));
    }
  };
  for (const today of arrangement.today) {
    put(today, 1);
  }
  put("habitat", arrangement.habitat);
  put("kind", arrangement.kind);
  put("cut", arrangement.cut);
  if (arrangement.price) {
    put("min", arrangement.price[0]);
    put("max", arrangement.price[1]);
  }
  put("rating", arrangement.minRating);
  put("sort", arrangement.sort === "relevance" ? undefined : arrangement.sort);
  put("q", query);
  return params;
}

/** The same arrangement as the API is asked for it. */
function toOfferFilter(arrangement: Arrangement, query: string): OfferFilter {
  const [low, high] = arrangement.price ?? [PRICE.min, PRICE.max];
  return {
    query,
    habitat: arrangement.habitat,
    category: arrangement.kind,
    cut: arrangement.cut,
    // The ends of the slider mean "no limit this side", not the number printed there.
    minPrice: low > PRICE.min ? low : undefined,
    maxPrice: high < PRICE.max ? high : undefined,
    minRating: arrangement.minRating,
    onDeal: arrangement.today.includes("deals"),
    freshToday: arrangement.today.includes("fresh"),
    justListed: arrangement.today.includes("new"),
    sort: arrangement.sort,
  };
}

/** The arrangement with one of TODAY switched on if it was off, and off if on. */
function toggleToday(arrangement: Arrangement, value: Today): Arrangement {
  const on = arrangement.today.includes(value);
  return {
    ...arrangement,
    today: TODAY.map((option) => option.value).filter((v) => (v === value ? !on : arrangement.today.includes(v))),
  };
}

/**
 * Each thing that is narrowing the list, with what to call it and the
 * arrangement that results from taking it off. The order of the list is the
 * order of the chips.
 */
function narrowings(arrangement: Arrangement): { label: string; without: Arrangement }[] {
  const chips: { label: string; without: Arrangement }[] = [];
  for (const option of TODAY) {
    if (arrangement.today.includes(option.value)) {
      chips.push({ label: option.label, without: toggleToday(arrangement, option.value) });
    }
  }
  const water = WATERS.find((w) => w.value === arrangement.habitat);
  if (water) {
    chips.push({ label: water.label, without: { ...arrangement, habitat: undefined } });
  }
  const kind = KINDS.find((k) => k.value === arrangement.kind);
  if (kind) {
    chips.push({ label: kind.label, without: { ...arrangement, kind: undefined } });
  }
  if (arrangement.price) {
    chips.push({ label: priceLabel(arrangement.price), without: { ...arrangement, price: null } });
  }
  if (arrangement.minRating) {
    chips.push({ label: `${arrangement.minRating}+ ★`, without: { ...arrangement, minRating: undefined } });
  }
  const cut = CUTS.find((c) => c.value === arrangement.cut);
  if (cut) {
    chips.push({ label: cut.label, without: { ...arrangement, cut: undefined } });
  }
  return chips;
}

export {
  arrangementFrom,
  CUTS,
  narrowings,
  NOTHING,
  PRICE,
  priceLabel,
  RATINGS,
  SORTS,
  TODAY,
  toggleToday,
  toOfferFilter,
  toParams,
};
export type { Arrangement, Today };
