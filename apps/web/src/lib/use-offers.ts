"use client";

import * as React from "react";
import type { paths, Schemas } from "@maach/api-client";

import { api, describeError } from "@/lib/api";
import { useT } from "@/lib/i18n/provider";
import type { Place } from "@/lib/place";

type Offer = Schemas["Offer"];

type Offers =
  | { status: "loading" }
  // A place MAACH does not deliver to; it gets its own wording, not an error box.
  | { status: "elsewhere" }
  | { status: "failed"; message: string }
  | { status: "ready"; offers: Offer[]; nextCursor: string | null; loadingMore: boolean };

type Sort = NonNullable<NonNullable<paths["/v1/search"]["get"]["parameters"]["query"]>["sort"]>;

/** How a customer has asked for what is on sale to be narrowed and ordered. */
interface OfferFilter {
  /** Search text. Shorter than the API accepts counts as none. */
  query?: string;
  category?: Schemas["FishCategory"];
  habitat?: Schemas["FishHabitat"];
  cut?: Schemas["CutCode"];
  /** Bounds on the price per kilogram, in whole rupees. */
  minPrice?: number;
  maxPrice?: number;
  /** The least a shop's rating may be. */
  minRating?: number;
  /** Only what is on a deal now, what came in today, what was listed this week. */
  onDeal?: boolean;
  freshToday?: boolean;
  justListed?: boolean;
  sort?: Sort;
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
function useOffers(place: Place, filter: OfferFilter) {
  const [state, setState] = React.useState<Offers>({ status: "loading" });
  const latestRequest = React.useRef(0);
  // A failure's sentence is kept in the state, so it is part of what the list
  // is asked for with: a change of language asks again and words it afresh.
  const errors = useT().errors;
  const { lat, lng } = place;
  const { query = "", category, habitat, cut, minPrice, maxPrice, minRating, onDeal, freshToday, justListed, sort, limit } = filter;
  const q = [...query.trim()].length >= MIN_QUERY_LENGTH ? query.trim() : undefined;

  const load = React.useCallback(
    async (cursor: string | null, shown: Offer[]) => {
      const request = ++latestRequest.current;
      setState(cursor ? { status: "ready", offers: shown, nextCursor: cursor, loadingMore: true } : { status: "loading" });
      try {
        const { data, error, response } = await api.GET("/v1/search", {
          params: {
            query: {
              lat,
              lng,
              q,
              category,
              habitat,
              cut,
              // The API counts money in paise.
              min_price_paise: minPrice === undefined ? undefined : minPrice * 100,
              max_price_paise: maxPrice === undefined ? undefined : maxPrice * 100,
              min_rating: minRating,
              // Left out when off, so that a plain list is one address, and one cache entry, for everybody.
              on_deal: onDeal || undefined,
              fresh_today: freshToday || undefined,
              new: justListed || undefined,
              sort,
              limit,
              cursor: cursor ?? undefined,
            },
          },
        });
        if (request !== latestRequest.current) {
          return;
        }
        if (data) {
          setState({ status: "ready", offers: [...shown, ...data.items], nextCursor: data.next_cursor, loadingMore: false });
        } else if (error?.error.code === "outside_service_area") {
          setState({ status: "elsewhere" });
        } else {
          setState({ status: "failed", message: describeError(error, response, errors) });
        }
      } catch {
        if (request === latestRequest.current) {
          setState({ status: "failed", message: errors.network });
        }
      }
    },
    [lat, lng, q, category, habitat, cut, minPrice, maxPrice, minRating, onDeal, freshToday, justListed, sort, limit, errors],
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
export type { OfferFilter, Offers, Sort };
