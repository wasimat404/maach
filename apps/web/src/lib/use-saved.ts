"use client";

import { useSyncExternalStore } from "react";

import { getSaved, getServerSaved, subscribeToSaved, type SavedState } from "@/lib/saved";

/** The signed-in person's saved fish and shops; "unknown" until they arrive. */
export function useSaved(): SavedState {
  return useSyncExternalStore(subscribeToSaved, getSaved, getServerSaved);
}
