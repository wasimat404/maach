// How MAACH writes money, weights, distances and times for people.

const RUPEES = new Intl.NumberFormat("en-IN", { style: "currency", currency: "INR", maximumFractionDigits: 2, minimumFractionDigits: 0 });

/** 32000 → "₹320"; 32050 → "₹320.5". Amounts are integer paise everywhere else. */
export function rupees(paise: number): string {
  return RUPEES.format(paise / 100);
}

/**
 * What a weight costs at a price per kilogram, in paise, rounded the way the
 * server rounds it (half a paisa up; services/api/internal/orders/pricing.go).
 * For showing a price beside a fish before it is in the cart: what is charged
 * is always the server's own sum.
 */
export function amount(grams: number, perKgPaise: number): number {
  return Math.floor((grams * perKgPaise + 500) / 1000);
}

/** 500 → "500 g"; 1500 → "1.5 kg". */
export function weight(grams: number): string {
  if (grams < 1000) {
    return `${grams} g`;
  }
  return `${Number((grams / 1000).toFixed(2))} kg`;
}

/** 40 → "under 100 m"; 850 → "850 m"; 1822 → "1.8 km". */
export function distance(metres: number): string {
  // A place is a pin on a map, not a doorstep: "0 m" would claim too much.
  if (metres < 100) {
    return "under 100 m";
  }
  if (metres < 1000) {
    return `${Math.round(metres / 10) * 10} m`;
  }
  return `${(metres / 1000).toFixed(1)} km`;
}

/** "Gariahat Fish Centre" → "GF"; "Machhwala" → "M". Stands in for a shop's picture. */
export function initials(name: string): string {
  return name
    .split(/\s+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((word) => [...word][0]?.toUpperCase() ?? "")
    .join("");
}

// Stores keep Indian time whatever the device is set to.
const IST = "Asia/Kolkata";
const CLOCK = new Intl.DateTimeFormat("en-IN", { timeZone: IST, hour: "numeric", minute: "2-digit", hour12: true });
const WEEKDAY = new Intl.DateTimeFormat("en-IN", { timeZone: IST, weekday: "long" });
const DAY = new Intl.DateTimeFormat("en-CA", { timeZone: IST, year: "numeric", month: "2-digit", day: "2-digit" });

/** Whole days between two instants on the Indian calendar. */
function daysApart(from: Date, to: Date): number {
  const midnight = (d: Date) => Date.parse(`${DAY.format(d)}T00:00:00Z`);
  return Math.round((midnight(to) - midnight(from)) / 86_400_000);
}

/** "Opens at 6:00 am", "Opens tomorrow at 6:00 am", "Opens Monday at 5:00 am". */
export function opensAt(iso: string, now: Date = new Date()): string {
  const at = new Date(iso);
  const clock = CLOCK.format(at);
  switch (daysApart(now, at)) {
    case 0:
      return `Opens at ${clock}`;
    case 1:
      return `Opens tomorrow at ${clock}`;
    default:
      return `Opens ${WEEKDAY.format(at)} at ${clock}`;
  }
}

/** "until 9:00 pm", "until tomorrow, 1:00 pm", "until Saturday, 9:00 pm": when a deal ends. */
export function until(iso: string, now: Date = new Date()): string {
  const at = new Date(iso);
  const clock = CLOCK.format(at);
  switch (daysApart(now, at)) {
    case 0:
      return `until ${clock}`;
    case 1:
      return `until tomorrow, ${clock}`;
    default:
      return `until ${WEEKDAY.format(at)}, ${clock}`;
  }
}

/** "06:00" → "6:00 am", for a store's weekly hours. */
export function clockTime(hhmm: string): string {
  const hour = Number(hhmm.slice(0, 2));
  const suffix = hour < 12 ? "am" : "pm";
  return `${hour % 12 === 0 ? 12 : hour % 12}:${hhmm.slice(3, 5)} ${suffix}`;
}

const DATE_TIME = new Intl.DateTimeFormat("en-IN", {
  timeZone: IST,
  day: "numeric",
  month: "short",
  hour: "numeric",
  minute: "2-digit",
  hour12: true,
});

/** "15 Dec, 10:05 am", in Indian time. */
export function dateTime(iso: string): string {
  return DATE_TIME.format(new Date(iso));
}

const DATE = new Intl.DateTimeFormat("en-GB", { timeZone: IST, day: "2-digit", month: "short", year: "numeric" });

/** "12 Nov 2026", the Indian calendar day. */
export function calendarDay(iso: string): string {
  return DATE.format(new Date(iso));
}

/** "10:05 am", in Indian time. */
export function timeOfDay(iso: string): string {
  return CLOCK.format(new Date(iso));
}
