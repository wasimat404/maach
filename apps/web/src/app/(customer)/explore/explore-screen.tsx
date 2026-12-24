"use client";

import * as React from "react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { ChevronLeft, Search, SlidersHorizontal, X } from "lucide-react";
import type { Schemas } from "@maach/api-client";

import { FilterSheet } from "@/components/filter-sheet";
import { ListSkeleton } from "@/components/list-skeleton";
import { OfferRow } from "@/components/offer-card";
import { PlaceBar } from "@/components/place-bar";
import { TodayToggles } from "@/components/today-toggles";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { VoiceSearch } from "@/components/voice-search";
import {
  arrangementFrom,
  narrowings,
  NOTHING,
  SORTS,
  toggleToday,
  toOfferFilter,
  toParams,
  type Arrangement,
} from "@/lib/arrangement";
import { stagger } from "@/lib/motion";
import { payPerKg } from "@/lib/offer";
import type { Place } from "@/lib/place";
import { MIN_QUERY_LENGTH, useOffers } from "@/lib/use-offers";
import { usePlace } from "@/lib/use-place";
import { cn } from "@/lib/utils";
import { WATERS } from "@/photos";

type Offer = Schemas["Offer"];

// Long enough that typing "ilish" is one request, short enough to feel live.
const SEARCH_DELAY_MS = 250;

/**
 * The items that are the cheapest per kilogram of a fish more than one shop
 * sells. A price that only one shop asks is not a "best" anything.
 */
function cheapest(offers: Offer[]): Set<string> {
  const byFish = new Map<string, Offer[]>();
  for (const offer of offers) {
    byFish.set(offer.item.fish.id, [...(byFish.get(offer.item.fish.id) ?? []), offer]);
  }
  const best = new Set<string>();
  for (const selling of byFish.values()) {
    const lowest = Math.min(...selling.map((offer) => payPerKg(offer.item)));
    const atLowest = selling.filter((offer) => payPerKg(offer.item) === lowest);
    if (selling.length > 1 && atLowest.length === 1) {
      best.add(atLowest[0]!.item.id);
    }
  }
  return best;
}

/**
 * Explore, laid out as the approved design: a search field, the waters as
 * chips, and what is on sale as a list, with the design's filter sheet behind
 * the button beside the count. Everything chosen lives in the address bar, so
 * a link from the home screen opens on that water and going back returns to
 * what was being looked at.
 */
function ExploreScreen() {
  const place = usePlace();
  return (
    <main className="min-h-dvh bg-surface px-gutter pb-6 pt-4">
      <header className="flex items-center gap-2">
        <Link
          href="/"
          aria-label="Home"
          data-ripple=""
          className="relative -ml-2.5 flex size-11 shrink-0 items-center justify-center rounded-chip text-text transition-transform duration-200 ease-soft active:scale-90 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        >
          <ChevronLeft className="size-6" aria-hidden="true" />
        </Link>
        <h1 className="text-2xl text-text">Explore seafood</h1>
      </header>

      {place.status === "none" ? (
        <Card elevation="raised" className="mt-6 animate-rise">
          <h2 className="text-xl text-text">Choose where to deliver first</h2>
          <p className="mt-2 text-sm text-text-secondary">We show the fish that the shops near you have today.</p>
          <Button asChild className="mt-4">
            <Link href="/">Choose a place</Link>
          </Button>
        </Card>
      ) : null}

      {place.status === "chosen" ? <Catalogue place={place.place} /> : null}
    </main>
  );
}

function Catalogue({ place }: { place: Place }) {
  const router = useRouter();
  const params = useSearchParams();
  // The address bar is the one record of what is chosen; this reads it.
  const arrangement = React.useMemo(() => arrangementFrom(params), [params]);
  const [filtering, setFiltering] = React.useState(false);

  // The box shows every keystroke; the list follows a moment behind.
  const [typed, setTyped] = React.useState(params.get("q") ?? "");
  const [query, setQuery] = React.useState(typed.trim());
  React.useEffect(() => {
    const timer = window.setTimeout(() => setQuery(typed.trim()), SEARCH_DELAY_MS);
    return () => window.clearTimeout(timer);
  }, [typed]);
  const searching = [...query].length >= MIN_QUERY_LENGTH;

  // While someone is speaking, the field shows what has been made out so far
  // without it being searched for: half a sentence is not a search.
  const [hearing, setHearing] = React.useState<string | null>(null);
  const [voiceProblem, setVoiceProblem] = React.useState<string | null>(null);

  // Puts a choice in the address bar without adding a history entry for every
  // chip pressed or letter typed.
  const show = React.useCallback(
    (next: Arrangement, q: string) => {
      const suffix = toParams(next, [...q].length >= MIN_QUERY_LENGTH ? q : "").toString();
      router.replace(suffix ? `/explore?${suffix}` : "/explore", { scroll: false });
    },
    [router],
  );
  React.useEffect(() => {
    show(arrangement, query);
  }, [show, arrangement, query]);

  const filter = React.useMemo(() => toOfferFilter(arrangement, query), [arrangement, query]);
  const { state, retry, more } = useOffers(place, filter);

  const chips = narrowings(arrangement);
  const sort = SORTS.find((option) => option.value === arrangement.sort) ?? SORTS[0]!;
  // Only once every page is in can a price be called the best of its fish.
  const best = state.status === "ready" && !state.nextCursor ? cheapest(state.offers) : new Set<string>();

  return (
    <>
      <label htmlFor="explore-search" className="sr-only">
        Search for a fish
      </label>
      <div className="relative mt-4">
        <Search
          className="pointer-events-none absolute left-4 top-1/2 size-5 -translate-y-1/2 text-text-secondary"
          aria-hidden="true"
        />
        <input
          id="explore-search"
          type="search"
          value={hearing ?? typed}
          readOnly={hearing !== null}
          onChange={(event) => {
            setVoiceProblem(null);
            setTyped(event.target.value);
          }}
          placeholder={hearing === null ? "Find your favorite catch" : "Listening…"}
          className="h-[3.25rem] w-full rounded-field bg-primary-soft/70 pl-12 pr-14 text-base text-text transition-shadow duration-200 ease-soft placeholder:text-text-secondary focus-visible:outline-none focus-visible:ring-4 focus-visible:ring-ring/15"
        />
        <VoiceSearch
          // English as it is spoken in India, until the app has a language setting to follow.
          lang="en-IN"
          onHearing={setHearing}
          onQuery={setTyped}
          onProblem={setVoiceProblem}
          className="absolute right-1.5 top-1/2 -translate-y-1/2"
        />
      </div>
      <p aria-live="polite" className={voiceProblem || hearing !== null ? "mt-2 text-sm text-text-secondary" : "sr-only"}>
        {voiceProblem ?? (hearing !== null ? "Listening. Say the name of a fish." : "")}
      </p>

      <div className="mt-4">
        <PlaceBar place={place} />
      </div>

      <section aria-labelledby="waters-heading" className="mt-6">
        <h2 id="waters-heading" className="text-lg text-text">
          Shop categories
        </h2>
        {/* The row scrolls sideways on a narrow phone; the gutter is bled so chips reach the edge. */}
        <div
          role="radiogroup"
          aria-labelledby="waters-heading"
          className="-mx-gutter mt-3 flex gap-2 overflow-x-auto px-gutter pb-1 [scrollbar-width:none] [&::-webkit-scrollbar]:hidden"
        >
          {[{ value: undefined, label: "All fish" }, ...WATERS].map((water) => {
            const selected = water.value === arrangement.habitat;
            return (
              <button
                key={water.label}
                type="button"
                role="radio"
                aria-checked={selected}
                data-ripple=""
                onClick={() => show({ ...arrangement, habitat: water.value }, query)}
                className={cn(
                  "relative h-10 shrink-0 rounded-card border px-4 text-sm transition-[transform,background-color,border-color,color] duration-200 ease-soft active:scale-95 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2",
                  selected
                    ? "border-primary bg-primary font-heading text-primary-foreground [--ripple:var(--color-on-primary)]"
                    : "border-border bg-surface font-medium text-text hover:border-primary/40",
                )}
              >
                {water.label}
              </button>
            );
          })}
        </div>
        {/* What is special today, beside which water: either row can be used alone or both together. */}
        <TodayToggles
          value={arrangement.today}
          onToggle={(value) => show(toggleToday(arrangement, value), query)}
          className="-mx-gutter mt-2 overflow-x-auto px-gutter pb-1 [scrollbar-width:none] [&::-webkit-scrollbar]:hidden"
        />
      </section>

      {chips.length > 0 ? (
        <section aria-labelledby="active-heading" className="mt-5 animate-fade">
          <div className="flex items-baseline justify-between gap-3">
            <h2 id="active-heading" className="text-sm text-text-secondary">
              Active filters
            </h2>
            <button
              type="button"
              onClick={() => show({ ...NOTHING, sort: arrangement.sort }, query)}
              className="rounded-button text-sm font-heading text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
            >
              Clear all
            </button>
          </div>
          <ul className="mt-2 flex flex-wrap gap-2">
            {chips.map((chip) => (
              <li key={chip.label}>
                <button
                  type="button"
                  data-ripple=""
                  aria-label={`Remove ${chip.label}`}
                  onClick={() => show(chip.without, query)}
                  className="tabular relative inline-flex h-8 animate-pop items-center gap-2 rounded-button bg-primary-soft pl-3 pr-2 text-xs font-heading text-primary transition-transform duration-200 ease-soft active:scale-95 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                >
                  {chip.label}
                  <X className="size-3.5" aria-hidden="true" />
                </button>
              </li>
            ))}
          </ul>
        </section>
      ) : null}

      <section aria-labelledby="choices-heading" className="mt-6">
        <div className="flex items-center justify-between gap-3">
          <h2 id="choices-heading" className="text-lg text-text" aria-live="polite">
            {state.status === "ready"
              ? // The API pages its answer and gives no total, so a count is only
                // exact once the last page is in.
                `${state.offers.length}${state.nextCursor ? "+" : ""} fresh ${state.offers.length === 1 ? "choice" : "choices"}`
              : "Fresh choices"}
          </h2>
          <button
            type="button"
            data-ripple=""
            onClick={() => setFiltering(true)}
            className="relative inline-flex h-10 shrink-0 items-center gap-2 rounded-card bg-primary-soft px-4 text-sm font-heading text-primary transition-transform duration-200 ease-soft active:scale-95 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          >
            <SlidersHorizontal className="size-4" aria-hidden="true" />
            {/* Says the order in force, as the design's does, once one is chosen. */}
            {arrangement.sort === "relevance" ? "Filter" : sort.short}
            <span className="sr-only">: open filters and sorting</span>
          </button>
        </div>

        <div className="mt-4">
          {state.status === "loading" ? <ListSkeleton label="Finding what is on sale…" /> : null}

          {state.status === "elsewhere" ? (
            <p className="text-sm text-text-secondary">
              MAACH delivers in Kolkata, Howrah, Salt Lake and New Town. Choose a place there to see its fish.
            </p>
          ) : null}

          {state.status === "failed" ? (
            <div>
              <p role="alert" className="rounded-card bg-danger-soft p-4 text-sm text-danger">
                {state.message}
              </p>
              <Button variant="secondary" className="mt-4" onClick={retry}>
                Try again
              </Button>
            </div>
          ) : null}

          {state.status === "ready" && state.offers.length === 0 ? (
            <div>
              <p className="text-sm text-text-secondary">
                {searching
                  ? `No shop delivering to ${place.label} has “${query}” today.`
                  : `No shop delivering to ${place.label} has any of these today.`}
              </p>
              {chips.length > 0 ? (
                <Button variant="secondary" className="mt-4" onClick={() => show({ ...NOTHING, sort: arrangement.sort }, query)}>
                  Clear the filters
                </Button>
              ) : null}
            </div>
          ) : null}

          {state.status === "ready" && state.offers.length > 0 ? (
            <>
              <ul className="grid grid-cols-1 gap-3">
                {state.offers.map((offer, index) => (
                  <li key={offer.item.id} className="animate-rise" style={stagger(index)}>
                    <OfferRow offer={offer} bestPrice={best.has(offer.item.id)} />
                  </li>
                ))}
              </ul>
              {state.nextCursor ? (
                <Button variant="secondary" fullWidth className="mt-4" disabled={state.loadingMore} onClick={more}>
                  {state.loadingMore ? "Loading…" : "Show more fish"}
                </Button>
              ) : null}
            </>
          ) : null}
        </div>
      </section>

      <FilterSheet
        open={filtering}
        onOpenChange={setFiltering}
        place={place}
        query={searching ? query : ""}
        arrangement={arrangement}
        onApply={(next) => show(next, query)}
      />
    </>
  );
}

export { ExploreScreen };
