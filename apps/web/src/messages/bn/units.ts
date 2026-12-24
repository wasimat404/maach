import type { units as source } from "../en/units.ts";

export const units: typeof source = {
  grams: (n) => `${n} গ্রাম`,
  kilograms: (n) => `${n} কেজি`,
  metres: (n) => `${n} মি`,
  kilometres: (n) => `${n} কিমি`,
  under100m: "১০০ মিটারের মধ্যে",
  perKg: "/কেজি",
  opensAt: (clock) => `${clock}-এ খুলবে`,
  opensTomorrowAt: (clock) => `কাল ${clock}-এ খুলবে`,
  opensOnAt: (weekday, clock) => `${weekday} ${clock}-এ খুলবে`,
  until: (clock) => `${clock} পর্যন্ত`,
  untilTomorrow: (clock) => `কাল ${clock} পর্যন্ত`,
  untilOn: (weekday, clock) => `${weekday} ${clock} পর্যন্ত`,
};
