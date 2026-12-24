"use client";

import * as React from "react";
import type { Schemas } from "@maach/api-client";

import { PartRatings, Stars } from "@/components/order-review";
import { PhotoStrip } from "@/components/review-photos";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { api } from "@/lib/api";
import { useFormat, useT } from "@/lib/i18n/provider";
import { stagger } from "@/lib/motion";

type Review = Schemas["ShopReview"];

type Listing =
  | { status: "loading" }
  | { status: "failed" }
  | { status: "ready"; reviews: Review[]; nextCursor: string | null; loadingMore: boolean };

/**
 * What customers have said of a shop, newest first, at the foot of its page.
 * Nobody is named: a review says what an order was like, not who ordered it.
 */
function ShopReviews({ slug, count }: { slug: string; count: number }) {
  const words = useT();
  const t = words.reviews.shop;
  const f = useFormat();
  const [listing, setListing] = React.useState<Listing>({ status: "loading" });

  const load = React.useCallback(
    async (cursor: string | null, shown: Review[]) => {
      setListing(cursor ? { status: "ready", reviews: shown, nextCursor: cursor, loadingMore: true } : { status: "loading" });
      try {
        const { data } = await api.GET("/v1/vendors/{slug}/reviews", {
          params: { path: { slug }, query: { cursor: cursor ?? undefined } },
        });
        setListing(
          data
            ? { status: "ready", reviews: [...shown, ...data.items], nextCursor: data.next_cursor, loadingMore: false }
            : { status: "failed" },
        );
      } catch {
        setListing({ status: "failed" });
      }
    },
    [slug],
  );

  React.useEffect(() => {
    void load(null, []);
  }, [load]);

  return (
    <section aria-labelledby="reviews-heading" className="mt-8">
      <div className="flex items-baseline justify-between gap-3">
        <h2 id="reviews-heading" className="text-xl text-text">
          {t.heading}
        </h2>
        {count > 0 ? <p className="tabular text-sm text-text-secondary">{t.count(count)}</p> : null}
      </div>

      {listing.status === "loading" ? (
        <>
          <p className="sr-only" aria-live="polite">
            {words.chrome.loading}
          </p>
          <Card elevation="raised" className="mt-4">
            <Skeleton className="w-1/3" />
            <Skeleton className="mt-3 w-full" />
          </Card>
        </>
      ) : null}

      {listing.status === "failed" ? (
        <div className="mt-3">
          <p role="alert" className="text-sm text-text-secondary">
            {t.failed}
          </p>
          <Button variant="secondary" className="mt-3" onClick={() => void load(null, [])}>
            {words.chrome.tryAgain}
          </Button>
        </div>
      ) : null}

      {listing.status === "ready" && listing.reviews.length === 0 ? (
        <p className="mt-3 text-sm text-text-secondary">{t.none}</p>
      ) : null}

      {listing.status === "ready" && listing.reviews.length > 0 ? (
        <>
          <ul className="mt-4 grid gap-card-gap">
            {listing.reviews.map((review, index) => (
              <li key={review.id} className="animate-rise" style={stagger(index)}>
                <Card elevation="raised">
                  <div className="flex items-center justify-between gap-3">
                    <Stars rating={review.rating} />
                    <time dateTime={review.created_at} className="text-xs text-text-muted">
                      {f.calendarDay(review.created_at)}
                    </time>
                  </div>
                  <PartRatings fish={review.fish_rating} delivery={review.delivery_rating} className="mt-2" />
                  {review.text ? <p className="mt-2 text-sm text-text">{review.text}</p> : null}
                  <PhotoStrip photos={review.photos} className="mt-3" />
                </Card>
              </li>
            ))}
          </ul>
          {listing.nextCursor ? (
            <Button
              variant="secondary"
              fullWidth
              className="mt-4"
              disabled={listing.loadingMore}
              onClick={() => void load(listing.nextCursor, listing.reviews)}
            >
              {listing.loadingMore ? words.chrome.loading : t.more}
            </Button>
          ) : null}
        </>
      ) : null}
    </section>
  );
}

export { ShopReviews };
