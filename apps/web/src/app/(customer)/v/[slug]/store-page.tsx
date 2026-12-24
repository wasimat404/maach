"use client";

import * as React from "react";
import { Bike, ChevronDown, MapPin } from "lucide-react";
import type { Schemas } from "@maach/api-client";

import { AddToCart } from "@/components/add-to-cart";
import { InfoBanner } from "@/components/info-banner";
import { ItemCard } from "@/components/item-card";
import { ListSkeleton } from "@/components/list-skeleton";
import { SaveButton } from "@/components/save-button";
import { ShopReviews } from "@/components/shop-reviews";
import { deliveryTerms, ShopRating, ShopStatus, UsualDelivery } from "@/components/shop-status";
import { TopBar } from "@/components/top-bar";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { api, describeError } from "@/lib/api";
import { useAgainWhenOnline } from "@/lib/connection";
import { initials } from "@/lib/format";
import { useFormat, useT } from "@/lib/i18n/provider";
import { stagger } from "@/lib/motion";
import { keyFor, recall, remember } from "@/lib/remembered";
import { usePlace } from "@/lib/use-place";
import { usePlaceName } from "@/lib/use-place-name";

type Shop = Schemas["ShopDetail"];
type Item = Schemas["ShopItem"];

type Page =
  | { status: "loading" }
  | { status: "missing" }
  | { status: "failed"; message: string }
  | { status: "ready"; shop: Shop; items: Item[]; nextCursor: string | null; loadingMore: boolean };

/** A shop's page that is on screen. */
type Shown = Extract<Page, { status: "ready" }>;

function StorePage({ slug }: { slug: string }) {
  const place = usePlace();
  const placeName = usePlaceName();
  const words = useT();
  const t = words.shop;
  const f = useFormat();
  const errors = words.errors;
  const latestRequest = React.useRef(0);

  // The page is asked for from the customer's place when they have one, so it
  // can say how far the store is and whether it delivers to them.
  const lat = place.status === "chosen" ? place.place.lat : undefined;
  const lng = place.status === "chosen" ? place.place.lng : undefined;
  const placeKnown = place.status !== "loading";
  // A shop seen before from this place is shown at once and asked for behind it.
  const key = keyFor("shop", { slug, lat, lng });
  const [page, setPage] = React.useState<Page>(() => recall<Shown>(key) ?? { status: "loading" });

  const load = React.useCallback(
    async (cursor: string | null, shown: Item[]) => {
      const request = ++latestRequest.current;
      const seen = cursor ? undefined : recall<Shown>(key);
      if (cursor) {
        setPage((current) => (current.status === "ready" ? { ...current, loadingMore: true } : current));
      } else {
        setPage(seen ?? { status: "loading" });
      }
      try {
        const { data, error, response } = await api.GET("/v1/vendors/{slug}", {
          params: { path: { slug }, query: { lat, lng, limit: 50, cursor: cursor ?? undefined } },
        });
        if (request !== latestRequest.current) {
          return;
        }
        if (data) {
          const next: Shown = { status: "ready", shop: data.shop, items: [...shown, ...data.items], nextCursor: data.next_cursor, loadingMore: false };
          if (!cursor) {
            remember(key, next);
          }
          setPage(next);
        } else if (response.status === 404) {
          setPage({ status: "missing" });
        } else if (!seen) {
          setPage({ status: "failed", message: describeError(error, response, errors) });
        }
        // A refresh that fails leaves the page that was showing.
      } catch {
        if (request === latestRequest.current && !seen) {
          setPage({ status: "failed", message: errors.network });
        }
      }
    },
    [slug, lat, lng, errors, key],
  );

  React.useEffect(() => {
    // Wait until the stored place has been read, or the page would be fetched
    // twice: once without a point and again with it.
    if (placeKnown) {
      void load(null, []);
    }
  }, [load, placeKnown]);
  useAgainWhenOnline(page.status === "failed", () => void load(null, []));

  const shop = page.status === "ready" ? page.shop : null;

  return (
    <main className="pb-10">
      <TopBar
        title={shop ? shop.name : t.title}
        subtitle={shop ? (shop.distance_m !== null ? t.away(f.distance(shop.distance_m)) : shop.city) : undefined}
        back={{ href: "/", label: t.back }}
      />

      <div className="px-gutter pt-5">
        {page.status === "loading" ? <ListSkeleton label={t.loading} /> : null}

        {page.status === "missing" ? (
          <Card elevation="raised" className="animate-rise">
            <h2 className="text-xl text-text">{t.missing.title}</h2>
            <p className="mt-2 text-sm text-text-secondary">{t.missing.body}</p>
          </Card>
        ) : null}

        {page.status === "failed" ? (
          <div>
            <p role="alert" className="rounded-card bg-danger-soft p-4 text-sm text-danger">
              {page.message}
            </p>
            <Button variant="secondary" className="mt-4" onClick={() => void load(null, [])}>
              {words.chrome.tryAgain}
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
                  {deliveryTerms(page.shop, words.shopStatus)}
                </li>
                {page.shop.usual_delivery_minutes !== null ? (
                  <li>
                    <UsualDelivery shop={page.shop} full className="gap-3" />
                  </li>
                ) : null}
              </ul>

              <details className="group mt-4 border-t border-border pt-4 text-sm">
                <summary className="flex cursor-pointer list-none items-center justify-between rounded-button font-heading text-text focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring [&::-webkit-details-marker]:hidden">
                  {t.hours.heading}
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
                          {f.weekday(day.weekday)}
                        </th>
                        <td className="py-1 text-right text-text">
                          {day.closed || !day.opens || !day.closes
                            ? t.hours.closed
                            : t.hours.fromTo(f.clockTime(day.opens), f.clockTime(day.closes))}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </details>
            </Card>

            {page.shop.delivers === false && place.status === "chosen" ? (
              <InfoBanner className="mt-card-gap">
                {t.doesNotDeliver(placeName(place.place), f.distance(page.shop.delivery_radius_m))}
              </InfoBanner>
            ) : null}

            <section aria-labelledby="items-heading" className="mt-8">
              <h2 id="items-heading" className="text-xl text-text">
                {t.fish.heading}
              </h2>
              {page.items.length === 0 ? (
                <p className="mt-3 text-sm text-text-secondary">{t.fish.none}</p>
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
                  {page.loadingMore ? words.chrome.loading : t.fish.more}
                </Button>
              ) : null}
            </section>

            <ShopReviews slug={page.shop.slug} count={page.shop.rating_count} />
          </>
        ) : null}
      </div>
    </main>
  );
}

export { StorePage };
