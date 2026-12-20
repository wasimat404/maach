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

// One picture per kind of fish in the catalogue.
const BY_CATEGORY: Record<Fish["category"], Photo> = {
  freshwater: { image: freshwater, alt: "Fresh river fish in a metal bowl" },
  sea: { image: sea, alt: "Freshly caught sea fish" },
  prawn: { image: prawn, alt: "Fresh prawns" },
  crab: { image: crab, alt: "Mud crabs at a market" },
  dried: { image: dried, alt: "Dried fish at a market stall" },
};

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

export { fisherman, ilishBasket, ilishOnIce, photoFor, prawnsOnLeaf };
export type { Photo };
