import type { StaticImageData } from "next/image";
import type { Schemas } from "@maach/api-client";

import bhetki from "./bhetki.jpg";
import chingriShutki from "./chingri-shutki.jpg";
import crab from "./crab.jpg";
import dried from "./dried.jpg";
import fisherman from "./fisherman.jpg";
import freshwater from "./freshwater.jpg";
import goldaChingri from "./golda-chingri.jpg";
import ilishBasket from "./ilish-basket.jpg";
import ilishOnIce from "./ilish-on-ice.jpg";
import koi from "./koi.jpg";
import lote from "./lote.jpg";
import mackerel from "./mackerel.jpg";
import magur from "./magur.jpg";
import pangas from "./pangas.jpg";
import pomfret from "./pomfret.jpg";
import prawn from "./prawn.jpg";
import prawnsOnLeaf from "./prawns-on-leaf.jpg";
import rohu from "./rohu.jpg";
import sea from "./sea.jpg";
import seaCrab from "./sea-crab.jpg";
import shol from "./shol.jpg";
import surmai from "./surmai.jpg";
import tigerPrawn from "./tiger-prawn.jpg";
import tilapia from "./tilapia.jpg";
import tuna from "./tuna.jpg";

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
type Pictured =
  | "ilish"
  | "rohu"
  | "koi"
  | "magur"
  | "shol"
  | "pangas"
  | "tilapia"
  | "bhetki"
  | "pomfret"
  | "mackerel"
  | "surmai"
  | "tuna"
  | "lote"
  | "golda-chingri"
  | "tiger-prawn"
  | "sea-crab"
  | "chingri-shutki";

// A fish is here only when the photograph is of that fish and nobody else's
// to object to: see SOURCES.md for where each came from and why a picture of
// a near relation is not good enough. The rest are shown by their kind.
const BY_SLUG: Record<Pictured, Photo> = {
  ilish: { image: ilishOnIce },
  rohu: { image: rohu },
  koi: { image: koi },
  magur: { image: magur },
  shol: { image: shol },
  pangas: { image: pangas },
  tilapia: { image: tilapia },
  bhetki: { image: bhetki },
  pomfret: { image: pomfret },
  mackerel: { image: mackerel },
  surmai: { image: surmai },
  tuna: { image: tuna },
  lote: { image: lote },
  "golda-chingri": { image: goldaChingri },
  "tiger-prawn": { image: tigerPrawn },
  "sea-crab": { image: seaCrab },
  "chingri-shutki": { image: chingriShutki },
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
  // A kind of fish this build has never heard of, added to the catalogue
  // after the app on this phone was last updated, is shown as a river fish
  // and not as a broken screen.
  const kind = Object.hasOwn(BY_CATEGORY, fish.category) ? fish.category : "freshwater";
  return { ...BY_CATEGORY[kind], picture: null };
}

export { fisherman, ilishBasket, ilishOnIce, KINDS, photoFor, prawnsOnLeaf, WATERS };
export type { Category, Habitat, Kind, Photo, Pictured };
