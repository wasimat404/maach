"use client";

import * as React from "react";
import Image from "next/image";
import Link from "next/link";
import { BadgeIndianRupee, Check, Plus, Star } from "lucide-react";
import type { Schemas } from "@maach/api-client";

import { SaveButton } from "@/components/save-button";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogTitle } from "@/components/ui/dialog";
import { addToCart, belongsToAnotherStore, getCart } from "@/lib/cart";
import { rupees, weight } from "@/lib/format";
import { payPerKg, percentOff, starterPack, type Pack } from "@/lib/offer";
import { useCart } from "@/lib/use-cart";
import { cn } from "@/lib/utils";
import { photoFor } from "@/photos";

type Offer = Schemas["Offer"];

const ADDED_NOTE_MS = 1200;

/** "Whole • 1 kg": the pack a tile's price is for. */
function packLabel(pack: Pack): string {
  return `${pack.cut.names.en} • ${weight(pack.grams)}`;
}

const LABEL = "rounded-chip px-2.5 py-1 text-2xs font-heading uppercase tracking-wide";

/**
 * The one small label a fish carries in a list. There is room for one, so the
 * thing most likely to change a customer's mind wins: money off, then that it
 * came in today, then that it is new, then whatever the shop tagged it.
 */
function Mark({ offer, className }: { offer: Offer; className?: string }) {
  const { item } = offer;
  const off = percentOff(item);
  if (off !== null) {
    return <span className={cn(LABEL, "tabular bg-danger-soft text-danger", className)}>{off}% off</span>;
  }
  if (item.fresh_today) {
    return <span className={cn(LABEL, "bg-success-soft text-success", className)}>Fresh today</span>;
  }
  if (item.new) {
    return <span className={cn(LABEL, "bg-primary-soft text-primary", className)}>New</span>;
  }
  const tag = item.tags[0];
  return tag ? <span className={cn(LABEL, "bg-success-soft text-success", className)}>{tag}</span> : null;
}

/** What a pack costs, with the usual price struck through beside it during a deal. */
function PackPrice({ pack, className }: { pack: Pack; className?: string }) {
  return (
    <span className={cn("tabular flex items-baseline gap-2", className)}>
      <span className="text-lg font-heading text-text">{rupees(pack.pricePaise)}</span>
      {pack.usualPaise !== null ? (
        <s className="text-xs text-text-muted">
          <span className="sr-only">usually </span>
          {rupees(pack.usualPaise)}
        </s>
      ) : null}
    </span>
  );
}

/**
 * The square "+" that puts a fish's starter pack in the cart. An order comes
 * from one shop, so adding from another asks first, as the shop's own page does.
 */
function QuickAdd({ offer, pack, className }: { offer: Offer; pack: Pack; className?: string }) {
  const cart = useCart();
  const [confirming, setConfirming] = React.useState(false);
  const [added, setAdded] = React.useState(false);

  React.useEffect(() => {
    if (!added) {
      return;
    }
    const timer = window.setTimeout(() => setAdded(false), ADDED_NOTE_MS);
    return () => window.clearTimeout(timer);
  }, [added]);

  const { item, shop } = offer;
  // The shop's stock has to cover what the cart already holds of this fish.
  const inCart = (cart?.store.id === shop.id ? cart.lines : [])
    .filter((line) => line.itemId === item.id)
    .reduce((sum, line) => sum + line.grams, 0);
  const canAdd = item.available && inCart + pack.grams <= item.available_grams;

  const add = () => {
    addToCart(
      { id: shop.id, slug: shop.slug, name: shop.name },
      {
        itemId: item.id,
        cutCode: pack.cut.code,
        grams: pack.grams,
        names: item.names,
        cutNames: pack.cut.names,
        minGrams: item.min_order_grams,
        stepGrams: item.step_grams,
      },
    );
    setConfirming(false);
    setAdded(true);
  };

  return (
    <>
      <button
        type="button"
        data-ripple=""
        aria-label={`Add ${item.names.en}, ${packLabel(pack)}, to cart`}
        disabled={!canAdd}
        onClick={() => (belongsToAnotherStore(shop.id) ? setConfirming(true) : add())}
        className={cn(
          "lit relative flex size-9 items-center justify-center rounded-button bg-primary text-primary-foreground transition-transform duration-200 ease-soft [--ripple:var(--color-on-primary)] active:scale-90 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 disabled:bg-text-muted disabled:shadow-none",
          className,
        )}
      >
        {added ? (
          <Check key="added" className="size-5 animate-pop" aria-hidden="true" />
        ) : (
          <Plus className="size-5" aria-hidden="true" />
        )}
      </button>

      <Dialog open={confirming} onOpenChange={setConfirming}>
        <DialogContent>
          <DialogTitle>Start a new cart?</DialogTitle>
          <DialogDescription>
            Your cart has fish from {getCart()?.store.name}. An order comes from one shop, so adding this will empty
            it.
          </DialogDescription>
          <DialogFooter>
            <Button variant="secondary" onClick={() => setConfirming(false)}>
              Keep my cart
            </Button>
            <Button onClick={add}>Start a new cart</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  );
}

/**
 * A fish as a tile in the home screen's grid: picture, name, pack and price,
 * with the "+" in the corner. The tile leads to the shop selling it.
 */
function OfferTile({ offer }: { offer: Offer }) {
  const { item, shop } = offer;
  const pack = starterPack(item);
  const photo = photoFor(item.fish);
  if (!pack) {
    return null;
  }
  return (
    <div className="lift relative rounded-tile border border-border bg-card shadow-card">
      <Link
        href={`/v/${shop.slug}`}
        data-ripple=""
        className="relative block rounded-tile p-2 pb-4 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
      >
        <span className="relative block">
          <Image
            src={photo.image}
            alt={photo.exact ? photo.alt : ""}
            placeholder="blur"
            sizes="(min-width: 448px) 190px, 45vw"
            className="aspect-[3/2] w-full rounded-[14px] object-cover"
          />
          <Mark offer={offer} className="absolute left-2 top-2" />
        </span>
        <span className="mt-3 block px-1">
          <span className="block truncate font-heading text-text">{item.names.en}</span>
          <span className="mt-1 block truncate text-xs text-text-secondary">{packLabel(pack)}</span>
          <span className="mt-1 block truncate text-xs text-text-muted">{shop.name}</span>
          <PackPrice pack={pack} className="mt-2" />
        </span>
      </Link>
      <SaveButton fish={item.fish} className="absolute right-3.5 top-3.5" />
      <QuickAdd offer={offer} pack={pack} className="absolute bottom-3 right-3" />
    </div>
  );
}

/**
 * The same fish as a row in Explore's list: a larger picture on the left and
 * room for the shop's rating and the price per kilogram, which is what the
 * list is sorted and filtered by. `bestPrice` marks the cheapest of a fish
 * that more than one shop is selling.
 */
function OfferRow({ offer, bestPrice = false }: { offer: Offer; bestPrice?: boolean }) {
  const { item, shop } = offer;
  const pack = starterPack(item);
  const photo = photoFor(item.fish);
  if (!pack) {
    return null;
  }
  return (
    <div className="lift relative rounded-tile border border-border bg-card shadow-card">
      <Link
        href={`/v/${shop.slug}`}
        data-ripple=""
        className="relative flex gap-3 rounded-tile p-3 pr-14 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
      >
        <Image
          src={photo.image}
          alt={photo.exact ? photo.alt : ""}
          placeholder="blur"
          sizes="128px"
          className="size-32 shrink-0 rounded-[14px] object-cover"
        />
        <span className="flex min-w-0 flex-1 flex-col items-start py-0.5">
          {/* One label a row. Money off says more than "cheapest of two", so a deal keeps its own. */}
          {bestPrice && percentOff(item) === null ? (
            <span className="mb-1.5 inline-flex items-center gap-1 rounded-chip bg-success-soft px-2.5 py-1 text-2xs font-heading uppercase tracking-wide text-success">
              <BadgeIndianRupee className="size-3.5" aria-hidden="true" />
              Best price
            </span>
          ) : (
            <Mark offer={offer} className="mb-1.5" />
          )}
          <span className="block w-full truncate text-lg font-heading text-text">{item.names.en}</span>
          {/* The price per kilogram leads: it is what the list is sorted by, and
              on a narrow phone it is the end of the line that gets cut short. */}
          <span className="tabular mt-0.5 block w-full truncate text-xs text-text-secondary">
            {rupees(payPerKg(item))}/kg · {packLabel(pack)}
          </span>
          <span className="mt-1.5 flex w-full items-center gap-1.5 text-xs text-text-secondary">
            {shop.rating_avg !== null && shop.rating_count > 0 ? (
              <>
                <Star className="size-4 shrink-0 text-warning" aria-hidden="true" />
                <span className="tabular shrink-0 text-text">
                  {shop.rating_avg.toFixed(1)} ({shop.rating_count})
                </span>
                <span aria-hidden="true">·</span>
              </>
            ) : null}
            <span className="truncate">{shop.name}</span>
          </span>
          <PackPrice pack={pack} className="mt-auto pt-1.5" />
        </span>
      </Link>
      <SaveButton fish={item.fish} className="absolute right-3 top-3" />
      <QuickAdd offer={offer} pack={pack} className="absolute bottom-3 right-3" />
    </div>
  );
}

export { OfferRow, OfferTile };
