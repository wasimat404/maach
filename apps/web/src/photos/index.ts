import type { StaticImageData } from "next/image";
import type { Schemas } from "@maach/api-client";

import crab from "./crab.jpg";
import dried from "./dried.jpg";
import fisherman from "./fisherman.jpg";
import freshwater from "./freshwater.jpg";
import ilishBasket from "./ilish-basket.jpg";
import ilishOnIce from "./ilish-on-ice.jpg";
import prawn from "./prawn.jpg";
import prawnsOnLeaf from "./prawns-on-leaf.jpg";
import sea from "./sea.jpg";

type Fish = Schemas["Fish"];

interface Photo {
  image: StaticImageData;
  /** What the picture shows, for someone who cannot see it. */
  alt: string;
}

type Category = Fish["category"];

// One picture per kind of fish in the catalogue.
const BY_CATEGORY: Record<Category, Photo> = {
  freshwater: { image: freshwater, alt: "Fresh river fish in a metal bowl" },
  sea: { image: sea, alt: "Freshly caught sea fish" },
  prawn: { image: prawn, alt: "Fresh prawns" },
  crab: { image: crab, alt: "Mud crabs at a market" },
  dried: { image: dried, alt: "Dried fish at a market stall" },
};

type Habitat = Fish["habitat"];

/**
 * The waters fish come from, which is how a market sorts its counter and how
 * the home screen and Explore sort theirs. `line` names a few of each, so the
 * word "estuary" needs no explaining.
 */
const WATERS: readonly { value: Habitat; label: string; line: string; photo: Photo }[] = [
  { value: "pond", label: "Pond fish", line: "Rui, katla, koi", photo: BY_CATEGORY.freshwater },
  { value: "river", label: "River fish", line: "Ilish, pabda, tangra", photo: { image: ilishBasket, alt: "A basket of ilish" } },
  { value: "estuary", label: "Estuary", line: "Bhetki, parshe, bagda", photo: { image: prawnsOnLeaf, alt: "Prawns on a banana leaf" } },
  { value: "sea", label: "Sea fish", line: "Pomfret, surmai, mackerel", photo: BY_CATEGORY.sea },
];

/** What is on the counter besides fish, each a category of the catalogue. */
const KINDS: readonly { value: Category; label: string; photo: Photo }[] = [
  { value: "prawn", label: "Prawns", photo: BY_CATEGORY.prawn },
  { value: "crab", label: "Crab", photo: BY_CATEGORY.crab },
  { value: "dried", label: "Dry fish", photo: BY_CATEGORY.dried },
];

// A fish that has a picture of its own. The catalogue has no pictures yet, so
// this is the short list of species we hold a true photograph of.
const BY_SLUG: Record<string, Photo> = {
  ilish: { image: ilishOnIce, alt: "Ilish on ice" },
};

/**
 * The picture to show beside a fish: its own where we have one, otherwise one
 * of its kind. A picture of the kind is shown small, as a marker of what sort
 * of fish this is, never large as if it were the fish itself.
 */
function photoFor(fish: Pick<Fish, "slug" | "category">): Photo & { exact: boolean } {
  const own = BY_SLUG[fish.slug];
  return own ? { ...own, exact: true } : { ...BY_CATEGORY[fish.category], exact: false };
}

export { fisherman, ilishBasket, ilishOnIce, KINDS, photoFor, prawnsOnLeaf, WATERS };
export type { Category, Habitat, Photo };
