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

/**
 * The kinds of fish as a customer is shown them, in the order they are
 * offered. The names are a shopper's ("River fish"), not the catalogue's.
 */
const CATEGORIES: readonly { value: Category; label: string; photo: Photo }[] = [
  { value: "freshwater", label: "River fish", photo: BY_CATEGORY.freshwater },
  { value: "sea", label: "Sea fish", photo: BY_CATEGORY.sea },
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

export { CATEGORIES, fisherman, ilishBasket, ilishOnIce, photoFor, prawnsOnLeaf };
export type { Category, Photo };
