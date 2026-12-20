"use client";

import * as React from "react";
import Link from "next/link";
import { Search } from "lucide-react";
import type { Schemas } from "@maach/api-client";

import { ItemCard } from "@/components/item-card";
import { ListSkeleton } from "@/components/list-skeleton";
import { PlaceBar } from "@/components/place-bar";
import { ShopStatus } from "@/components/shop-status";
import { TopBar } from "@/components/top-bar";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { api, describeError, NETWORK_ERROR } from "@/lib/api";
import { distance } from "@/lib/format";
import { stagger } from "@/lib/motion";
import { usePlace } from "@/lib/use-place";

type Offer = Schemas["Offer"];

type Results =
  | { status: "idle" }
  | { status: "loading" }
  | { status: "elsewhere" }
  | { status: "failed"; message: string }
  | { status: "ready"; query: string; offers: Offer[]; nextCursor: string | null; loadingMore: boolean };

// The API refuses searches shorter than this (catalog.MinQueryLength).
const MIN_QUERY_LENGTH = 2;
// Long enough that typing "ilish" is one request, short enough to feel live.
const SEARCH_DELAY_MS = 250;

function SearchScreen() {
  const place = usePlace();
  const [typed, setTyped] = React.useState("");
  const [query, setQuery] = React.useState("");
  const [results, setResults] = React.useState<Results>({ status: "idle" });
  const latestRequest = React.useRef(0);

  React.useEffect(() => {
    const text = typed.trim();
    const timer = window.setTimeout(() => setQuery([...text].length >= MIN_QUERY_LENGTH ? text : ""), SEARCH_DELAY_MS);
    return () => window.clearTimeout(timer);
  }, [typed]);

  const lat = place.status === "chosen" ? place.place.lat : undefined;
  const lng = place.status === "chosen" ? place.place.lng : undefined;

  const load = React.useCallback(
    async (q: string, cursor: string | null, shown: Offer[]) => {
      const request = ++latestRequest.current;
      if (!q || lat === undefined || lng === undefined) {
        setResults({ status: "idle" });
        return;
      }
      setResults(cursor ? { status: "ready", query: q, offers: shown, nextCursor: cursor, loadingMore: true } : { status: "loading" });
      try {
        const { data, error, response } = await api.GET("/v1/search", {
          params: { query: { q, lat, lng, cursor: cursor ?? undefined } },
        });
        if (request !== latestRequest.current) {
          return;
        }
        if (data) {
          setResults({ status: "ready", query: q, offers: [...shown, ...data.items], nextCursor: data.next_cursor, loadingMore: false });
        } else if (error?.error.code === "outside_service_area") {
          setResults({ status: "elsewhere" });
        } else {
          setResults({ status: "failed", message: describeError(error, response) });
        }
      } catch {
        if (request === latestRequest.current) {
          setResults({ status: "failed", message: NETWORK_ERROR });
        }
      }
    },
    [lat, lng],
  );

  React.useEffect(() => {
    void load(query, null, []);
  }, [query, load]);

  return (
    <main className="pb-10">
      <TopBar title="Search" subtitle="Fish from the shops that reach you" back={{ href: "/", label: "All shops" }} />

      <div className="px-gutter pt-5">
        {place.status === "none" ? (
          <Card elevation="raised" className="animate-rise">
            <h2 className="text-xl text-text">Choose where to deliver first</h2>
            <p className="mt-2 text-sm text-text-secondary">Search looks through the fish shops that reach you.</p>
            <Button asChild className="mt-4">
              <Link href="/">Choose a place</Link>
            </Button>
          </Card>
        ) : null}

        {place.status === "chosen" ? (
          <>
            <PlaceBar place={place.place} />
            <label htmlFor="search" className="sr-only">
              Search for a fish
            </label>
            <div className="relative mt-4">
              <Search
                className="pointer-events-none absolute left-4 top-1/2 size-5 -translate-y-1/2 text-primary"
                aria-hidden="true"
              />
              <Input
                id="search"
                type="search"
                className="h-14 rounded-card border-transparent pl-12 shadow-raised"
                value={typed}
                onChange={(event) => setTyped(event.target.value)}
                placeholder="Ilish, rui, chingri…"
                autoFocus
              />
            </div>

            <div aria-live="polite">
              {results.status === "idle" ? (
                <p className="mt-6 text-sm text-text-secondary">
                  Type a fish in English or Bengali. Close spellings work too: hilsha finds ilish.
                </p>
              ) : null}
              {results.status === "elsewhere" ? (
                <p className="mt-6 text-sm text-text-secondary">
                  MAACH delivers in Kolkata, Howrah, Salt Lake and New Town. Choose a place there to search its shops.
                </p>
              ) : null}
              {results.status === "ready" && results.offers.length === 0 ? (
                <p className="mt-6 text-sm text-text-secondary">
                  No shop delivering to {place.place.label} has “{results.query}” today.
                </p>
              ) : null}
            </div>

            {results.status === "loading" ? (
              <div className="mt-6">
                <ListSkeleton label="Searching…" rows={2} />
              </div>
            ) : null}

            {results.status === "failed" ? (
              <div className="mt-6">
                <p role="alert" className="rounded-card bg-danger-soft p-4 text-sm text-danger">
                  {results.message}
                </p>
                <Button variant="secondary" className="mt-4" onClick={() => void load(query, null, [])}>
                  Try again
                </Button>
              </div>
            ) : null}

            {results.status === "ready" && results.offers.length > 0 ? (
              <>
                <ul className="mt-6 grid gap-card-gap">
                  {results.offers.map((offer, index) => (
                    <li key={offer.item.id} className="animate-rise" style={stagger(index)}>
                      <Link
                        href={`/v/${offer.shop.slug}`}
                        data-ripple=""
                        className="lift relative block rounded-card focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                      >
                        <ItemCard
                          item={offer.item}
                          footer={
                            <div className="mt-4 border-t border-border pt-3">
                              <p className="flex items-baseline justify-between gap-3">
                                <span className="font-heading text-primary">{offer.shop.name}</span>
                                {offer.shop.distance_m !== null ? (
                                  <span className="tabular shrink-0 text-sm text-text-secondary">
                                    {distance(offer.shop.distance_m)}
                                  </span>
                                ) : null}
                              </p>
                              <div className="mt-2">
                                <ShopStatus shop={offer.shop} />
                              </div>
                            </div>
                          }
                        />
                      </Link>
                    </li>
                  ))}
                </ul>
                {results.nextCursor ? (
                  <Button
                    variant="secondary"
                    fullWidth
                    className="mt-4"
                    disabled={results.loadingMore}
                    onClick={() => void load(results.query, results.nextCursor, results.offers)}
                  >
                    {results.loadingMore ? "Loading…" : "Show more results"}
                  </Button>
                ) : null}
              </>
            ) : null}
          </>
        ) : null}
      </div>
    </main>
  );
}

export { SearchScreen };
