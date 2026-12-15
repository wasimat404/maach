"use client";

import { useSyncExternalStore } from "react";

import { getServerSession, getSession, subscribeToSession, type SessionState } from "@/lib/api";

/** The signed-in state of this tab. It is "loading" until the first refresh settles. */
export function useSession(): SessionState {
  return useSyncExternalStore(subscribeToSession, getSession, getServerSession);
}
