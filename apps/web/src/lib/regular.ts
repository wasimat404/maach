import type { Schemas } from "@maach/api-client";

export type Regular = Schemas["RegularOrder"];
export type SkipReason = Schemas["RegularOrderSkipReason"];

/**
 * The days of the week in the order a week is read in: Monday first. The API
 * numbers them from Sunday, 0, to Saturday, 6.
 */
export const WEEK: readonly number[] = [1, 2, 3, 4, 5, 6, 0];

/**
 * The times of day a regular order can be placed at: on the half hour from
 * six in the morning to eight in the evening (orders.RegularEarliestMinute
 * and RegularLatestMinute in the API), written as the API takes them.
 */
export const TIMES: readonly string[] = Array.from({ length: (20 - 6) * 2 + 1 }, (_, i) => {
  const minutes = 6 * 60 + i * 30;
  return `${String(Math.floor(minutes / 60)).padStart(2, "0")}:${String(minutes % 60).padStart(2, "0")}`;
});

/** The time a new regular order starts out at: seven in the morning, when the catch is in. */
export const USUAL_TIME = "07:00";

/**
 * The price limit offered when a regular order is set up, in paise: a fifth
 * above what the cart comes to today, up to the next ten rupees. Fish prices
 * move every day; this lets an ordinary rise through and stops a festival one.
 */
export function suggestedLimit(totalPaise: number): number {
  return Math.ceil((totalPaise * 1.2) / 1000) * 1000;
}

/** Whether these are all seven days. */
export function everyDay(weekdays: readonly number[]): boolean {
  return new Set(weekdays).size === 7;
}

/** The days in the order a week is read in, Monday first. */
export function inWeekOrder(weekdays: readonly number[]): number[] {
  return WEEK.filter((day) => weekdays.includes(day));
}
