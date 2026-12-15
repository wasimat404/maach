"use client";

import * as React from "react";
import Link from "next/link";
import { Search } from "lucide-react";

import { AccountLink } from "@/components/account-link";
import { LocationPicker } from "@/components/location-picker";
import { PlaceBar } from "@/components/place-bar";
import { Card } from "@/components/ui/card";
import { api } from "@/lib/api";
import { choosePlace, placeFromAddress } from "@/lib/place";
import { usePlace } from "@/lib/use-place";
import { useSession } from "@/lib/use-session";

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

  return (
    <main className="px-gutter pb-10 pt-6">
      <header className="flex items-start justify-between gap-4">
        {place.status === "chosen" ? (
          <PlaceBar place={place.place} />
        ) : (
          <p className="text-sm font-heading text-primary">MAACH</p>
        )}
        <AccountLink />
      </header>

      {place.status === "loading" ? (
        <p className="mt-10 text-sm text-text-secondary" aria-live="polite">
          Loading…
        </p>
      ) : null}

      {place.status === "none" ? (
        <>
          <h1 className="mt-8 text-2xl text-text">Fresh fish from shops near you</h1>
          <p className="mt-2 text-sm text-text-secondary">
            Tell us where to deliver and we will show the fish shops that reach you.
          </p>
          <Card className="mt-6">
            <LocationPicker />
          </Card>
        </>
      ) : null}

      {place.status === "chosen" ? (
        <>
          <Link
            href="/search"
            className="mt-6 flex h-12 items-center gap-3 rounded-button border border-input bg-surface px-4 text-text-muted focus-visible:border-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring/20"
          >
            <Search className="size-5 shrink-0" aria-hidden="true" />
            Search for ilish, rui, chingri…
          </Link>
          <NearbyStores place={place.place} />
        </>
      ) : null}
    </main>
  );
}

export { Home };
