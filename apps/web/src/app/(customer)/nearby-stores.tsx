"use client";

import * as React from "react";
import Link from "next/link";
import type { Schemas } from "@maach/api-client";

import { deliveryTerms, ShopRating, ShopStatus } from "@/components/shop-status";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { api, describeError, NETWORK_ERROR } from "@/lib/api";
import { distance } from "@/lib/format";
import type { Place } from "@/lib/place";

type Shop = Schemas["Shop"];

type Listing =
  | { status: "loading" }
  | { status: "ready"; shops: Shop[]; nextCursor: string | null; loadingMore: boolean }
  // "elsewhere" is a place we do not serve; it gets its own wording, not an error box.
  | { status: "elsewhere" }
  | { status: "failed"; message: string };

/** The stores that deliver to a place: open ones first, then nearest first. */
function NearbyStores({ place }: { place: Place }) {
  const [listing, setListing] = React.useState<Listing>({ status: "loading" });
  // Only the latest request may write to state; one for a previous place is dropped.
  const latestRequest = React.useRef(0);

  const load = React.useCallback(
    async (cursor: string | null, shown: Shop[]) => {
      const request = ++latestRequest.current;
      setListing(cursor ? { status: "ready", shops: shown, nextCursor: cursor, loadingMore: true } : { status: "loading" });
      try {
        const { data, error, response } = await api.GET("/v1/vendors", {
          params: { query: { lat: place.lat, lng: place.lng, cursor: cursor ?? undefined } },
        });
        if (request !== latestRequest.current) {
          return;
        }
        if (data) {
          setListing({ status: "ready", shops: [...shown, ...data.items], nextCursor: data.next_cursor, loadingMore: false });
        } else if (error?.error.code === "outside_service_area") {
          setListing({ status: "elsewhere" });
        } else {
          setListing({ status: "failed", message: describeError(error, response) });
        }
      } catch {
        if (request === latestRequest.current) {
          setListing({ status: "failed", message: NETWORK_ERROR });
        }
      }
    },
    [place.lat, place.lng],
  );

  React.useEffect(() => {
    void load(null, []);
  }, [load]);

  if (listing.status === "loading") {
    return (
      <p className="mt-8 text-sm text-text-secondary" aria-live="polite">
        Finding fish shops near {place.label}…
      </p>
    );
  }

  if (listing.status === "elsewhere") {
    return (
      <Card className="mt-8">
        <h2 className="text-xl text-text">We are not there yet</h2>
        <p className="mt-2 text-sm text-text-secondary">
          MAACH delivers in Kolkata, Howrah, Salt Lake and New Town. Choose a place there to see its fish shops.
        </p>
      </Card>
    );
  }

  if (listing.status === "failed") {
    return (
      <div className="mt-8">
        <p role="alert" className="rounded-card bg-danger-soft p-4 text-sm text-danger">
          {listing.message}
        </p>
        <Button variant="secondary" className="mt-4" onClick={() => void load(null, [])}>
          Try again
        </Button>
      </div>
    );
  }

  if (listing.shops.length === 0) {
    return (
      <Card className="mt-8">
        <h2 className="text-xl text-text">No fish shops deliver here yet</h2>
        <p className="mt-2 text-sm text-text-secondary">
          Nobody reaches {place.label} at the moment. Try a nearby area, or check back soon.
        </p>
      </Card>
    );
  }

  return (
    <section aria-labelledby="nearby-heading" className="mt-8">
      <h1 id="nearby-heading" className="text-xl text-text">
        Fish shops delivering to {place.label}
      </h1>
      <ul className="mt-4 grid gap-card-gap">
        {listing.shops.map((shop) => (
          <li key={shop.id}>
            <Link
              href={`/v/${shop.slug}`}
              className="block rounded-card focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
            >
              <Card className="transition-colors hover:border-primary">
                <div className="flex items-start justify-between gap-3">
                  <h2 className="font-heading text-text">{shop.name}</h2>
                  {shop.distance_m !== null ? (
                    <span className="shrink-0 text-sm text-text-secondary">{distance(shop.distance_m)}</span>
                  ) : null}
                </div>
                {shop.description ? <p className="mt-1 text-sm text-text-secondary">{shop.description}</p> : null}
                <div className="mt-3 flex flex-wrap items-center gap-x-3 gap-y-2">
                  <ShopStatus shop={shop} />
                  <ShopRating shop={shop} />
                </div>
                <p className="mt-2 text-sm text-text-secondary">{deliveryTerms(shop)}</p>
              </Card>
            </Link>
          </li>
        ))}
      </ul>
      {listing.nextCursor ? (
        <Button
          variant="secondary"
          fullWidth
          className="mt-4"
          disabled={listing.loadingMore}
          onClick={() => void load(listing.nextCursor, listing.shops)}
        >
          {listing.loadingMore ? "Loading…" : "Show more shops"}
        </Button>
      ) : null}
    </section>
  );
}

export { NearbyStores };
