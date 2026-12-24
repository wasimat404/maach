"use client";

import * as React from "react";
import { Bike, ChevronDown, MapPin } from "lucide-react";
import type { Schemas } from "@maach/api-client";

import { AddToCart } from "@/components/add-to-cart";
import { InfoBanner } from "@/components/info-banner";
import { ItemCard } from "@/components/item-card";
import { ListSkeleton } from "@/components/list-skeleton";
import { SaveButton } from "@/components/save-button";
import { deliveryTerms, ShopRating, ShopStatus } from "@/components/shop-status";
import { TopBar } from "@/components/top-bar";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { api, describeError, NETWORK_ERROR } from "@/lib/api";
import { clockTime, distance, initials } from "@/lib/format";
import { stagger } from "@/lib/motion";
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

  const shop = page.status === "ready" ? page.shop : null;

  return (
    <main className="pb-10">
      <TopBar
        title={shop ? shop.name : "Fish shop"}
        subtitle={shop ? (shop.distance_m !== null ? `${distance(shop.distance_m)} away` : shop.city) : undefined}
        back={{ href: "/", label: "All shops" }}
      />

      <div className="px-gutter pt-5">
        {page.status === "loading" ? <ListSkeleton label="Loading the shop…" /> : null}

        {page.status === "missing" ? (
          <Card elevation="raised" className="animate-rise">
            <h2 className="text-xl text-text">This shop is not on MAACH</h2>
            <p className="mt-2 text-sm text-text-secondary">
              The link may be old, or the shop may have closed its account.
            </p>
          </Card>
        ) : null}

        {page.status === "failed" ? (
          <div>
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
            <Card elevation="raised" className="animate-rise">
              <div className="flex gap-4">
                <span
                  className="flex size-14 shrink-0 items-center justify-center rounded-card bg-primary-soft text-xl font-heading text-primary"
                  aria-hidden="true"
                >
                  {initials(page.shop.name)}
                </span>
                <div className="min-w-0 flex-1">
                  {page.shop.description ? (
                    <p className="text-sm text-text-secondary">{page.shop.description}</p>
                  ) : null}
                  <div className="mt-3 flex flex-wrap items-center gap-x-3 gap-y-2 first:mt-0">
                    <ShopStatus shop={page.shop} />
                    <ShopRating shop={page.shop} />
                  </div>
                </div>
                <SaveButton
                  shop={{
                    id: page.shop.id,
                    slug: page.shop.slug,
                    name: page.shop.name,
                    rating_avg: page.shop.rating_avg,
                    rating_count: page.shop.rating_count,
                  }}
                  className="shrink-0 self-start"
                />
              </div>

              <ul className="mt-4 grid gap-3 border-t border-border pt-4 text-sm text-text-secondary">
                <li className="flex gap-3">
                  <MapPin className="mt-0.5 size-4 shrink-0 text-primary" aria-hidden="true" />
                  {[page.shop.line1, page.shop.line2, page.shop.city, page.shop.pincode].filter(Boolean).join(", ")}
                </li>
                <li className="flex gap-3">
                  <Bike className="mt-0.5 size-4 shrink-0 text-primary" aria-hidden="true" />
                  {deliveryTerms(page.shop)}
                </li>
              </ul>

              <details className="group mt-4 border-t border-border pt-4 text-sm">
                <summary className="flex cursor-pointer list-none items-center justify-between rounded-button font-heading text-text focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring [&::-webkit-details-marker]:hidden">
                  Opening hours
                  <ChevronDown
                    className="size-4 text-text-secondary transition-transform duration-300 ease-soft group-open:rotate-180"
                    aria-hidden="true"
                  />
                </summary>
                <table className="tabular mt-3 w-full animate-fade">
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
            </Card>

            {page.shop.delivers === false && place.status === "chosen" ? (
              <InfoBanner className="mt-card-gap">
                This shop does not deliver to {place.place.label}. It delivers up to{" "}
                {distance(page.shop.delivery_radius_m)} from its counter.
              </InfoBanner>
            ) : null}

            <section aria-labelledby="items-heading" className="mt-8">
              <h2 id="items-heading" className="text-xl text-text">
                Today&apos;s fish
              </h2>
              {page.items.length === 0 ? (
                <p className="mt-3 text-sm text-text-secondary">This shop has not listed any fish yet.</p>
              ) : (
                <ul className="mt-4 grid gap-card-gap">
                  {page.items.map((item, index) => (
                    <li key={item.id} className="animate-rise" style={stagger(index)}>
                      <ItemCard
                        item={item}
                        save={<SaveButton fish={item.fish} />}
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
      </div>
    </main>
  );
}

export { StorePage };
