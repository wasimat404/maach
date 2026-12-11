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
 * Creates a client for the API at `baseUrl`. Credentials are always included so
 * that the httpOnly refresh cookie reaches /v1/auth/refresh and /v1/auth/logout.
 */
export function createApiClient(baseUrl: string): ApiClient {
  return createClient<paths>({ baseUrl, credentials: "include" });
}
