"use client";

import * as React from "react";
import type { Schemas } from "@maach/api-client";

import { useT } from "@/lib/i18n/provider";
import { photoFor } from "@/photos";

type Fish = Pick<Schemas["Fish"], "slug" | "category">;

/**
 * The picture to show beside a fish, with what to tell someone who cannot see
 * it. A photograph of the fish itself is described, in the customer's
 * language. One of its kind, standing in, is decoration and is described as
 * nothing: its name is already beside it.
 */
export function usePicture(): (fish: Fish) => { image: ReturnType<typeof photoFor>["image"]; alt: string } {
  const pictures = useT().catalogue.pictures;
  return React.useCallback(
    (fish: Fish) => {
      const photo = photoFor(fish);
      return { image: photo.image, alt: photo.picture ? pictures[photo.picture] : "" };
    },
    [pictures],
  );
}
