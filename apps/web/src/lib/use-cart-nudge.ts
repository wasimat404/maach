"use client";

import * as React from "react";
import type { Schemas } from "@maach/api-client";

import { goodsPaise, nudgeFor, type Nudge } from "@/lib/nudge";
import { keyFor, memoryChanges, recall, watchMemory } from "@/lib/remembered";
import { useCart } from "@/lib/use-cart";
import { usePlace } from "@/lib/use-place";

interface ShopPage {
  shop: Schemas["ShopDetail"];
  items: Schemas["ShopItem"][];
}

/**
 * What the cart is short of, for the bar that follows the customer round the
 * app. It is reckoned from the shop's page as this tab last saw it, which is
 * where the fish was added from; if the page has not been seen here (the cart
 * was filled another day, or from a list) there is nothing to reckon from and
 * nothing is said. The cart screen has the API's own figure either way.
 */
export function useCartNudge(): Nudge | null {
  const cart = useCart();
  const place = usePlace();
  // The shop's page may arrive, or be refreshed with new prices, after the bar
  // is on screen; this has the bar look again when it does.
  React.useSyncExternalStore(watchMemory, memoryChanges, () => 0);
  if (!cart || place.status !== "chosen") {
    return null;
  }
  // The same key the shop's page remembers itself under (store-page.tsx).
  const page = recall<ShopPage>(keyFor("shop", { slug: cart.store.slug, lat: place.place.lat, lng: place.place.lng }));
  if (!page) {
    return null;
  }
  const goods = goodsPaise(cart.lines, page.items);
  return goods === null ? null : nudgeFor(goods, page.shop);
}
