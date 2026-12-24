"use client";

import * as React from "react";

import { useT } from "@/lib/i18n/provider";
import { CURRENT_LOCATION, localityNear, type Place } from "@/lib/place";

/**
 * What to call a place on screen. An address keeps the label its owner gave
 * it. A locality from the list and "current location" are stored under fixed
 * names, so that a place chosen in one language still means the same place in
 * another, and are worded here. A pin from the device's position is called
 * after the neighbourhood it is in, where it is in one.
 */
export function usePlaceName(): (place: Place) => string {
  const t = useT().place;
  return React.useCallback(
    (place: Place) => {
      if (place.addressId) {
        return place.label;
      }
      const locality = (label: string) =>
        Object.hasOwn(t.localities, label) ? t.localities[label as keyof typeof t.localities] : label;
      if (place.label === CURRENT_LOCATION) {
        const near = localityNear(place);
        return near ? t.near(locality(near.label)) : t.currentLocation;
      }
      return locality(place.label);
    },
    [t],
  );
}
