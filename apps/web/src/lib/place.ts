// Where the customer wants their fish delivered, for the purpose of browsing.
//
// Everything on the storefront is asked about a point: which stores deliver
// there, how far each one is, who has ilish. The point is chosen once, kept in
// this browser, and read by every customer screen. It is only a place to look
// from; an order is always sent to a saved address.
import type { Schemas } from "@maach/api-client";

/**
 * The label of a place chosen by the device's position. It is a marker, not
 * wording: the screen shows "Current location" in the customer's language
 * (see usePlaceName).
 */
export const CURRENT_LOCATION = "Current location";

export interface Place {
  /**
   * What the place is: an address's label as its owner typed it, the name a
   * locality is listed under below, or CURRENT_LOCATION. usePlaceName turns
   * the last two into words for the screen.
   */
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

// How far from the middle of a locality a point may be and still be called
// "near" it. The localities are two to four kilometres apart, so this is about
// where one stops being the obvious name for a place and the next begins.
const NEAR_METRES = 2500;

/** Metres between two points, on a sphere: plenty for "which neighbourhood is this". */
function metresBetween(a: { lat: number; lng: number }, b: { lat: number; lng: number }): number {
  const radians = (degrees: number) => (degrees * Math.PI) / 180;
  const dLat = radians(b.lat - a.lat);
  const dLng = radians(b.lng - a.lng);
  const h = Math.sin(dLat / 2) ** 2 + Math.cos(radians(a.lat)) * Math.cos(radians(b.lat)) * Math.sin(dLng / 2) ** 2;
  return 2 * 6_371_000 * Math.asin(Math.sqrt(h));
}

/**
 * The locality a point is near, or null when it is not near any of them. It
 * is a name to show for a pin, never an address: "Near Gariahat" tells someone
 * the app has understood roughly where they are, which "Current location"
 * does not.
 */
export function localityNear(point: { lat: number; lng: number }): Place | null {
  let nearest: Place | null = null;
  let least = NEAR_METRES;
  for (const locality of LOCALITIES) {
    const metres = metresBetween(point, locality);
    if (metres <= least) {
      nearest = locality;
      least = metres;
    }
  }
  return nearest;
}

/**
 * Why the device's position could not be had: the browser has no way to give
 * one, the person (or their settings) said no, or it simply did not come.
 */
export type LocatingProblem = "unsupported" | "denied" | "unavailable";

/** Reads the reason out of what currentPosition rejected with. */
export function locatingProblem(reason: unknown): LocatingProblem {
  const code = reason instanceof Error ? reason.message : "";
  return code === "unsupported" || code === "denied" ? code : "unavailable";
}

/**
 * Asks the browser where the device is. Rejects with an Error whose message
 * is a LocatingProblem; the screen has the sentence for each.
 */
export function currentPosition(): Promise<{ lat: number; lng: number }> {
  return new Promise((resolve, reject) => {
    if (!("geolocation" in navigator)) {
      reject(new Error("unsupported" satisfies LocatingProblem));
      return;
    }
    navigator.geolocation.getCurrentPosition(
      (position) => resolve({ lat: position.coords.latitude, lng: position.coords.longitude }),
      (error) =>
        reject(new Error((error.code === error.PERMISSION_DENIED ? "denied" : "unavailable") satisfies LocatingProblem)),
      // maximumAge 0: a pin dropped for a delivery address has to be where the
      // device is now, not where it was when the browser last looked.
      { enableHighAccuracy: true, timeout: 10_000, maximumAge: 0 },
    );
  });
}
