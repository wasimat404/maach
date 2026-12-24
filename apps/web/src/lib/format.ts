// How MAACH writes money, and the few other things that are written the same
// way in every language. Weights, distances and times are worded per language:
// see lib/i18n/format.ts and useFormat().
import { units } from "../messages/en/units.ts";
import { createFormat } from "./i18n/format.ts";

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

/** "Gariahat Fish Centre" → "GF"; "Machhwala" → "M". Stands in for a shop's picture. */
export function initials(name: string): string {
  return name
    .split(/\s+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((word) => [...word][0]?.toUpperCase() ?? "")
    .join("");
}

// The staff screens are in English only. These are the customer's formats
// (lib/i18n/format.ts) fixed to English, so that there is one place where a
// weight or a date is written.
const english = createFormat("en", units);

/** 500 → "500 g"; 1500 → "1.5 kg". */
export const weight = english.weight;

/** "15 Dec, 10:05 am", in Indian time. */
export const dateTime = english.dateTime;
