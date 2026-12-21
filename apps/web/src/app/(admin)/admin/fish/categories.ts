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

export type Habitat = Schemas["FishHabitat"];

export const HABITATS: { value: Habitat; label: string }[] = [
  { value: "pond", label: "Pond" },
  { value: "river", label: "River" },
  { value: "estuary", label: "Estuary or bheri" },
  { value: "sea", label: "Sea" },
];

export const HABITAT_LABEL = Object.fromEntries(HABITATS.map((h) => [h.value, h.label])) as Record<Habitat, string>;
