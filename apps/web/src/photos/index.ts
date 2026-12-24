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
}

type Category = Fish["category"];

// One picture per kind of fish in the catalogue.
const BY_CATEGORY: Record<Category, Photo> = {
  freshwater: { image: freshwater },
  sea: { image: sea },
  prawn: { image: prawn },
  crab: { image: crab },
  dried: { image: dried },
};

type Habitat = Fish["habitat"];

/**
 * The waters fish come from, which is how a market sorts its counter and how
 * the home screen and Explore sort theirs. What each is called is in the
 * dictionary (`catalogue.waters`), by its value.
 */
const WATERS: readonly { value: Habitat; photo: Photo }[] = [
  { value: "pond", photo: BY_CATEGORY.freshwater },
  { value: "river", photo: { image: ilishBasket } },
  { value: "estuary", photo: { image: prawnsOnLeaf } },
  { value: "sea", photo: BY_CATEGORY.sea },
];

/** The categories of the catalogue that are not plain fish. */
type Kind = Exclude<Category, "freshwater" | "sea">;

/** What is on the counter besides fish, each a category of the catalogue (`catalogue.kinds`). */
const KINDS: readonly { value: Kind; photo: Photo }[] = [
  { value: "prawn", photo: BY_CATEGORY.prawn },
  { value: "crab", photo: BY_CATEGORY.crab },
  { value: "dried", photo: BY_CATEGORY.dried },
];

/**
 * The fish we hold a true photograph of, by slug. What each picture shows, for
 * someone who cannot see it, is in the dictionary under the same name
 * (`catalogue.pictures`).
 */
type Pictured = "ilish";

// The catalogue has no pictures yet, so this is a short list.
const BY_SLUG: Record<Pictured, Photo> = {
  ilish: { image: ilishOnIce },
};

/**
 * The picture to show beside a fish: its own where we have one, otherwise one
 * of its kind. A picture of the kind is shown small, as a marker of what sort
 * of fish this is, never large as if it were the fish itself.
 */
function photoFor(fish: Pick<Fish, "slug" | "category">): Photo & { picture: Pictured | null } {
  if (Object.hasOwn(BY_SLUG, fish.slug)) {
    const picture = fish.slug as Pictured;
    return { ...BY_SLUG[picture], picture };
  }
  return { ...BY_CATEGORY[fish.category], picture: null };
}

export { fisherman, ilishBasket, ilishOnIce, KINDS, photoFor, prawnsOnLeaf, WATERS };
export type { Category, Habitat, Kind, Photo, Pictured };
