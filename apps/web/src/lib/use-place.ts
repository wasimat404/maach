"use client";

import { useSyncExternalStore } from "react";

import { getPlace, getServerPlace, subscribeToPlace, type PlaceState } from "@/lib/place";

/** The place this browser is looking at the storefront from. */
export function usePlace(): PlaceState {
  return useSyncExternalStore(subscribeToPlace, getPlace, getServerPlace);
}
