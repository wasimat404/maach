import type { units as source } from "../en/units.ts";

export const units: typeof source = {
  grams: (n) => `${n} ग्राम`,
  kilograms: (n) => `${n} किलो`,
  metres: (n) => `${n} मी`,
  kilometres: (n) => `${n} किमी`,
  under100m: "100 मीटर के अंदर",
  perKg: "/किलो",
  opensAt: (clock) => `${clock} बजे खुलेगी`,
  opensTomorrowAt: (clock) => `कल ${clock} बजे खुलेगी`,
  opensOnAt: (weekday, clock) => `${weekday} को ${clock} बजे खुलेगी`,
  until: (clock) => `${clock} तक`,
  untilTomorrow: (clock) => `कल ${clock} तक`,
  untilOn: (weekday, clock) => `${weekday} ${clock} तक`,
};
