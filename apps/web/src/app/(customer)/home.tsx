"use client";

import * as React from "react";
import Image from "next/image";
import Link from "next/link";
import { Search } from "lucide-react";

import { AccountLink } from "@/components/account-link";
import { LocationPicker } from "@/components/location-picker";
import { PlaceBar } from "@/components/place-bar";
import { Card } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { Water } from "@/components/water";
import { api } from "@/lib/api";
import { choosePlace, placeFromAddress } from "@/lib/place";
import { usePlace } from "@/lib/use-place";
import { useSession } from "@/lib/use-session";
import { fisherman, ilishOnIce, prawnsOnLeaf } from "@/photos";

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

  // The header is the water; whatever comes first below it (the place picker,
  // or the search field) is pulled up to sit across its lower edge.
  return (
    <main className="pb-10">
      <Water
        className="rounded-b-sheet px-gutter pb-16 pt-5"
        backdrop={
          place.status === "chosen" ? (
            // The catch, fading into the water where the words are.
            <Image
              src={ilishOnIce}
              alt=""
              priority
              placeholder="blur"
              sizes="(min-width: 448px) 290px, 65vw"
              className="absolute inset-y-0 right-0 -z-[1] h-full w-[65%] object-cover [mask-image:linear-gradient(to_right,transparent,black_55%)]"
            />
          ) : null
        }
      >
        <header className="flex min-h-11 items-center justify-between gap-4">
          {place.status === "chosen" ? (
            <PlaceBar place={place.place} onWater />
          ) : (
            <p className="text-xl font-heading tracking-[0.18em]">MAACH</p>
          )}
          <AccountLink onWater />
        </header>

        {place.status === "none" ? (
          <div className="animate-rise">
            <h1 className="mt-8 max-w-[16ch] text-2xl leading-tight">Fresh fish from shops near you</h1>
            <p className="mt-3 max-w-[34ch] text-sm text-surface/80">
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

        {place.status === "chosen" ? (
          <p className="mt-8 max-w-[13ch] animate-rise text-2xl font-heading leading-tight tracking-[-0.015em] [text-shadow:0_1px_12px_rgb(15_39_74/0.35)]">
            This morning&apos;s catch, cut the way you cook it.
          </p>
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
        ) : null}

        {place.status === "none" ? (
          <Card className="animate-rise shadow-float">
            <LocationPicker />
          </Card>
        ) : null}

        {place.status === "chosen" ? (
          <>
            <Link
              href="/search"
              data-ripple=""
              className="relative flex h-14 animate-rise items-center gap-3 rounded-card bg-surface px-4 text-text-secondary shadow-float transition-transform duration-200 ease-soft active:scale-[0.98] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
            >
              <Search className="size-5 shrink-0 text-primary" aria-hidden="true" />
              Search for ilish, rui, chingri…
            </Link>
            <NearbyStores place={place.place} />
          </>
        ) : null}
      </div>
    </main>
  );
}

export { Home };
