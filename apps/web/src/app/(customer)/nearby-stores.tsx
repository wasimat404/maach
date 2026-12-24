"use client";

import * as React from "react";
import type { ApiError, Schemas } from "@maach/api-client";

import { deliveryTerms, ShopRating, ShopStatus, UsualDelivery } from "@/components/shop-status";
import { Button } from "@/components/ui/button";
import { Card, CardLink } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { api, describeError } from "@/lib/api";
import { useAgainWhenOnline } from "@/lib/connection";
import { initials } from "@/lib/format";
import { useFormat, useT } from "@/lib/i18n/provider";
import { stagger } from "@/lib/motion";
import type { Place } from "@/lib/place";
import { keyFor, recall, remember } from "@/lib/remembered";
import { usePlaceName } from "@/lib/use-place-name";

type Shop = Schemas["Shop"];

type Listing =
  | { status: "loading" }
  | { status: "ready"; shops: Shop[]; nextCursor: string | null; loadingMore: boolean }
  // "elsewhere" is a place we do not serve; it gets its own wording, not an error box.
  | { status: "elsewhere" }
  // The API's refusal and its headers, or nothing when the API was not reached:
  // kept so that the sentence follows the language if that is changed.
  | { status: "failed"; refusal: { error: ApiError | undefined; response: Response } | null };

/** A list that is on screen. */
type Shown = Extract<Listing, { status: "ready" }>;

/** The stores that deliver to a place: open ones first, then nearest first. */
function NearbyStores({ place }: { place: Place }) {
  // A list shown before is shown again at once and asked for behind it.
  const key = keyFor("shops", { lat: place.lat, lng: place.lng });
  const [listing, setListing] = React.useState<Listing>(() => recall<Shown>(key) ?? { status: "loading" });
  // Only the latest request may write to state; one for a previous place is dropped.
  const latestRequest = React.useRef(0);
  const words = useT();
  const t = words.home.shops;
  const f = useFormat();
  const where = usePlaceName()(place);

  const load = React.useCallback(
    async (cursor: string | null, shown: Shop[]) => {
      const request = ++latestRequest.current;
      const seen = cursor ? undefined : recall<Shown>(key);
      setListing(cursor ? { status: "ready", shops: shown, nextCursor: cursor, loadingMore: true } : (seen ?? { status: "loading" }));
      try {
        const { data, error, response } = await api.GET("/v1/vendors", {
          params: { query: { lat: place.lat, lng: place.lng, cursor: cursor ?? undefined } },
        });
        if (request !== latestRequest.current) {
          return;
        }
        if (data) {
          const next: Shown = { status: "ready", shops: [...shown, ...data.items], nextCursor: data.next_cursor, loadingMore: false };
          if (!cursor) {
            remember(key, next);
          }
          setListing(next);
        } else if (error?.error.code === "outside_service_area") {
          setListing({ status: "elsewhere" });
        } else if (!seen) {
          setListing({ status: "failed", refusal: { error, response } });
        }
        // A refresh that fails leaves the list that was showing.
      } catch {
        if (request === latestRequest.current && !seen) {
          setListing({ status: "failed", refusal: null });
        }
      }
    },
    [place.lat, place.lng, key],
  );

  React.useEffect(() => {
    void load(null, []);
  }, [load]);
  useAgainWhenOnline(listing.status === "failed", () => void load(null, []));

  if (listing.status === "loading") {
    return (
      <div className="mt-8">
        <p className="sr-only" aria-live="polite">
          {t.finding(where)}
        </p>
        <Skeleton className="h-6 w-3/4" />
        <div className="mt-4 grid gap-card-gap">
          {[0, 1, 2].map((row) => (
            <Card key={row} elevation="raised" className="flex gap-4">
              <Skeleton className="size-12 shrink-0 rounded-card" />
              <div className="flex-1">
                <Skeleton className="w-2/3" />
                <Skeleton className="mt-3 w-full" />
                <Skeleton className="mt-3 w-1/2" />
              </div>
            </Card>
          ))}
        </div>
      </div>
    );
  }

  if (listing.status === "elsewhere") {
    return (
      <Card elevation="raised" className="mt-8 animate-rise">
        <h2 className="text-xl text-text">{t.elsewhereHeading}</h2>
        <p className="mt-2 text-sm text-text-secondary">{t.elsewhereLine}</p>
      </Card>
    );
  }

  if (listing.status === "failed") {
    return (
      <div className="mt-8">
        <p role="alert" className="rounded-card bg-danger-soft p-4 text-sm text-danger">
          {listing.refusal
            ? describeError(listing.refusal.error, listing.refusal.response, words.errors)
            : words.errors.network}
        </p>
        <Button variant="secondary" className="mt-4" onClick={() => void load(null, [])}>
          {words.chrome.tryAgain}
        </Button>
      </div>
    );
  }

  if (listing.shops.length === 0) {
    return (
      <Card elevation="raised" className="mt-8 animate-rise">
        <h2 className="text-xl text-text">{t.noneHeading}</h2>
        <p className="mt-2 text-sm text-text-secondary">{t.noneLine(where)}</p>
      </Card>
    );
  }

  return (
    <section aria-labelledby="nearby-heading" className="mt-8">
      <h2 id="nearby-heading" className="text-xl text-text">
        {t.heading(where)}
      </h2>
      <ul className="mt-4 grid gap-card-gap">
        {listing.shops.map((shop, index) => (
          <li key={shop.id} className="animate-rise" style={stagger(index)}>
            <CardLink href={`/v/${shop.slug}`} className="flex gap-4">
              {/* No shop has a photo yet, so its initials stand in for one. */}
              <span
                className="flex size-12 shrink-0 items-center justify-center rounded-card bg-primary-soft font-heading text-primary"
                aria-hidden="true"
              >
                {initials(shop.name)}
              </span>
              <div className="min-w-0 flex-1">
                <h3 className="font-heading text-text">{shop.name}</h3>
                {shop.description ? <p className="mt-1 text-sm text-text-secondary">{shop.description}</p> : null}
                <div className="mt-3 flex flex-wrap items-center gap-x-3 gap-y-2">
                  <ShopStatus shop={shop} />
                  <ShopRating shop={shop} />
                  <UsualDelivery shop={shop} />
                </div>
                <p className="tabular mt-2 text-sm text-text-secondary">
                  {shop.distance_m !== null ? `${f.distance(shop.distance_m)} · ` : ""}
                  {deliveryTerms(shop, words.shopStatus)}
                </p>
              </div>
            </CardLink>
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
          {listing.loadingMore ? words.chrome.loading : t.more}
        </Button>
      ) : null}
    </section>
  );
}

export { NearbyStores };
