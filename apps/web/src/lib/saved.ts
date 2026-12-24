// What the signed-in person has saved: the fish on their wish list and their
// favourite shops. The API holds the lists; this keeps a copy for the hearts
// on every screen to read, and changes it the moment a heart is tapped.
import type { Schemas } from "@maach/api-client";

import { api, getSession, subscribeToSession } from "@/lib/api";

export type SavedFish = Schemas["Fish"];
export type SavedShop = Schemas["SavedShop"];

export type SavedState =
  // Nobody is signed in, or their lists have not arrived yet.
  | { status: "unknown" }
  | { status: "ready"; fish: SavedFish[]; shops: SavedShop[] };

const UNKNOWN: SavedState = { status: "unknown" };
let state: SavedState = UNKNOWN;
let loading: Promise<void> | null = null;
// Whose lists these are. A change that comes back after the person has signed
// out, or someone else has signed in, must not land in the other's lists.
let owner: string | null = null;
const listeners = new Set<() => void>();

function setState(next: SavedState) {
  state = next;
  for (const listener of listeners) {
    listener();
  }
}

function signedInAs(): string | null {
  const session = getSession();
  return session.status === "signed-in" ? session.user.id : null;
}

function load(): Promise<void> {
  const who = signedInAs();
  if (!who) {
    return Promise.resolve();
  }
  loading ??= (async () => {
    try {
      const { data } = await api.GET("/v1/me/saved");
      if (data && signedInAs() === who) {
        owner = who;
        setState({ status: "ready", fish: data.fish, shops: data.shops });
      }
    } catch {
      // Offline. The hearts stay hollow until the lists can be fetched.
    } finally {
      loading = null;
    }
  })();
  return loading;
}

// Follows the session: the lists are fetched when someone signs in and
// dropped when they sign out.
function onSession() {
  const who = signedInAs();
  if (who !== owner) {
    owner = null;
    if (state.status !== "unknown") {
      setState(UNKNOWN);
    }
  }
  if (who && state.status === "unknown") {
    void load();
  }
}

let unfollow: (() => void) | null = null;

export function subscribeToSaved(listener: () => void): () => void {
  listeners.add(listener);
  unfollow ??= subscribeToSession(onSession);
  onSession();
  return () => {
    listeners.delete(listener);
    if (listeners.size === 0 && unfollow) {
      unfollow();
      unfollow = null;
    }
  };
}

export function getSaved(): SavedState {
  return state;
}

export function getServerSaved(): SavedState {
  return UNKNOWN;
}

/** Fetches the lists again, for a screen that shows them. */
export function refreshSaved(): Promise<void> {
  return load();
}

/**
 * Why a save did not hold: the lists have not arrived yet, the list is as
 * long as it may be, the API refused for another reason, or it could not be
 * reached. The heart has the sentence for each.
 */
export type SaveProblem = "loading" | "full" | "failed" | "network";

/**
 * Saves or unsaves a fish. The list changes at once and is put back if the
 * API refuses; the result says whether it held, with the reason when it did
 * not.
 */
export async function setFishSaved(fish: SavedFish, saved: boolean): Promise<SaveProblem | null> {
  if (state.status !== "ready") {
    return "loading";
  }
  const before = state;
  const without = before.fish.filter((f) => f.id !== fish.id);
  setState({ ...before, fish: saved ? [fish, ...without] : without });
  return settle(before, () =>
    saved
      ? api.PUT("/v1/me/saved/fish/{id}", { params: { path: { id: fish.id } } })
      : api.DELETE("/v1/me/saved/fish/{id}", { params: { path: { id: fish.id } } }),
  );
}

/** Saves or unsaves a shop, as setFishSaved does a fish. */
export async function setShopSaved(shop: SavedShop, saved: boolean): Promise<SaveProblem | null> {
  if (state.status !== "ready") {
    return "loading";
  }
  const before = state;
  const without = before.shops.filter((s) => s.id !== shop.id);
  setState({ ...before, shops: saved ? [shop, ...without] : without });
  return settle(before, () =>
    saved
      ? api.PUT("/v1/me/saved/shops/{id}", { params: { path: { id: shop.id } } })
      : api.DELETE("/v1/me/saved/shops/{id}", { params: { path: { id: shop.id } } }),
  );
}

async function settle(
  before: SavedState,
  send: () => Promise<{ response: Response; error?: Schemas["Error"] }>,
): Promise<SaveProblem | null> {
  const who = owner;
  let problem: SaveProblem;
  try {
    const { response, error } = await send();
    if (response.ok) {
      return null;
    }
    problem = error?.error.code === "saved_limit_reached" ? "full" : "failed";
  } catch {
    problem = "network";
  }
  // Put things back, unless the lists have changed hands meanwhile.
  if (owner === who) {
    setState(before);
  }
  return problem;
}
