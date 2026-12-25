import type { Schemas } from "@maach/api-client";

import { api, describeError } from "@/lib/api";
import type { Step } from "@/lib/store-orders";
import type { Messages } from "@/messages";

type Order = Schemas["Order"];

/** What came of asking the API to do something to an order: the order as it now stands, or why not. */
export type Outcome = { order: Order } | { refused: string; moved: boolean };

// Each step is a route of its own, so that what a shop may do to an order is
// decided by the API one step at a time.
const ROUTES = {
  accept: "/v1/vendor/orders/{id}/accept",
  preparing: "/v1/vendor/orders/{id}/preparing",
  ready: "/v1/vendor/orders/{id}/ready",
  "out-for-delivery": "/v1/vendor/orders/{id}/out-for-delivery",
  delivered: "/v1/vendor/orders/{id}/delivered",
} as const satisfies Record<Step, string>;

/**
 * `moved` says the order was no longer where the shop thought it was: the
 * customer cancelled it, or it timed out, a moment before the button was
 * pressed. The screen then loads it again instead of only complaining.
 */
function refusal(error: Parameters<typeof describeError>[0], response: Response, errors: Messages["errors"]): Outcome {
  return { refused: describeError(error, response, errors), moved: response.status === 409 };
}

/** Moves an order on by one step. */
export async function takeStep(id: string, step: Step, errors: Messages["errors"]): Promise<Outcome> {
  try {
    const { data, error, response } = await api.POST(ROUTES[step], { params: { path: { id } } });
    return data ? { order: data } : refusal(error, response, errors);
  } catch {
    return { refused: errors.network, moved: false };
  }
}

/**
 * Records the cash a shop took for a delivered order. Safe to send again:
 * the same amount twice is one record, so a shop that never saw the answer
 * can press the button a second time.
 */
export async function recordCash(id: string, collectedPaise: number, note: string | undefined, errors: Messages["errors"]): Promise<Outcome> {
  try {
    const { data, error, response } = await api.POST("/v1/vendor/orders/{id}/cash", {
      params: { path: { id } },
      body: { collected_paise: collectedPaise, ...(note ? { note } : {}) },
    });
    return data ? { order: data } : refusal(error, response, errors);
  } catch {
    return { refused: errors.network, moved: false };
  }
}

/** Declines a new order, with the reason the customer will be told. */
export async function decline(id: string, reason: string, errors: Messages["errors"]): Promise<Outcome> {
  try {
    const { data, error, response } = await api.POST("/v1/vendor/orders/{id}/decline", { params: { path: { id } }, body: { reason } });
    return data ? { order: data } : refusal(error, response, errors);
  } catch {
    return { refused: errors.network, moved: false };
  }
}
