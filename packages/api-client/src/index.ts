// Typed client for the MAACH API. `schema.d.ts` is generated from
// services/api/openapi.yaml (`pnpm --filter @maach/api-client generate`); do not
// edit it by hand.
import createClient, { type Client } from "openapi-fetch";

import type { components, paths } from "./schema";

export type { components, paths };

/** Response and request body shapes, e.g. `Schemas["Vendor"]`. */
export type Schemas = components["schemas"];

/** The error envelope every non-2xx response carries. */
export type ApiError = Schemas["Error"];

export type ApiClient = Client<paths>;

/**
 * How long a request may go unanswered before it is given up on. The API
 * gives itself ten seconds for any request; twice that is a connection that
 * has stalled, and on a phone that is common: a tower handover, a lift, a
 * tunnel. Without a limit `fetch` waits for as long as the socket lasts,
 * which can be minutes, and the screen that asked shows its spinner for all
 * of them with nothing to press.
 */
export const REQUEST_TIMEOUT_MS = 20_000;

/**
 * `fetch`, given up on after `ms`. The rejection is a `TimeoutError`, which
 * callers treat as they treat any request that got no answer.
 *
 * Written with a controller and a timer, not `AbortSignal.any`: the phones
 * this app is for run browsers older than that.
 */
export function fetchWithin(ms: number, send: typeof fetch = fetch): typeof fetch {
  return async (input, init) => {
    const request = new Request(input, init);
    const controller = new AbortController();
    const giveUp = () => controller.abort(new DOMException("the request was not answered in time", "TimeoutError"));
    const timer = setTimeout(giveUp, ms);
    // Whoever made the request may still cancel it themselves.
    const cancel = () => controller.abort(request.signal.reason);
    if (request.signal.aborted) {
      cancel();
    } else {
      request.signal.addEventListener("abort", cancel, { once: true });
    }
    try {
      return await send(new Request(request, { signal: controller.signal }));
    } finally {
      clearTimeout(timer);
      request.signal.removeEventListener("abort", cancel);
    }
  };
}

/**
 * Creates a client for the API at `baseUrl`. Credentials are always included so
 * that the httpOnly refresh cookie reaches /v1/auth/refresh and /v1/auth/logout.
 * Every request is given up on after REQUEST_TIMEOUT_MS.
 */
export function createApiClient(baseUrl: string): ApiClient {
  return createClient<paths>({ baseUrl, credentials: "include", fetch: fetchWithin(REQUEST_TIMEOUT_MS) });
}
