"use client";

import * as React from "react";
import type { Schemas } from "@maach/api-client";

export type StoreProfile = Schemas["StoreProfile"];

interface StoreContext {
  /** The signed-in shopkeeper's own shop. */
  shop: StoreProfile;
  /** Takes the shop as the API has just returned it, after a change to its settings. */
  setShop: (shop: StoreProfile) => void;
}

/**
 * The shop whose screens these are. It is provided by StoreGate, which loads
 * it once for all of them, so no screen of the shop's app is drawn without it.
 */
export const StoreContext = React.createContext<StoreContext | null>(null);

export function useStore(): StoreContext {
  const store = React.useContext(StoreContext);
  if (!store) {
    throw new Error("useStore is for screens inside the shop's app, under StoreGate");
  }
  return store;
}
