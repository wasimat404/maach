"use client";

import * as React from "react";
import Link from "next/link";
import { ArrowLeft } from "lucide-react";
import type { Schemas } from "@maach/api-client";

import { AddToCart } from "@/components/add-to-cart";
import { InfoBanner } from "@/components/info-banner";
import { ItemCard } from "@/components/item-card";
import { deliveryTerms, ShopRating, ShopStatus } from "@/components/shop-status";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { api, describeError, NETWORK_ERROR } from "@/lib/api";
import { clockTime, distance } from "@/lib/format";
import { usePlace } from "@/lib/use-place";

type Shop = Schemas["ShopDetail"];
type Item = Schemas["ShopItem"];

type Page =
  | { status: "loading" }
  | { status: "missing" }
  | { status: "failed"; message: string }
  | { status: "ready"; shop: Shop; items: Item[]; nextCursor: string | null; loadingMore: boolean };

const WEEKDAYS = ["Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"];

function StorePage({ slug }: { slug: string }) {
  const place = usePlace();
  const [page, setPage] = React.useState<Page>({ status: "loading" });
  const latestRequest = React.useRef(0);

  // The page is asked for from the customer's place when they have one, so it
  // can say how far the store is and whether it delivers to them.
  const lat = place.status === "chosen" ? place.place.lat : undefined;
  const lng = place.status === "chosen" ? place.place.lng : undefined;
  const placeKnown = place.status !== "loading";

  const load = React.useCallback(
    async (cursor: string | null, shown: Item[]) => {
      const request = ++latestRequest.current;
      if (cursor) {
        setPage((current) => (current.status === "ready" ? { ...current, loadingMore: true } : current));
      } else {
        setPage({ status: "loading" });
      }
      try {
        const { data, error, response } = await api.GET("/v1/vendors/{slug}", {
          params: { path: { slug }, query: { lat, lng, limit: 50, cursor: cursor ?? undefined } },
        });
        if (request !== latestRequest.current) {
          return;
        }
        if (data) {
          setPage({ status: "ready", shop: data.shop, items: [...shown, ...data.items], nextCursor: data.next_cursor, loadingMore: false });
        } else if (response.status === 404) {
          setPage({ status: "missing" });
        } else {
          setPage({ status: "failed", message: describeError(error, response) });
        }
      } catch {
        if (request === latestRequest.current) {
          setPage({ status: "failed", message: NETWORK_ERROR });
        }
      }
    },
    [slug, lat, lng],
  );

  React.useEffect(() => {
    // Wait until the stored place has been read, or the page would be fetched
    // twice: once without a point and again with it.
    if (placeKnown) {
      void load(null, []);
    }
  }, [load, placeKnown]);

  return (
    <main className="px-gutter pb-10 pt-6">
      <Link href="/" className="inline-flex items-center gap-2 text-sm font-heading text-primary">
        <ArrowLeft className="size-4" aria-hidden="true" />
        All shops
      </Link>

      {page.status === "loading" ? (
        <p className="mt-8 text-sm text-text-secondary" aria-live="polite">
          Loading the shop…
        </p>
      ) : null}

      {page.status === "missing" ? (
        <Card className="mt-8">
          <h1 className="text-xl text-text">This shop is not on MAACH</h1>
          <p className="mt-2 text-sm text-text-secondary">
            The link may be old, or the shop may have closed its account.
          </p>
        </Card>
      ) : null}

      {page.status === "failed" ? (
        <div className="mt-8">
          <p role="alert" className="rounded-card bg-danger-soft p-4 text-sm text-danger">
            {page.message}
          </p>
          <Button variant="secondary" className="mt-4" onClick={() => void load(null, [])}>
            Try again
          </Button>
        </div>
      ) : null}

      {page.status === "ready" ? (
        <>
          <header className="mt-6">
            <h1 className="text-2xl text-text">{page.shop.name}</h1>
            {page.shop.description ? <p className="mt-1 text-sm text-text-secondary">{page.shop.description}</p> : null}
            <div className="mt-3 flex flex-wrap items-center gap-x-3 gap-y-2">
              <ShopStatus shop={page.shop} />
              <ShopRating shop={page.shop} />
            </div>
            <p className="mt-2 text-sm text-text-secondary">
              {[page.shop.line1, page.shop.line2, page.shop.city, page.shop.pincode].filter(Boolean).join(", ")}
              {page.shop.distance_m !== null ? ` · ${distance(page.shop.distance_m)} away` : ""}
            </p>
            <p className="mt-1 text-sm text-text-secondary">{deliveryTerms(page.shop)}</p>
          </header>

          {page.shop.delivers === false && place.status === "chosen" ? (
            <InfoBanner className="mt-4">
              This shop does not deliver to {place.place.label}. It delivers up to{" "}
              {distance(page.shop.delivery_radius_m)} from its counter.
            </InfoBanner>
          ) : null}

          <details className="mt-4 rounded-card border border-border bg-surface p-4 text-sm">
            <summary className="cursor-pointer font-heading text-text">Opening hours</summary>
            <table className="mt-3 w-full">
              <tbody>
                {page.shop.hours.map((day) => (
                  <tr key={day.weekday}>
                    <th scope="row" className="py-1 pr-4 text-left font-body text-text-secondary">
                      {WEEKDAYS[day.weekday]}
                    </th>
                    <td className="py-1 text-right text-text">
                      {day.closed || !day.opens || !day.closes
                        ? "Closed"
                        : `${clockTime(day.opens)} to ${clockTime(day.closes)}`}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </details>

          <section aria-labelledby="items-heading" className="mt-8">
            <h2 id="items-heading" className="text-xl text-text">
              Today&apos;s fish
            </h2>
            {page.items.length === 0 ? (
              <p className="mt-3 text-sm text-text-secondary">This shop has not listed any fish yet.</p>
            ) : (
              <ul className="mt-4 grid gap-card-gap">
                {page.items.map((item) => (
                  <li key={item.id}>
                    <ItemCard
                      item={item}
                      controls={
                        // Nothing can be ordered to a place the shop does not reach.
                        page.shop.delivers === false ? undefined : (
                          <AddToCart store={{ id: page.shop.id, slug: page.shop.slug, name: page.shop.name }} item={item} />
                        )
                      }
                    />
                  </li>
                ))}
              </ul>
            )}
            {page.nextCursor ? (
              <Button
                variant="secondary"
                fullWidth
                className="mt-4"
                disabled={page.loadingMore}
                onClick={() => void load(page.nextCursor, page.items)}
              >
                {page.loadingMore ? "Loading…" : "Show more fish"}
              </Button>
            ) : null}
          </section>
        </>
      ) : null}
    </main>
  );
}

export { StorePage };
