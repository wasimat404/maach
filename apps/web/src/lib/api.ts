// The browser's connection to the MAACH API: one typed client, and the signed-in
// session it carries.
//
// The access token lives only in this module's memory, never in localStorage,
// so a script injected into the page cannot read it after the fact. The refresh
// token is an httpOnly cookie the page cannot see at all; a reload gets a new
// access token by calling /v1/auth/refresh.
import { createApiClient, type ApiError, type Schemas } from "@maach/api-client";

export type User = Schemas["User"];

export type SessionState =
  | { status: "loading" }
  | { status: "signed-out" }
  | { status: "signed-in"; user: User };

function apiUrl(): string {
  const url = process.env.NEXT_PUBLIC_API_URL;
  if (url) {
    return url.replace(/\/+$/, "");
  }
  if (process.env.NODE_ENV !== "production") {
    return "http://localhost:8080";
  }
  throw new Error("NEXT_PUBLIC_API_URL must be set when building for production");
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

/** Stores the result of a successful sign-in or refresh. */
export function acceptLogin(login: Schemas["Login"]) {
  access = { token: login.access, expiresAt: Date.now() + login.expires_in * 1000 };
  setState({ status: "signed-in", user: login.user });
}

function clearSession() {
  access = null;
  setState({ status: "signed-out" });
}

let refreshing: Promise<void> | null = null;

/**
 * Exchanges the refresh cookie for a new access token. Concurrent callers share
 * one request: the API rotates the cookie on every refresh, so two requests in
 * parallel would invalidate each other.
 */
export function refreshSession(): Promise<void> {
  refreshing ??= (async () => {
    try {
      const { data } = await api.POST("/v1/auth/refresh");
      if (data) {
        acceptLogin(data);
      } else {
        clearSession();
      }
    } catch {
      // The API could not be reached. Keep an existing session (its requests
      // will fail and say so); otherwise there is nothing to restore.
      if (state.status === "loading") {
        clearSession();
      }
    } finally {
      refreshing = null;
    }
  })();
  return refreshing;
}

/**
 * Ends the session on the server and in this tab. Screens call signOut in
 * lib/sign-out, which first does what needs the session to still be alive.
 */
export async function endSession(): Promise<void> {
  try {
    await api.POST("/v1/auth/logout");
  } finally {
    clearSession();
  }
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
