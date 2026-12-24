// How MAACH writes weights, distances and times in each of its languages.
//
// Digits stay Latin in all three: prices are chalked up that way at the
// stalls, and "₹320" beside "৩২০ টাকা" on one screen would be two notations
// for one thing. Month and weekday names, and the words round the numbers, are
// in the language.

import type { units as Units } from "../../messages/en/units.ts";
import { describe, type Language } from "./languages.ts";

// Stores keep Indian time whatever the device is set to.
const IST = "Asia/Kolkata";
const DAY = new Intl.DateTimeFormat("en-CA", { timeZone: IST, year: "numeric", month: "2-digit", day: "2-digit" });

/** Whole days between two instants on the Indian calendar. */
function daysApart(from: Date, to: Date): number {
  const midnight = (d: Date) => Date.parse(`${DAY.format(d)}T00:00:00Z`);
  return Math.round((midnight(to) - midnight(from)) / 86_400_000);
}

export interface Format {
  /** 500 → "500 g"; 1500 → "1.5 kg". */
  weight(grams: number): string;
  /** 40 → "under 100 m"; 850 → "850 m"; 1822 → "1.8 km". */
  distance(metres: number): string;
  /** "Opens at 6:00 am", "Opens tomorrow at 6:00 am", "Opens Monday at 5:00 am". */
  opensAt(iso: string, now?: Date): string;
  /** "until 9:00 pm", "until tomorrow, 1:00 pm", "until Saturday, 9:00 pm": when a deal ends. */
  until(iso: string, now?: Date): string;
  /** "06:00" → "6:00 am", for a store's weekly hours. */
  clockTime(hhmm: string): string;
  /** "15 Dec, 10:05 am", in Indian time. */
  dateTime(iso: string): string;
  /** "12 Nov 2026", the Indian calendar day. */
  calendarDay(iso: string): string;
  /** "10:05 am", in Indian time. */
  timeOfDay(iso: string): string;
  /** "Monday", for the day of the week numbered 0 (Sunday) to 6. */
  weekday(day: number): string;
  /** "Mon", for the day of the week numbered 0 (Sunday) to 6. */
  weekdayShort(day: number): string;
  /** "Thu, 17 Dec", for a calendar day written as "2026-12-17". */
  dayOfWeekAndDate(day: string): string;
}

export function createFormat(language: Language, units: typeof Units): Format {
  // English keeps the spellings the app has always used; the other two use
  // their own month and day names with the same digits.
  const locale = language === "en" ? "en-IN" : `${describe(language).locale}-u-nu-latn`;
  const month = language === "en" ? "short" : "long";
  const clock = new Intl.DateTimeFormat(locale, { timeZone: IST, hour: "numeric", minute: "2-digit", hour12: true });
  const weekdayName = new Intl.DateTimeFormat(locale, { timeZone: IST, weekday: "long" });
  const weekdayBrief = new Intl.DateTimeFormat(locale, { timeZone: IST, weekday: "short" });
  // The day and the time are joined here with a comma. Asked for both at once,
  // the Bengali locale puts a bare "এ" between them, which reads wrongly.
  const dayAndMonth = new Intl.DateTimeFormat(locale, { timeZone: IST, day: "numeric", month });
  const date = new Intl.DateTimeFormat(language === "en" ? "en-GB" : locale, {
    timeZone: IST,
    day: language === "en" ? "2-digit" : "numeric",
    month,
    year: "numeric",
  });

  return {
    weight(grams) {
      return grams < 1000 ? units.grams(String(grams)) : units.kilograms(String(Number((grams / 1000).toFixed(2))));
    },
    distance(metres) {
      if (metres < 100) {
        return units.under100m;
      }
      if (metres < 1000) {
        return units.metres(String(Math.round(metres / 10) * 10));
      }
      return units.kilometres((metres / 1000).toFixed(1));
    },
    opensAt(iso, now = new Date()) {
      const at = new Date(iso);
      switch (daysApart(now, at)) {
        case 0:
          return units.opensAt(clock.format(at));
        case 1:
          return units.opensTomorrowAt(clock.format(at));
        default:
          return units.opensOnAt(weekdayName.format(at), clock.format(at));
      }
    },
    until(iso, now = new Date()) {
      const at = new Date(iso);
      switch (daysApart(now, at)) {
        case 0:
          return units.until(clock.format(at));
        case 1:
          return units.untilTomorrow(clock.format(at));
        default:
          return units.untilOn(weekdayName.format(at), clock.format(at));
      }
    },
    clockTime(hhmm) {
      // Any day will do; only the time of it is shown.
      return clock.format(new Date(`2026-01-01T${hhmm}:00+05:30`));
    },
    dateTime: (iso) => `${dayAndMonth.format(new Date(iso))}, ${clock.format(new Date(iso))}`,
    calendarDay: (iso) => date.format(new Date(iso)),
    timeOfDay: (iso) => clock.format(new Date(iso)),
    // 4 January 2026 is a Sunday.
    weekday: (day) => weekdayName.format(new Date(Date.UTC(2026, 0, 4 + day, 6))),
    weekdayShort: (day) => weekdayBrief.format(new Date(Date.UTC(2026, 0, 4 + day, 6))),
    // Noon in India is the same calendar day everywhere this is formatted.
    dayOfWeekAndDate: (day) => {
      const at = new Date(`${day}T12:00:00+05:30`);
      return `${weekdayBrief.format(at)}, ${dayAndMonth.format(at)}`;
    },
  };
}
