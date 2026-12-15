import type { Schemas } from "@maach/api-client";

export type Category = Schemas["FishCategory"];

export const CATEGORIES: { value: Category; label: string }[] = [
  { value: "freshwater", label: "Freshwater" },
  { value: "sea", label: "Sea" },
  { value: "prawn", label: "Prawn" },
  { value: "crab", label: "Crab" },
  { value: "dried", label: "Dried" },
];

export const CATEGORY_LABEL = Object.fromEntries(CATEGORIES.map((c) => [c.value, c.label])) as Record<Category, string>;
