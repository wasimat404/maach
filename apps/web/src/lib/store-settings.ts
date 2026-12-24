import type { Schemas } from "@maach/api-client";

// A shop's settings as its Account screen holds them, and the way between
// that and what the API takes: rupees typed into boxes on one side, paise on
// the other; a week of rows on one side, the days that changed on the other.

type Shop = Schemas["StoreProfile"];
type Settings = Schemas["StoreSettings"];

/** How far a shop may say it delivers, in metres: the choices offered. */
export const RADII_M: readonly number[] = [1000, 2000, 3000, 5000, 8000, 10_000, 15_000];

/** Every half hour of the day, as the API writes a time: "00:00" to "23:30". */
export const HALF_HOURS: readonly string[] = Array.from({ length: 48 }, (_, i) => `${String(Math.floor(i / 2)).padStart(2, "0")}:${i % 2 === 0 ? "00" : "30"}`);

/** The days of the week in the order a week is read in: Monday first. 0 is Sunday. */
export const WEEK: readonly number[] = [1, 2, 3, 4, 5, 6, 0];

export interface DeliveryDraft {
  radiusM: number;
  /** Whole rupees; empty or 0 for free delivery. */
  fee: string;
  /** Whole rupees an order must reach to be delivered free; empty for never. */
  freeAbove: string;
  /** Whole rupees; empty or 0 for no minimum. */
  minimum: string;
}

function rupeesTyped(paise: number | null): string {
  return paise === null || paise === 0 ? "" : String(Math.round(paise / 100));
}

export function deliveryDraftOf(shop: Pick<Shop, "delivery_radius_m" | "delivery_fee_paise" | "free_delivery_above_paise" | "min_order_paise">): DeliveryDraft {
  return {
    radiusM: shop.delivery_radius_m,
    fee: rupeesTyped(shop.delivery_fee_paise),
    freeAbove: rupeesTyped(shop.free_delivery_above_paise),
    minimum: rupeesTyped(shop.min_order_paise),
  };
}

/** Whole rupees typed into a box, empty counting as none; null if it is not a number of rupees. */
function rupees(text: string): number | null {
  const typed = text.trim();
  return typed === "" ? 0 : /^[0-9]{1,6}$/.test(typed) ? Number(typed) : null;
}

export type DeliveryProblem = "fee" | "free-above" | "minimum";

/** What is wrong with the delivery terms as typed; empty when they can be saved. */
export function deliveryProblems(draft: DeliveryDraft): DeliveryProblem[] {
  const problems: DeliveryProblem[] = [];
  const fee = rupees(draft.fee);
  if (fee === null || fee > 500) {
    problems.push("fee");
  }
  const above = rupees(draft.freeAbove);
  if (above === null || above > 100_000) {
    problems.push("free-above");
  }
  const minimum = rupees(draft.minimum);
  if (minimum === null || minimum > 10_000) {
    problems.push("minimum");
  }
  return problems;
}

/**
 * The delivery terms as the API takes them, for terms with no problems. With
 * no charge there is nothing to waive, so "free above" is sent as never.
 */
export function deliveryBody(draft: DeliveryDraft): Pick<Settings, "delivery_radius_m" | "delivery_fee_paise" | "free_delivery_above_paise" | "min_order_paise"> {
  const fee = rupees(draft.fee) ?? 0;
  const above = rupees(draft.freeAbove) ?? 0;
  return {
    delivery_radius_m: draft.radiusM,
    delivery_fee_paise: fee * 100,
    free_delivery_above_paise: fee > 0 && above > 0 ? above * 100 : null,
    min_order_paise: (rupees(draft.minimum) ?? 0) * 100,
  };
}

/** One day of the week as its row holds it. A closed day keeps its times, for when it opens again. */
export interface DayDraft {
  weekday: number;
  closed: boolean;
  opens: string;
  closes: string;
}

/** Hours a day starts with when the shop has never given any for it. */
const USUAL = { opens: "06:00", closes: "21:00" };

/** The shop's week as rows, Monday first. A day with no hours on record reads as closed. */
export function weekOf(hours: Shop["hours"]): DayDraft[] {
  return WEEK.map((weekday) => {
    const kept = hours.find((h) => h.weekday === weekday);
    const opens = kept?.opens?.slice(0, 5) ?? USUAL.opens;
    const closes = kept?.closes?.slice(0, 5) ?? USUAL.closes;
    return { weekday, closed: !kept || kept.closed || kept.opens === null || kept.closes === null, opens, closes };
  });
}

/** The days whose closing time is not after their opening time. Closed days are not looked at. */
export function backwardsDays(week: readonly DayDraft[]): number[] {
  return week.filter((day) => !day.closed && day.closes <= day.opens).map((day) => day.weekday);
}

/** The week as the API takes it: every day, each open one with its two times. */
export function hoursBody(week: readonly DayDraft[]): NonNullable<Settings["hours"]> {
  return week.map((day) => ({ weekday: day.weekday, opens: day.opens, closes: day.closes, closed: day.closed }));
}

/** Today's row of the week, by the day it is in India at the given moment. */
export function today(hours: Shop["hours"], now: number): Shop["hours"][number] | undefined {
  // India keeps one time all year, five and a half hours ahead of UTC.
  const weekday = new Date(now + 5.5 * 3_600_000).getUTCDay();
  return hours.find((h) => h.weekday === weekday);
}
