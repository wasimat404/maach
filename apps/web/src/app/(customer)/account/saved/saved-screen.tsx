"use client";

import * as React from "react";
import Image from "next/image";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { Heart, Star } from "lucide-react";
import type { Schemas } from "@maach/api-client";

import { ListSkeleton } from "@/components/list-skeleton";
import { SaveButton } from "@/components/save-button";
import { TopBar } from "@/components/top-bar";
import { Button } from "@/components/ui/button";
import { rupees } from "@/lib/format";
import { stagger } from "@/lib/motion";
import { payPerKg } from "@/lib/offer";
import { refreshSaved, type SavedFish, type SavedShop } from "@/lib/saved";
import { useOffers } from "@/lib/use-offers";
import { usePlace } from "@/lib/use-place";
import { useSaved } from "@/lib/use-saved";
import { useSession } from "@/lib/use-session";
import type { Place } from "@/lib/place";
import { photoFor } from "@/photos";

type Offer = Schemas["Offer"];

/** Who has a fish today: how many shops, and the lowest price among them. */
interface OnSale {
  shops: number;
  fromPaise: number;
}

/**
 * Looks through everything on sale near a place for the fish on a list. One
 * request answers for the whole list, since the list is short and what is on
 * sale near one place is a page or two.
 */
function onSaleByFish(offers: Offer[]): Map<string, OnSale> {
  const found = new Map<string, OnSale>();
  for (const { item } of offers) {
    const seen = found.get(item.fish.id);
    found.set(item.fish.id, {
      shops: (seen?.shops ?? 0) + 1,
      fromPaise: Math.min(seen?.fromPaise ?? Infinity, payPerKg(item)),
    });
  }
  return found;
}

// The most one request returns: the whole of what is on sale near one place.
const EVERYTHING = { limit: 100 };

function FishRow({ fish, onSale, placed }: { fish: SavedFish; onSale: OnSale | undefined; placed: boolean }) {
  const photo = photoFor(fish);
  return (
    <div className="lift relative rounded-tile border border-border bg-card shadow-card">
      <Link
        href={`/explore?q=${encodeURIComponent(fish.names.en)}`}
        data-ripple=""
        className="relative flex items-center gap-3 rounded-tile p-3 pr-14 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
      >
        <Image
          src={photo.image}
          alt={photo.exact ? photo.alt : ""}
          placeholder="blur"
          sizes="64px"
          className="size-16 shrink-0 rounded-[14px] object-cover"
        />
        <span className="min-w-0 flex-1">
          <span className="block truncate font-heading text-text">{fish.names.en}</span>
          {fish.names.bn ? (
            <span lang="bn" className="block truncate text-sm text-text-secondary">
              {fish.names.bn}
            </span>
          ) : null}
          {onSale ? (
            <span className="tabular mt-1 block text-sm text-success">
              From {rupees(onSale.fromPaise)}/kg at {onSale.shops} {onSale.shops === 1 ? "shop" : "shops"} near you
            </span>
          ) : placed ? (
            <span className="mt-1 block text-sm text-text-muted">Not on sale near you today</span>
          ) : null}
        </span>
      </Link>
      <SaveButton fish={fish} className="absolute right-3 top-1/2 -translate-y-1/2" />
    </div>
  );
}

function ShopRow({ shop }: { shop: SavedShop }) {
  return (
    <div className="lift relative rounded-tile border border-border bg-card shadow-card">
      <Link
        href={`/v/${shop.slug}`}
        data-ripple=""
        className="relative block rounded-tile p-4 pr-14 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
      >
        <span className="block truncate font-heading text-text">{shop.name}</span>
        <span className="mt-1 flex items-center gap-1.5 text-sm text-text-secondary">
          {shop.rating_avg !== null && shop.rating_count > 0 ? (
            <>
              <Star className="size-4 shrink-0 text-warning" aria-hidden="true" />
              <span className="tabular text-text">
                {shop.rating_avg.toFixed(1)} ({shop.rating_count})
              </span>
            </>
          ) : (
            "No reviews yet"
          )}
        </span>
      </Link>
      <SaveButton shop={shop} className="absolute right-3 top-1/2 -translate-y-1/2" />
    </div>
  );
}

/** The saved fish of someone who has chosen where to deliver, with who sells each today. */
function FishNear({ fish, place }: { fish: SavedFish[]; place: Place }) {
  const { state: offers } = useOffers(place, EVERYTHING);
  const onSale = React.useMemo(
    () => (offers.status === "ready" ? onSaleByFish(offers.offers) : new Map<string, OnSale>()),
    [offers],
  );
  // Until the answer is in, saying "not on sale" would be a guess.
  const placed = offers.status === "ready";
  return <FishList fish={fish} onSale={onSale} placed={placed} />;
}

function FishList({ fish, onSale, placed }: { fish: SavedFish[]; onSale: Map<string, OnSale>; placed: boolean }) {
  return (
    <ul className="mt-4 grid grid-cols-1 gap-card-gap">
      {fish.map((f, index) => (
        <li key={f.id} className="animate-rise" style={stagger(index)}>
          <FishRow fish={f} onSale={onSale.get(f.id)} placed={placed} />
        </li>
      ))}
    </ul>
  );
}

/** The wish list and the favourite shops of the signed-in customer. */
function SavedScreen() {
  const session = useSession();
  const saved = useSaved();
  const place = usePlace();
  const router = useRouter();
  const pathname = usePathname();

  React.useEffect(() => {
    if (session.status === "signed-out") {
      router.replace(`/login?next=${encodeURIComponent(pathname)}`);
    }
  }, [session.status, router, pathname]);

  // The lists may have been changed on another phone since they were fetched.
  React.useEffect(() => {
    if (session.status === "signed-in") {
      void refreshSaved();
    }
  }, [session.status]);

  const nothing = saved.status === "ready" && saved.fish.length === 0 && saved.shops.length === 0;

  return (
    <main className="pb-10">
      <TopBar title="Saved" subtitle="Your wish list and favourite shops" back={{ href: "/account", label: "Your account" }} />

      <div className="px-gutter pt-5">
        {saved.status !== "ready" ? <ListSkeleton label="Loading what you saved…" /> : null}

        {nothing ? (
          <div className="flex animate-rise flex-col items-center pt-12 text-center">
            <span className="flex size-20 items-center justify-center rounded-chip bg-primary-soft text-primary">
              <Heart className="size-9" aria-hidden="true" />
            </span>
            <h2 className="mt-5 text-xl text-text">Nothing saved yet</h2>
            <p className="mt-2 max-w-[30ch] text-sm text-text-secondary">
              Tap the heart on a fish or a shop and it will be waiting for you here.
            </p>
            <Button asChild className="mt-6">
              <Link href="/explore">Look at today&apos;s fish</Link>
            </Button>
          </div>
        ) : null}

        {saved.status === "ready" && saved.fish.length > 0 ? (
          <section aria-labelledby="saved-fish-heading">
            <h2 id="saved-fish-heading" className="text-xl text-text">
              Your wish list
            </h2>
            {place.status === "chosen" ? (
              <FishNear fish={saved.fish} place={place.place} />
            ) : (
              <>
                <p className="mt-1 text-sm text-text-secondary">
                  Choose where to deliver on the home screen to see who has each one today.
                </p>
                <FishList fish={saved.fish} onSale={new Map()} placed={false} />
              </>
            )}
          </section>
        ) : null}

        {saved.status === "ready" && saved.shops.length > 0 ? (
          <section aria-labelledby="saved-shops-heading" className="mt-8 first:mt-0">
            <h2 id="saved-shops-heading" className="text-xl text-text">
              Favourite shops
            </h2>
            <ul className="mt-4 grid grid-cols-1 gap-card-gap">
              {saved.shops.map((shop, index) => (
                <li key={shop.id} className="animate-rise" style={stagger(index)}>
                  <ShopRow shop={shop} />
                </li>
              ))}
            </ul>
          </section>
        ) : null}
      </div>
    </main>
  );
}

export { SavedScreen };
