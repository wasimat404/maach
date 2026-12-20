"use client";

import * as React from "react";
import type { Schemas } from "@maach/api-client";

import { api, describeError, NETWORK_ERROR } from "@/lib/api";
import type { Place } from "@/lib/place";

type Offer = Schemas["Offer"];

type Offers =
  | { status: "loading" }
  // A place MAACH does not deliver to; it gets its own wording, not an error box.
  | { status: "elsewhere" }
  | { status: "failed"; message: string }
  | { status: "ready"; offers: Offer[]; nextCursor: string | null; loadingMore: boolean };

interface OfferFilter {
  /** Search text. Shorter than the API accepts counts as none. */
  query?: string;
  category?: Schemas["FishCategory"];
  /** How many to ask for at a time. */
  limit?: number;
}

// The API refuses searches shorter than this (catalog.MinQueryLength).
const MIN_QUERY_LENGTH = 2;

/**
 * What is on sale from the shops that deliver to a place: everything, or what
 * matches a search, of one kind of fish or all. Asked again whenever the place
 * or the filter changes; only the latest answer is kept.
 */
function useOffers(place: Place, { query = "", category, limit }: OfferFilter) {
  const [state, setState] = React.useState<Offers>({ status: "loading" });
  const latestRequest = React.useRef(0);
  const { lat, lng } = place;
  const q = [...query.trim()].length >= MIN_QUERY_LENGTH ? query.trim() : undefined;

  const load = React.useCallback(
    async (cursor: string | null, shown: Offer[]) => {
      const request = ++latestRequest.current;
      setState(cursor ? { status: "ready", offers: shown, nextCursor: cursor, loadingMore: true } : { status: "loading" });
      try {
        const { data, error, response } = await api.GET("/v1/search", {
          params: { query: { lat, lng, q, category, limit, cursor: cursor ?? undefined } },
        });
        if (request !== latestRequest.current) {
          return;
        }
        if (data) {
          setState({ status: "ready", offers: [...shown, ...data.items], nextCursor: data.next_cursor, loadingMore: false });
        } else if (error?.error.code === "outside_service_area") {
          setState({ status: "elsewhere" });
        } else {
          setState({ status: "failed", message: describeError(error, response) });
        }
      } catch {
        if (request === latestRequest.current) {
          setState({ status: "failed", message: NETWORK_ERROR });
        }
      }
    },
    [lat, lng, q, category, limit],
  );

  React.useEffect(() => {
    void load(null, []);
  }, [load]);

  return {
    state,
    /** Asks again from the start, after a failure. */
    retry: () => void load(null, []),
    /** Fetches the next page onto the end of what is shown. */
    more: () => {
      if (state.status === "ready" && state.nextCursor) {
        void load(state.nextCursor, state.offers);
      }
    },
  };
}

export { MIN_QUERY_LENGTH, useOffers };
export type { Offers };
