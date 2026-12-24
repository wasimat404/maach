// Weights, distances and times, as they are written beside a fish or a shop.
// The numbers are formatted by lib/i18n/format.ts; these are the words round them.
export const units = {
  grams: (n: string) => `${n} g`,
  kilograms: (n: string) => `${n} kg`,
  metres: (n: string) => `${n} m`,
  kilometres: (n: string) => `${n} km`,
  // A place is a pin on a map, not a doorstep: "0 m" would claim too much.
  under100m: "under 100 m",
  perKg: "/kg",
  opensAt: (clock: string) => `Opens at ${clock}`,
  opensTomorrowAt: (clock: string) => `Opens tomorrow at ${clock}`,
  opensOnAt: (weekday: string, clock: string) => `Opens ${weekday} at ${clock}`,
  until: (clock: string) => `until ${clock}`,
  untilTomorrow: (clock: string) => `until tomorrow, ${clock}`,
  untilOn: (weekday: string, clock: string) => `until ${weekday}, ${clock}`,
};
