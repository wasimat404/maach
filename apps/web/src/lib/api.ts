// The browser's connection to the MAACH API: one typed client, and the signed-in
// session it carries.
//
// The access token lives only in this module's memory, never in localStorage,
// so a script injected into the page cannot read it after the fact. The refresh
// token is an httpOnly cookie the page cannot see at all; a reload gets a new
// access token by calling /v1/auth/refresh.
import { createApiClient, type ApiError, type Schemas } from "@maach/api-client";

import { clearCart } from "@/lib/cart";
import { forgetJustPlaced } from "@/lib/just-placed";
import { choosePlace, getPlace } from "@/lib/place";

export type User = Schemas["User"];

export type SessionState =
  | { status: "loading" }
  | { status: "signed-out" }
  | { status: "signed-in"; user: User };

function apiUrl(): string {
  const url = process.env.NEXT_PUBLIC_API_URL;
  if (!url) {
    if (process.env.NODE_ENV !== "production") {
      return "http://localhost:8080";
    }
    throw new Error("NEXT_PUBLIC_API_URL must be set when building for production");
  }
  // Every request carries the access token. Over plain http anyone on the
  // way could read it, so a production build takes that only for this machine.
  const { protocol, hostname } = new URL(url);
  const local = hostname === "localhost" || hostname === "127.0.0.1";
  if (process.env.NODE_ENV === "production" && protocol !== "https:" && !local) {
    throw new Error("NEXT_PUBLIC_API_URL must be an https URL when building for production");
  }
  return url.replace(/\/+$/, "");
}

export const api = createApiClient(apiUrl());

// Refresh this long before the access token expires, so a request never leaves
// with a token that dies in flight.
const REFRESH_MARGIN_MS = 30_000;

const LOADING: SessionState = { status: "loading" };
let state: SessionState = LOADING;
let access: { token: string; expiresAt: number } | null = null;
const listeners = new Set<() => void>();

function setState(next: SessionState) {
  state = next;
  for (const listener of listeners) {
    listener();
  }
}

// Set while somebody is signed in on this browser, so that a visit which
// finds their session gone still knows there is something of theirs to clear
// away. It says only that; who it was is not kept.
const SIGNED_IN_KEY = "maach.signed-in";

function markSignedIn(signedIn: boolean) {
  try {
    if (signedIn) {
      window.localStorage.setItem(SIGNED_IN_KEY, "1");
    } else {
      window.localStorage.removeItem(SIGNED_IN_KEY);
    }
  } catch {
    // Without storage there is no cart or place kept either.
  }
}

function someoneWasSignedIn(): boolean {
  try {
    return window.localStorage.getItem(SIGNED_IN_KEY) !== null;
  } catch {
    return false;
  }
}

// The other tabs of this browser share the refresh cookie but not this
// module's memory. They are told when a session starts or ends, so that
// signing out in one tab signs out all of them at once and not whenever each
// one's token happens to run out.
const tabs = typeof BroadcastChannel === "undefined" ? null : new BroadcastChannel("maach.session");

if (tabs) {
  tabs.onmessage = (event: MessageEvent<unknown>) => {
    if (event.data === "ended") {
      access = null;
      if (state.status !== "signed-out") {
        setState({ status: "signed-out" });
      }
    } else if (event.data === "started" && state.status !== "signed-in") {
      void refreshSession();
    }
  };
}

/** Stores the result of a successful sign-in or refresh. */
export function acceptLogin(login: Schemas["Login"]) {
  const arriving = state.status !== "signed-in";
  access = { token: login.access, expiresAt: Date.now() + login.expires_in * 1000 };
  markSignedIn(true);
  setState({ status: "signed-in", user: login.user });
  if (arriving) {
    tabs?.postMessage("started");
  }
}

/**
 * Removes from this browser what belonged to whoever was signed in: their
 * cart, the saved address they were browsing from (its label and the exact
 * spot of their home), the order they had just placed, and this browser's
 * place among the devices that are sent their order news. The next person to
 * pick up the phone must find none of it. A place that is only a
 * neighbourhood, or a theme, says nothing about anyone and stays.
 */
function forgetThePerson() {
  clearCart();
  const place = getPlace();
  if (place.status === "chosen" && place.place.addressId) {
    choosePlace(null);
  }
  forgetJustPlaced();
  markSignedIn(false);
  if ("serviceWorker" in navigator) {
    // Best effort, and only here: the API cannot be told once the session is gone.
    void navigator.serviceWorker
      .getRegistration("/sw.js")
      .then((registration) => registration?.pushManager.getSubscription())
      .then((subscription) => subscription?.unsubscribe())
      .catch(() => undefined);
  }
}

function clearSession() {
  access = null;
  if (state.status === "signed-in" || someoneWasSignedIn()) {
    forgetThePerson();
    tabs?.postMessage("ended");
  }
  setState({ status: "signed-out" });
}

/**
 * Runs task while no other tab of this browser is running one. A refresh
 * rotates the cookie all tabs share; two at once would each be using a token
 * the other had just retired, and the loser's answer signs the person out.
 * Browsers without the Locks API run it straight away, as before.
 */
function oneTabAtATime<T>(task: () => Promise<T>): Promise<T> {
  if (typeof navigator === "undefined" || !navigator.locks) {
    return task();
  }
  // The lock resolves to whatever the task does; its own typing loses that.
  return navigator.locks.request("maach.refresh", task) as Promise<T>;
}

let refreshing: Promise<void> | null = null;

/**
 * Exchanges the refresh cookie for a new access token. Concurrent callers
 * share one request, in this tab and across tabs: the API rotates the cookie
 * on every refresh, so two requests in parallel would invalidate each other.
 */
export function refreshSession(): Promise<void> {
  refreshing ??= (async () => {
    try {
      const { data, response } = await oneTabAtATime(() => api.POST("/v1/auth/refresh"));
      if (data) {
        acceptLogin(data);
      } else if (response.status === 401 || response.status === 403) {
        // The API has said this session is over.
        clearSession();
      } else if (state.status === "loading") {
        // The API is having trouble, which says nothing about the session.
        // There is none to show for now; the next visit asks again.
        setState({ status: "signed-out" });
      }
    } catch {
      // The API could not be reached. Keep an existing session (its requests
      // will fail and say so); otherwise there is nothing to restore.
      if (state.status === "loading") {
        setState({ status: "signed-out" });
      }
    } finally {
      refreshing = null;
    }
  })();
  return refreshing;
}

/**
 * Ends the session on the server and then in this browser. Screens call
 * signOut in lib/sign-out, which first does what needs the session to still
 * be alive.
 *
 * It throws when the API did not confirm. Showing "signed out" over a session
 * the server still honours would be a lie that the next person to open the
 * app could walk through: a reload would sign them in as the one who left.
 */
export async function endSession(): Promise<void> {
  const { response } = await api.POST("/v1/auth/logout");
  if (!response.ok && response.status !== 401) {
    throw new Error(`sign-out was not confirmed: ${response.status}`);
  }
  clearSession();
}

api.use({
  async onRequest({ request, schemaPath }) {
    if (schemaPath.startsWith("/v1/auth/")) {
      return undefined;
    }
    if (access && Date.now() > access.expiresAt - REFRESH_MARGIN_MS) {
      await refreshSession();
    }
    if (access) {
      request.headers.set("Authorization", `Bearer ${access.token}`);
    }
    return request;
  },
  onResponse({ response, schemaPath }) {
    if (response.status === 401 && !schemaPath.startsWith("/v1/auth/")) {
      clearSession();
    }
    return undefined;
  },
});

/**
 * Opens a long-lived GET that the typed client cannot model (the live order
 * stream), with the same access token the client would send.
 */
export async function openStream(path: string, signal: AbortSignal): Promise<Response> {
  if (access && Date.now() > access.expiresAt - REFRESH_MARGIN_MS) {
    await refreshSession();
  }
  return fetch(apiUrl() + path, {
    signal,
    headers: { Accept: "text/event-stream", ...(access ? { Authorization: `Bearer ${access.token}` } : {}) },
  });
}

export function subscribeToSession(listener: () => void): () => void {
  listeners.add(listener);
  // The first component to care about the session restores it from the cookie.
  if (state.status === "loading") {
    void refreshSession();
  }
  return () => {
    listeners.delete(listener);
  };
}

export function getSession(): SessionState {
  return state;
}

export function getServerSession(): SessionState {
  return LOADING;
}

/** A sentence a person can act on, for a failed API call. */
export function describeError(error: ApiError | undefined, response: Response | undefined): string {
  const code = error?.error.code;
  switch (code) {
    case "rate_limited": {
      const seconds = Number(response?.headers.get("Retry-After"));
      if (Number.isFinite(seconds) && seconds > 0) {
        const minutes = Math.ceil(seconds / 60);
        return `Too many attempts. Try again in ${minutes} ${minutes === 1 ? "minute" : "minutes"}.`;
      }
      return "Too many attempts. Try again later.";
    }
    case "otp_delivery_failed":
      return "We could not send the code. Try again in a moment.";
    case "invalid_otp":
      return "That code is not right, or it has expired.";
    case "otp_attempts_exceeded":
      return "Too many wrong codes. Request a new one.";
    case "account_suspended":
      return "This account has been suspended. Contact support.";
    case "validation_failed": {
      const fields = Object.entries(error?.error.fields ?? {});
      const first = fields[0];
      return first ? `${first[0].replaceAll("_", " ")} ${first[1]}.` : "Some details are not valid.";
    }
    case "invalid_transition":
      return "This has changed since the page was loaded. Reload and try again.";
    case "already_reviewed":
      return "You have already reviewed this order.";
    case "order_not_delivered":
      return "You can review an order once it has been delivered.";
    case "outside_service_area":
      return "MAACH does not deliver there yet. We serve Kolkata, Howrah, Salt Lake and New Town.";
    case "address_limit_reached":
      return "You have saved the most addresses an account can hold. Remove one to add another.";
    case "store_closed":
      return "This shop is not taking orders right now.";
    case "price_changed":
      return "The shop changed a price while you were ordering. Check the new total and order again.";
    case "too_many_open_orders":
      return "You already have three orders on the way. You can order again once one arrives.";
    case "ordering_paused":
      return "Several of your recent orders were cancelled or declined, so ordering is paused until tomorrow.";
    case "own_store":
      return "This is your own shop. Sign in with another number to order as a customer.";
    case "documents_locked":
      return "This shop has been reviewed. Contact support to change its documents.";
    case "below_minimum_order":
      return "Your cart is below this shop's minimum order.";
    case "outside_delivery_area":
      return "This shop does not deliver to that address.";
    case "address_not_found":
      return "That address is no longer in your address book. Choose another.";
    case "payment_method_unavailable":
      return "This shop cannot take that kind of payment for this order.";
    case "order_too_large":
      return "An order can be worth at most ₹1,00,000. Remove something and try again.";
    case "store_not_found":
      return "This shop is no longer on MAACH.";
    case "cart_invalid":
      return "Some of the fish in your cart cannot be ordered as it is. See below.";
    case "too_many_streams":
      return "You are following several orders already. Close another tab to follow this one live.";
    case "slug_taken":
      return "Another fish already uses that link name. Choose a different one.";
    case "forbidden":
      return "This account is not allowed to do that.";
    default:
      return error?.error.message ? `Something went wrong: ${error.error.message}.` : "Something went wrong. Try again.";
  }
}

export const NETWORK_ERROR = "Could not reach MAACH. Check your connection and try again.";

export const SIGN_OUT_FAILED = "Could not sign you out. Check your connection and try again.";
