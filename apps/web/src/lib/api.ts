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
import { errors as english } from "@/messages/en/errors";

/** The sentences describeError chooses among; every language has the same set. */
type ErrorWords = typeof english;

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

// Set when a visit could not find out whether anyone is signed in, because
// the API could not be asked. The screens are shown as signed out meanwhile,
// since there is no token to send, but nothing has been learned about the
// session: the question is asked again when the connection is back.
let restoreUnanswered = false;

if (typeof window !== "undefined") {
  const askAgain = () => {
    if (restoreUnanswered && state.status === "signed-out" && document.visibilityState === "visible") {
      void refreshSession();
    }
  };
  window.addEventListener("online", askAgain);
  document.addEventListener("visibilitychange", askAgain);
}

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
        restoreUnanswered = false;
        acceptLogin(data);
      } else if (response.status === 401 || response.status === 403) {
        // The API has said this session is over.
        restoreUnanswered = false;
        clearSession();
      } else {
        // The API is having trouble, which says nothing about the session.
        unanswered();
      }
    } catch {
      // The API could not be reached, which says nothing about it either.
      unanswered();
    } finally {
      refreshing = null;
    }
  })();
  return refreshing;
}

/**
 * What a refresh that got no answer leaves behind. An existing session is
 * kept: its next request will try again. A visit that was still finding out
 * is shown as signed out, with nothing of the person's cleared away, and asks
 * again when the phone is back online or the app comes back to the front.
 */
function unanswered() {
  if (state.status === "loading" || state.status === "signed-out") {
    restoreUnanswered = true;
  }
  if (state.status === "loading") {
    setState({ status: "signed-out" });
  }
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
    if (state.status === "signed-in" && (!access || Date.now() > access.expiresAt - REFRESH_MARGIN_MS)) {
      await refreshSession();
    }
    if (access && Date.now() >= access.expiresAt) {
      // The token has run out and could not be renewed just now. Sending it
      // would only be refused, and a refusal reads as "your session is
      // over". The truth is that the API could not be reached.
      throw new TypeError("the session could not be refreshed");
    }
    if (access) {
      request.headers.set("Authorization", `Bearer ${access.token}`);
    }
    return request;
  },
  async onResponse({ response, schemaPath }) {
    if (response.status === 401 && !schemaPath.startsWith("/v1/auth/") && state.status === "signed-in") {
      // This token was refused. Whether the session is over is for the
      // refresh endpoint to say: it ends the session here if it also answers
      // 401, and otherwise the person is still signed in and only this one
      // request failed. Ending the session on any 401 threw away a cart for
      // a token that had merely expired on the way.
      access = null;
      await refreshSession();
    }
    return undefined;
  },
});

/**
 * Opens a long-lived GET that the typed client cannot model (the live order
 * stream), with the same access token the client would send.
 */
export async function openStream(path: string, signal: AbortSignal): Promise<Response> {
  if (state.status === "signed-in" && (!access || Date.now() > access.expiresAt - REFRESH_MARGIN_MS)) {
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

/**
 * A sentence a person can act on, for a failed API call, in the words given:
 * a customer's screen passes its own language's (`useT().errors`); the staff
 * screens, which are English, pass none.
 */
export function describeError(failure: ApiError | undefined, response: Response | undefined, words: ErrorWords = english): string {
  // A proxy in front of the API answers in its own words, not the API's: a
  // page of HTML for a 502, which arrives here as a string. Only the API's
  // own envelope is read; anything else is an error nobody can describe.
  const error = typeof failure === "object" && failure !== null && typeof failure.error === "object" ? failure : undefined;
  const code = error?.error.code;
  if (code === "rate_limited") {
    const seconds = Number(response?.headers.get("Retry-After"));
    return Number.isFinite(seconds) && seconds > 0 ? words.rateLimitedFor(Math.ceil(seconds / 60)) : words.rateLimited;
  }
  if (code === "validation_failed") {
    const first = Object.entries(error?.error.fields ?? {})[0];
    return first ? words.invalidField(first[0].replaceAll("_", " "), first[1]) : words.invalid;
  }
  if (code !== undefined && Object.hasOwn(words.codes, code)) {
    return words.codes[code as keyof ErrorWords["codes"]];
  }
  return error?.error.message ? words.unknownBecause(error.error.message) : words.unknown;
}

// The English sentences, for the staff screens. A customer's screen takes
// these from its own language: `useT().errors.network`.
export const NETWORK_ERROR = english.network;

export const SIGN_OUT_FAILED = english.signOutFailed;
