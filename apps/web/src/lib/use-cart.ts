"use client";

import { useSyncExternalStore } from "react";

import { getCart, getServerCart, subscribeToCart, type Cart } from "@/lib/cart";

/** The cart in this browser, or null when it is empty. */
export function useCart(): Cart | null {
  return useSyncExternalStore(subscribeToCart, getCart, getServerCart);
}
