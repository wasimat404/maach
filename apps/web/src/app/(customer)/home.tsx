"use client";

import * as React from "react";
import Image from "next/image";
import Link from "next/link";
import { ArrowRight, Bell, Search } from "lucide-react";

import { AccountLink, useUnreadCount } from "@/components/account-link";
import { BrandMark } from "@/components/brand-mark";
import { LocationPicker } from "@/components/location-picker";
import { OfferTile } from "@/components/offer-card";
import { PlaceBar } from "@/components/place-bar";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { Water } from "@/components/water";
import { api } from "@/lib/api";
import { stagger } from "@/lib/motion";
import { choosePlace, placeFromAddress, type Place } from "@/lib/place";
import { useOffers, type Offers } from "@/lib/use-offers";
import { usePlace } from "@/lib/use-place";
import { useSession } from "@/lib/use-session";
import { CATEGORIES, fisherman, ilishOnIce, prawnsOnLeaf } from "@/photos";

import { NearbyStores } from "./nearby-stores";

function Home() {
  const place = usePlace();
  const session = useSession();

  // A customer who signs in on a new device has addresses but no place chosen
  // in this browser yet. Start them from their default address rather than
  // asking a question they have already answered.
  const needsPlace = place.status === "none" && session.status === "signed-in";
  React.useEffect(() => {
    if (!needsPlace) {
      return;
    }
    let cancelled = false;
    api
      .GET("/v1/me/addresses")
      .then(({ data }) => {
        const home = data?.items.find((address) => address.is_default);
        if (home && !cancelled) {
          choosePlace(placeFromAddress(home));
        }
      })
      .catch(() => undefined);
    return () => {
      cancelled = true;
    };
  }, [needsPlace]);

  if (place.status === "chosen") {
    return <Storefront place={place.place} />;
  }

  // Nobody has said where to deliver yet. The header is the water, and the
  // place picker is pulled up to sit across its lower edge.
  return (
    <main className="pb-10">
      <Water className="rounded-b-sheet px-gutter pb-16 pt-5">
        <header className="flex min-h-11 items-center justify-between gap-4">
          <p className="text-xl font-heading tracking-[0.18em]">MAACH</p>
          <AccountLink onWater />
        </header>

        {place.status === "none" ? (
          <div className="animate-rise">
            <h1 className="mt-8 max-w-[16ch] text-2xl leading-tight">Fresh fish from shops near you</h1>
            <p className="mt-3 max-w-[34ch] text-sm text-on-primary/80">
              Tell us where to deliver and we will show the fish shops that reach you.
            </p>
            {/* What is on the counters this morning. */}
            <div className="mt-6 grid h-44 grid-cols-3 grid-rows-2 gap-2">
              <Image
                src={ilishOnIce}
                alt="Ilish on ice at a fish market"
                priority
                placeholder="blur"
                sizes="(min-width: 448px) 275px, 62vw"
                className="col-span-2 row-span-2 size-full rounded-card object-cover"
              />
              <Image
                src={prawnsOnLeaf}
                alt="Raw prawns on a banana leaf"
                placeholder="blur"
                sizes="(min-width: 448px) 135px, 30vw"
                className="size-full rounded-card object-cover"
              />
              <Image
                src={fisherman}
                alt="A fisherman pulling in his net from a wooden boat"
                placeholder="blur"
                sizes="(min-width: 448px) 135px, 30vw"
                className="size-full rounded-card object-cover"
              />
            </div>
          </div>
        ) : null}
      </Water>

      <div className="relative -mt-10 px-gutter">
        {place.status === "loading" ? (
          <>
            <p className="sr-only" aria-live="polite">
              Loading…
            </p>
            <Skeleton className="h-14 rounded-card bg-surface shadow-float" />
          </>
        ) : (
          <Card className="animate-rise shadow-float">
            <LocationPicker />
          </Card>
        )}
      </div>
    </main>
  );
}

// How many of the fish on sale the home screen picks out.
const PICKS = 6;

/**
 * The home screen once a place is chosen, laid out as the approved design:
 * the name and the bell, where we deliver, search, today's banner, the kinds
 * of fish, and a first few of what is on sale. The shops themselves follow,
 * which the design leaves out and an order from one shop needs.
 */
function Storefront({ place }: { place: Place }) {
  const unread = useUnreadCount();
  // More than are shown, so that six different fish can be picked from them.
  const { state, retry } = useOffers(place, { limit: PICKS * 3 });

  return (
    <main className="bg-surface pb-4">
      <header className="px-gutter pt-5">
        <div className="flex items-center justify-between gap-4">
          <BrandMark />
          <Link
            href="/notifications"
            data-ripple=""
            aria-label={unread > 0 ? `Notifications, ${unread} unread` : "Notifications"}
            className="relative flex size-11 items-center justify-center rounded-card bg-bg text-text transition-transform duration-200 ease-soft active:scale-90 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          >
            <Bell className="size-5" aria-hidden="true" />
            {unread > 0 ? (
              <span className="absolute right-2.5 top-2.5 size-2.5 animate-pop rounded-chip border-2 border-bg bg-danger" />
            ) : null}
          </Link>
        </div>
        <div className="mt-5">
          <PlaceBar place={place} />
        </div>
        <Link
          href="/explore"
          data-ripple=""
          className="relative mt-5 flex h-[3.25rem] items-center gap-3 rounded-field border border-border bg-bg/60 px-4 text-sm text-text-secondary transition-transform duration-200 ease-soft active:scale-[0.98] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        >
          <Search className="size-5 shrink-0" aria-hidden="true" />
          Search rohu, prawns, pomfret…
        </Link>
      </header>

      <section className="mt-5 px-gutter">
        <Water className="animate-rise rounded-sheet p-5 pr-[45%]">
          <Image
            src={ilishOnIce}
            alt="Ilish on ice"
            priority
            placeholder="blur"
            sizes="(min-width: 448px) 160px, 36vw"
            className="absolute inset-y-4 right-4 h-[calc(100%-2rem)] w-[38%] rounded-[14px] object-cover shadow-float"
          />
          <p className="text-2xs font-heading uppercase tracking-wide">Today&apos;s fresh catch</p>
          <p className="mt-2 text-2xl font-heading leading-[1.15] tracking-[-0.015em]">From coast to kitchen.</p>
          <p className="mt-2 text-xs text-on-primary/85">Cleaned, packed &amp; chilled</p>
          <Link
            href="/explore"
            data-ripple=""
            className="relative mt-4 inline-flex h-9 items-center gap-2 rounded-chip bg-on-primary pl-3.5 pr-1.5 text-xs font-heading text-primary shadow-raised transition-transform duration-200 ease-soft active:scale-95 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-on-primary focus-visible:ring-offset-2 focus-visible:ring-offset-primary"
          >
            Shop today
            <span className="flex size-6 items-center justify-center rounded-chip bg-primary text-primary-foreground">
              <ArrowRight className="size-3.5" aria-hidden="true" />
            </span>
          </Link>
        </Water>
      </section>

      <section aria-labelledby="categories-heading" className="mt-7">
        <div className="flex items-baseline justify-between px-gutter">
          <h2 id="categories-heading" className="text-xl text-text">
            Shop by category
          </h2>
          <Link href="/explore" className="rounded-button text-sm font-heading text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring">
            See all
          </Link>
        </div>
        <ul className="mt-4 flex justify-between gap-2 px-gutter">
          {CATEGORIES.map((category, index) => (
            <li key={category.value} className="animate-rise" style={stagger(index)}>
              <Link
                href={`/explore?category=${category.value}`}
                className="group flex w-16 flex-col items-center gap-2 rounded-button text-xs font-medium text-text focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
              >
                <Image
                  src={category.photo.image}
                  alt=""
                  placeholder="blur"
                  sizes="60px"
                  className="size-[3.75rem] rounded-chip object-cover shadow-raised transition-transform duration-300 ease-spring group-active:scale-90"
                />
                {category.label}
              </Link>
            </li>
          ))}
        </ul>
      </section>

      <section aria-labelledby="picks-heading" className="mt-8 px-gutter">
        <h2 id="picks-heading" className="text-xl text-text">
          Fresh picks
        </h2>
        <p className="mt-1 text-xs text-text-secondary">On the counters near {place.label} today</p>
        <div className="mt-4">
          <FreshPicks state={state} onRetry={retry} place={place} />
        </div>
      </section>

      <div className="px-gutter">
        <NearbyStores place={place} />
      </div>
    </main>
  );
}

/** A first few of what is on sale, one tile per kind of fish. */
function FreshPicks({ state, onRetry, place }: { state: Offers; onRetry: () => void; place: Place }) {
  if (state.status === "loading") {
    return (
      <div className="grid grid-cols-2 gap-3">
        <p className="sr-only" aria-live="polite">
          Finding what is on sale near {place.label}…
        </p>
        {[0, 1, 2, 3].map((tile) => (
          <div key={tile} className="rounded-tile border border-border p-2 pb-4">
            <Skeleton className="aspect-[3/2] h-auto w-full rounded-[14px]" />
            <Skeleton className="mx-1 mt-3 w-2/3" />
            <Skeleton className="mx-1 mt-2 w-1/2" />
          </div>
        ))}
      </div>
    );
  }
  if (state.status === "failed") {
    return (
      <div>
        <p role="alert" className="rounded-card bg-danger-soft p-4 text-sm text-danger">
          {state.message}
        </p>
        <Button variant="secondary" className="mt-4" onClick={onRetry}>
          Try again
        </Button>
      </div>
    );
  }
  // A place we do not serve is explained once, by the list of shops below.
  if (state.status === "elsewhere") {
    return null;
  }

  // The same fish from several shops is one pick: the first, which is the one
  // from the nearest open shop.
  const seen = new Set<string>();
  const picks = state.offers.filter((offer) => !seen.has(offer.item.fish.id) && seen.add(offer.item.fish.id)).slice(0, PICKS);
  if (picks.length === 0) {
    return <p className="text-sm text-text-secondary">Nothing is on sale near {place.label} right now.</p>;
  }
  return (
    <ul className="grid grid-cols-2 gap-3">
      {picks.map((offer, index) => (
        <li key={offer.item.id} className="animate-rise" style={stagger(index)}>
          <OfferTile offer={offer} />
        </li>
      ))}
    </ul>
  );
}

export { Home };
