// Where the customer wants their fish delivered, for the purpose of browsing.
//
// Everything on the storefront is asked about a point: which stores deliver
// there, how far each one is, who has ilish. The point is chosen once, kept in
// this browser, and read by every customer screen. It is only a place to look
// from; an order is always sent to a saved address.
import type { Schemas } from "@maach/api-client";

export interface Place {
  /** What to call it on screen: an address label, a locality, "Current location". */
  label: string;
  lat: number;
  lng: number;
  /** Set when the place is one of the customer's saved addresses. */
  addressId?: string;
}

export type PlaceState = { status: "loading" } | { status: "none" } | { status: "chosen"; place: Place };

const STORAGE_KEY = "maach.place";

const LOADING: PlaceState = { status: "loading" };
const NONE: PlaceState = { status: "none" };

// The snapshot is cached because useSyncExternalStore compares by identity:
// parsing storage on every read would hand React a new object each time.
let state: PlaceState | null = null;
const listeners = new Set<() => void>();

function isPlace(value: unknown): value is Place {
  if (typeof value !== "object" || value === null) {
    return false;
  }
  const p = value as Record<string, unknown>;
  return (
    typeof p.label === "string" &&
    typeof p.lat === "number" &&
    Number.isFinite(p.lat) &&
    typeof p.lng === "number" &&
    Number.isFinite(p.lng) &&
    (p.addressId === undefined || typeof p.addressId === "string")
  );
}

function read(): PlaceState {
  try {
    const raw = window.localStorage.getItem(STORAGE_KEY);
    const parsed: unknown = raw ? JSON.parse(raw) : null;
    return isPlace(parsed) ? { status: "chosen", place: parsed } : NONE;
  } catch {
    // Storage is unavailable (private mode) or holds something we did not write.
    return NONE;
  }
}

export function getPlace(): PlaceState {
  state ??= read();
  return state;
}

/** The server cannot know the browser's stored place; it renders "loading". */
export function getServerPlace(): PlaceState {
  return LOADING;
}

export function subscribeToPlace(listener: () => void): () => void {
  listeners.add(listener);
  // Another tab choosing a place changes it here too.
  const onStorage = (event: StorageEvent) => {
    if (event.key === STORAGE_KEY) {
      state = read();
      listener();
    }
  };
  window.addEventListener("storage", onStorage);
  return () => {
    listeners.delete(listener);
    window.removeEventListener("storage", onStorage);
  };
}

export function choosePlace(place: Place | null) {
  state = place ? { status: "chosen", place } : NONE;
  try {
    if (place) {
      window.localStorage.setItem(STORAGE_KEY, JSON.stringify(place));
    } else {
      window.localStorage.removeItem(STORAGE_KEY);
    }
  } catch {
    // Without storage the choice still holds for this visit.
  }
  for (const listener of listeners) {
    listener();
  }
}

export function placeFromAddress(address: Schemas["Address"]): Place {
  return { label: address.label, lat: address.location.lat, lng: address.location.lng, addressId: address.id };
}

/**
 * Neighbourhoods a visitor can pick without sharing their location or signing
 * in. Each is the middle of the locality, which is close enough to see who
 * delivers there; it is never used as a delivery address.
 */
export const LOCALITIES: readonly Place[] = [
  { label: "Alipore", lat: 22.53, lng: 88.33 },
  { label: "Ballygunge", lat: 22.528, lng: 88.365 },
  { label: "Behala", lat: 22.4981, lng: 88.3105 },
  { label: "Dum Dum", lat: 22.622, lng: 88.419 },
  { label: "Garia", lat: 22.463, lng: 88.39 },
  { label: "Gariahat", lat: 22.5177, lng: 88.3653 },
  { label: "Howrah", lat: 22.5839, lng: 88.337 },
  { label: "Jadavpur", lat: 22.499, lng: 88.371 },
  { label: "Kasba", lat: 22.517, lng: 88.385 },
  { label: "New Town", lat: 22.5822, lng: 88.4612 },
  { label: "Park Street", lat: 22.5529, lng: 88.3524 },
  { label: "Salt Lake", lat: 22.588, lng: 88.408 },
  { label: "Salt Lake Sector V", lat: 22.576, lng: 88.4337 },
  { label: "Shyambazar", lat: 22.601, lng: 88.373 },
  { label: "Tollygunge", lat: 22.4986, lng: 88.3454 },
];

/** Asks the browser where the device is. Rejects with a sentence to show. */
export function currentPosition(): Promise<{ lat: number; lng: number }> {
  return new Promise((resolve, reject) => {
    if (!("geolocation" in navigator)) {
      reject(new Error("This browser cannot share its location. Pick an area instead."));
      return;
    }
    navigator.geolocation.getCurrentPosition(
      (position) => resolve({ lat: position.coords.latitude, lng: position.coords.longitude }),
      (error) =>
        reject(
          new Error(
            error.code === error.PERMISSION_DENIED
              ? "Location access was turned down. Allow it in the browser, or pick an area instead."
              : "We could not find your location. Try again, or pick an area instead.",
          ),
        ),
      // maximumAge 0: a pin dropped for a delivery address has to be where the
      // device is now, not where it was when the browser last looked.
      { enableHighAccuracy: true, timeout: 10_000, maximumAge: 0 },
    );
  });
}
