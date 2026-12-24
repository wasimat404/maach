import type { Schemas } from "@maach/api-client";

import { api, describeError } from "@/lib/api";
import type { StoreProfile } from "@/lib/store";
import type { Messages } from "@/messages";

/**
 * Changes some of a shop's settings and returns the shop as it now stands, or
 * the words for why it could not be done. Only what is sent is changed.
 */
export async function changeSettings(settings: Schemas["StoreSettings"], errors: Messages["errors"]): Promise<{ shop: StoreProfile } | { refused: string }> {
  try {
    const { data, error, response } = await api.PATCH("/v1/vendor/profile", { body: settings });
    return data ? { shop: data } : { refused: describeError(error, response, errors) };
  } catch {
    return { refused: errors.network };
  }
}
