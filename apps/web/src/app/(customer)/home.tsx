"use client";

import * as React from "react";
import Image from "next/image";
import Link from "next/link";
import { ArrowRight, Bell, Search } from "lucide-react";
import type { Schemas } from "@maach/api-client";

import { AccountLink, useUnreadCount } from "@/components/account-link";
import { BrandMark } from "@/components/brand-mark";
import { LanguageChoice } from "@/components/language-setting";
import { LocationPicker } from "@/components/location-picker";
import { OfferTile } from "@/components/offer-card";
import { PlaceBar } from "@/components/place-bar";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { Water } from "@/components/water";
import { api } from "@/lib/api";
import { useT } from "@/lib/i18n/provider";
import { stagger } from "@/lib/motion";
import { packAsBefore, percentOff, type Pack } from "@/lib/offer";
import { choosePlace, placeFromAddress, type Place } from "@/lib/place";
import { useBoughtBefore } from "@/lib/use-bought-before";
import { useOffers, type Offers } from "@/lib/use-offers";
import { usePlace } from "@/lib/use-place";
import { usePlaceName } from "@/lib/use-place-name";
import { useSession } from "@/lib/use-session";
import { fisherman, ilishOnIce, KINDS, prawnsOnLeaf, WATERS } from "@/photos";

import { NearbyStores } from "./nearby-stores";

function Home() {
  const place = usePlace();
  const session = useSession();
  const words = useT();
  const t = words.home.first;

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
            <h1 className="mt-8 max-w-[16ch] text-2xl leading-tight">{t.heading}</h1>
            <p className="mt-3 max-w-[34ch] text-sm text-on-primary/80">{t.line}</p>
            {/* Before anything else is read: the three languages, each in itself. */}
            <LanguageChoice onWater label={t.language} className="mt-5 max-w-xs" />
            {/* What is on the counters this morning. */}
            <div className="mt-6 grid h-44 grid-cols-3 grid-rows-2 gap-2">
              <Image
                src={ilishOnIce}
                alt={t.ilishAlt}
                priority
                placeholder="blur"
                sizes="(min-width: 448px) 275px, 62vw"
                className="col-span-2 row-span-2 size-full rounded-card object-cover"
              />
              <Image
                src={prawnsOnLeaf}
                alt={t.prawnsAlt}
                placeholder="blur"
                sizes="(min-width: 448px) 135px, 30vw"
                className="size-full rounded-card object-cover"
              />
              <Image
                src={fisherman}
                alt={t.fishermanAlt}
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
              {words.chrome.loading}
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

// How many of the fish on sale the home screen picks out, and how many it
// lines up under each water.
const PICKS = 4;
const RAIL = 8;
// One request feeds the picks and every rail: as many offers as the API gives
// at once. A neighbourhood with more than that still fills its rails; "See
// all" on each leads to the rest.
const LOADED = 100;

type Offer = Schemas["Offer"];

/** The first offer of each fish, which is the one from the nearest open shop. */
function onePerFish(offers: Offer[]): Offer[] {
  const seen = new Set<string>();
  return offers.filter((offer) => !seen.has(offer.item.fish.id) && seen.add(offer.item.fish.id));
}

/**
 * The home screen once a place is chosen, laid out as the approved design:
 * the name and the bell, where we deliver, search, today's banner, the kinds
 * of fish, and a first few of what is on sale. The shops themselves follow,
 * which the design leaves out and an order from one shop needs.
 */
function Storefront({ place }: { place: Place }) {
  const unread = useUnreadCount();
  const words = useT();
  const t = words.home;
  const where = usePlaceName()(place);
  const { state, retry } = useOffers(place, { limit: LOADED });
  const offers = state.status === "ready" ? state.offers : [];
  const fish = onePerFish(offers);
  // Every shop's deal counts, not one per fish: two shops marking ilish down
  // are two deals. The deepest comes first.
  // Each fish bought before that is on sale near here now: from the same shop
  // where that shop still has it, from the nearest otherwise, and in the cut
  // and weight of last time where the shop still sells it that way.
  const bought = useBoughtBefore();
  const again = bought.flatMap((before) => {
    const offer =
      offers.find((o) => o.item.id === before.vendor_item_id) ?? fish.find((o) => o.item.fish.id === before.fish_id);
    return offer ? [{ offer, pack: packAsBefore(offer.item, before.cut_code, before.quantity_grams) ?? undefined }] : [];
  });
  const deals = offers
    .map((offer) => ({ offer, off: percentOff(offer.item) }))
    .filter((deal): deal is { offer: Offer; off: number } => deal.off !== null)
    .sort((a, b) => b.off - a.off)
    .map((deal) => deal.offer);

  return (
    <main className="bg-surface pb-4">
      <header className="px-gutter pt-5">
        <div className="flex items-center justify-between gap-4">
          <BrandMark />
          <Link
            href="/notifications"
            data-ripple=""
            aria-label={t.notifications(unread)}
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
          {t.search}
        </Link>
      </header>

      <section className="mt-5 px-gutter">
        <Water className="animate-rise rounded-sheet p-5 pr-[45%]">
          <Image
            src={ilishOnIce}
            alt={t.banner.alt}
            priority
            placeholder="blur"
            sizes="(min-width: 448px) 160px, 36vw"
            className="absolute inset-y-4 right-4 h-[calc(100%-2rem)] w-[38%] rounded-[14px] object-cover shadow-float"
          />
          <p className="text-2xs font-heading uppercase tracking-wide">{t.banner.eyebrow}</p>
          <p className="mt-2 text-2xl font-heading leading-[1.15] tracking-[-0.015em]">{t.banner.headline}</p>
          <p className="mt-2 text-xs text-on-primary/85">{t.banner.line}</p>
          <Link
            href="/explore"
            data-ripple=""
            className="relative mt-4 inline-flex h-9 items-center gap-2 rounded-chip bg-on-primary pl-3.5 pr-1.5 text-xs font-heading text-primary shadow-raised transition-transform duration-200 ease-soft active:scale-95 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-on-primary focus-visible:ring-offset-2 focus-visible:ring-offset-primary"
          >
            {t.banner.action}
            <span className="flex size-6 items-center justify-center rounded-chip bg-primary text-primary-foreground">
              <ArrowRight className="size-3.5" aria-hidden="true" />
            </span>
          </Link>
        </Water>
      </section>

      <section aria-labelledby="categories-heading" className="mt-7">
        <div className="flex items-baseline justify-between px-gutter">
          <h2 id="categories-heading" className="text-xl text-text">
            {t.categories}
          </h2>
          <Link href="/explore" className="rounded-button text-sm font-heading text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring">
            {t.seeAll}
          </Link>
        </div>
        {/* Seven groups do not fit a phone's width, so the row scrolls; the gutter is bled so it runs to the edge. */}
        <ul className="mt-4 flex gap-4 overflow-x-auto px-gutter pb-1 [scrollbar-width:none] [&::-webkit-scrollbar]:hidden">
          {[
            ...WATERS.map((water) => ({
              photo: water.photo,
              label: words.catalogue.waters[water.value].label,
              href: `/explore?habitat=${water.value}`,
            })),
            ...KINDS.map((kind) => ({
              photo: kind.photo,
              label: words.catalogue.kinds[kind.value],
              href: `/explore?kind=${kind.value}`,
            })),
          ].map((group, index) => (
            <li key={group.href} className="shrink-0 animate-rise" style={stagger(index)}>
              <Link
                href={group.href}
                className="group flex w-[4.25rem] flex-col items-center gap-2 rounded-button text-center text-xs font-medium text-text focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
              >
                <Image
                  src={group.photo.image}
                  alt=""
                  placeholder="blur"
                  sizes="60px"
                  className="size-[3.75rem] rounded-chip object-cover shadow-raised transition-transform duration-300 ease-spring group-active:scale-90"
                />
                {group.label}
              </Link>
            </li>
          ))}
        </ul>
      </section>

      <section aria-labelledby="picks-heading" className="mt-8 px-gutter">
        <h2 id="picks-heading" className="text-xl text-text">
          {t.picks.heading}
        </h2>
        <p className="mt-1 text-xs text-text-secondary">{t.picks.line(where)}</p>
        <div className="mt-4">
          <FreshPicks state={state} picks={fish.slice(0, PICKS)} onRetry={retry} place={place} />
        </div>
      </section>

      {/* What this customer has had before and can have again now, as they had it. */}
      <Rail
        id="again"
        heading={t.rails.again.heading}
        line={t.rails.again.line}
        href="/orders"
        seeAll={t.rails.again.seeAll}
        offers={again.map((entry) => entry.offer)}
        packs={again.map((entry) => entry.pack)}
      />

      {/* What is true today and may not be tomorrow. Each rail is there only when it has something in it. */}
      <Rail
        id="deals"
        heading={t.rails.deals.heading}
        line={t.rails.deals.line}
        href="/explore?deals=1&sort=discount"
        seeAll={t.rails.deals.seeAll}
        offers={deals}
      />
      <Rail
        id="fresh"
        heading={t.rails.fresh.heading}
        line={t.rails.fresh.line}
        href="/explore?fresh=1"
        seeAll={t.rails.fresh.seeAll}
        offers={fish.filter((offer) => offer.item.fresh_today)}
      />
      <Rail
        id="new"
        heading={t.rails.new.heading}
        line={t.rails.new.line}
        href="/explore?new=1&sort=newest"
        seeAll={t.rails.new.seeAll}
        offers={fish.filter((offer) => offer.item.new)}
      />

      {/* The counter, water by water. A water nobody nearby is selling from is left out. */}
      {WATERS.map((water) => {
        const named = words.catalogue.waters[water.value];
        return (
          <Rail
            key={water.value}
            id={`water-${water.value}`}
            heading={named.label}
            line={named.line}
            href={`/explore?habitat=${water.value}`}
            seeAll={t.rails.seeAllOf(named.label)}
            offers={fish.filter((offer) => offer.item.fish.habitat === water.value)}
          />
        );
      })}

      <div className="px-gutter">
        <NearbyStores place={place} />
      </div>
    </main>
  );
}

interface RailProps {
  id: string;
  heading: string;
  line: string;
  /** Where "See all" leads, and what it is called for someone who cannot see the heading above it. */
  href: string;
  seeAll: string;
  offers: Offer[];
  /** The pack to offer for each, where it is not the starter pack. */
  packs?: (Pack | undefined)[];
}

/** A row of fish that scrolls sideways under a heading. Left out when there is nothing to put in it. */
function Rail({ id, heading, line, href, seeAll, offers, packs }: RailProps) {
  const t = useT().home;
  if (offers.length === 0) {
    return null;
  }
  const headingId = `${id}-heading`;
  return (
    <section aria-labelledby={headingId} className="mt-8 animate-rise">
      <div className="flex items-end justify-between gap-3 px-gutter">
        <div>
          <h2 id={headingId} className="text-xl text-text">
            {heading}
          </h2>
          <p className="mt-1 text-xs text-text-secondary">{line}</p>
        </div>
        <Link
          href={href}
          aria-label={seeAll}
          className="shrink-0 rounded-button text-sm font-heading text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        >
          {t.seeAll}
        </Link>
      </div>
      <ul className="mt-4 flex snap-x scroll-px-gutter gap-3 overflow-x-auto px-gutter pb-3 [scrollbar-width:none] [&::-webkit-scrollbar]:hidden">
        {offers.slice(0, RAIL).map((offer, index) => (
          <li key={offer.item.id} className="w-44 shrink-0 snap-start">
            <OfferTile offer={offer} as={packs?.[index]} />
          </li>
        ))}
      </ul>
    </section>
  );
}

/** A first few of what is on sale, one tile per fish. */
function FreshPicks({ state, picks, onRetry, place }: { state: Offers; picks: Offer[]; onRetry: () => void; place: Place }) {
  const words = useT();
  const t = words.home.picks;
  const where = usePlaceName()(place);
  if (state.status === "loading") {
    return (
      <div className="grid grid-cols-2 gap-3">
        <p className="sr-only" aria-live="polite">
          {t.finding(where)}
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
          {words.chrome.tryAgain}
        </Button>
      </div>
    );
  }
  // A place we do not serve is explained once, by the list of shops below.
  if (state.status === "elsewhere") {
    return null;
  }
  if (picks.length === 0) {
    return <p className="text-sm text-text-secondary">{t.nothing(where)}</p>;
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
