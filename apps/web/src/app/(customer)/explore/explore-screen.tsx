"use client";

import * as React from "react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { ChevronLeft, Search } from "lucide-react";

import { ListSkeleton } from "@/components/list-skeleton";
import { OfferRow } from "@/components/offer-card";
import { PlaceBar } from "@/components/place-bar";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { stagger } from "@/lib/motion";
import type { Place } from "@/lib/place";
import { MIN_QUERY_LENGTH, useOffers } from "@/lib/use-offers";
import { usePlace } from "@/lib/use-place";
import { cn } from "@/lib/utils";
import { CATEGORIES, type Category } from "@/photos";

// Long enough that typing "ilish" is one request, short enough to feel live.
const SEARCH_DELAY_MS = 250;

/** The category named in the address bar, if it is one. */
function categoryFrom(raw: string | null): Category | undefined {
  return CATEGORIES.find((category) => category.value === raw)?.value;
}

/**
 * Explore, laid out as the approved design: a search field, the kinds of fish
 * as chips, and what is on sale as a list. The kind and the search live in the
 * address bar, so a link from the home screen's categories opens on that kind
 * and going back returns to what was being looked at.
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
  const category = categoryFrom(params.get("category"));

  // The box shows every keystroke; the list follows a moment behind.
  const [typed, setTyped] = React.useState(params.get("q") ?? "");
  const [query, setQuery] = React.useState(typed);
  React.useEffect(() => {
    const timer = window.setTimeout(() => setQuery(typed.trim()), SEARCH_DELAY_MS);
    return () => window.clearTimeout(timer);
  }, [typed]);

  // Keeps the address bar in step with what is on screen, without adding a
  // history entry for every chip pressed or letter typed.
  const show = React.useCallback(
    (next: { category?: Category; q: string }) => {
      const search = new URLSearchParams();
      if (next.category) {
        search.set("category", next.category);
      }
      if ([...next.q].length >= MIN_QUERY_LENGTH) {
        search.set("q", next.q);
      }
      const suffix = search.toString();
      router.replace(suffix ? `/explore?${suffix}` : "/explore", { scroll: false });
    },
    [router],
  );
  React.useEffect(() => {
    show({ category, q: query });
  }, [show, category, query]);

  const { state, retry, more } = useOffers(place, { query, category });
  const searching = [...query].length >= MIN_QUERY_LENGTH;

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
          value={typed}
          onChange={(event) => setTyped(event.target.value)}
          placeholder="Find your favorite catch"
          className="h-[3.25rem] w-full rounded-field bg-primary-soft/70 pl-12 pr-4 text-base text-text transition-shadow duration-200 ease-soft placeholder:text-text-secondary focus-visible:outline-none focus-visible:ring-4 focus-visible:ring-ring/15"
        />
      </div>

      <div className="mt-4">
        <PlaceBar place={place} />
      </div>

      <section aria-labelledby="kinds-heading" className="mt-6">
        <h2 id="kinds-heading" className="text-lg text-text">
          Shop categories
        </h2>
        {/* The row scrolls sideways on a narrow phone; the gutter is bled so chips reach the edge. */}
        <div
          role="radiogroup"
          aria-labelledby="kinds-heading"
          className="-mx-gutter mt-3 flex gap-2 overflow-x-auto px-gutter pb-1 [scrollbar-width:none] [&::-webkit-scrollbar]:hidden"
        >
          {[{ value: undefined, label: "All fish" }, ...CATEGORIES].map((kind) => {
            const selected = kind.value === category;
            return (
              <button
                key={kind.label}
                type="button"
                role="radio"
                aria-checked={selected}
                data-ripple=""
                onClick={() => show({ category: kind.value, q: query })}
                className={cn(
                  "relative h-10 shrink-0 rounded-card border px-4 text-sm transition-[transform,background-color,border-color,color] duration-200 ease-soft active:scale-95 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2",
                  selected
                    ? "border-primary bg-primary font-heading text-primary-foreground [--ripple:var(--color-on-primary)]"
                    : "border-border bg-surface font-medium text-text hover:border-primary/40",
                )}
              >
                {kind.label}
              </button>
            );
          })}
        </div>
      </section>

      <section aria-labelledby="choices-heading" className="mt-6">
        <h2 id="choices-heading" className="text-lg text-text" aria-live="polite">
          {state.status === "ready"
            ? // The API pages its answer and gives no total, so a count is only
              // exact once the last page is in.
              `${state.offers.length}${state.nextCursor ? "+" : ""} fresh ${state.offers.length === 1 ? "choice" : "choices"}`
            : "Fresh choices"}
        </h2>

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
            <p className="text-sm text-text-secondary">
              {searching
                ? `No shop delivering to ${place.label} has “${query}” today.`
                : `No shop delivering to ${place.label} has any of these today.`}
            </p>
          ) : null}

          {state.status === "ready" && state.offers.length > 0 ? (
            <>
              <ul className="grid grid-cols-1 gap-3">
                {state.offers.map((offer, index) => (
                  <li key={offer.item.id} className="animate-rise" style={stagger(index)}>
                    <OfferRow offer={offer} />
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
    </>
  );
}

export { ExploreScreen };
