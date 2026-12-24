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
import { starterPack, type Pack } from "@/lib/offer";
import { useCart } from "@/lib/use-cart";
import { cn } from "@/lib/utils";
import { photoFor } from "@/photos";

type Offer = Schemas["Offer"];

const ADDED_NOTE_MS = 1200;

/** "Whole • 1 kg": the pack a tile's price is for. */
function packLabel(pack: Pack): string {
  return `${pack.cut.names.en} • ${weight(pack.grams)}`;
}

/** The shop's first tag on the fish, as the small green label over its picture. */
function Tag({ offer, className }: { offer: Offer; className?: string }) {
  const tag = offer.item.tags[0];
  if (!tag) {
    return null;
  }
  return (
    <span
      className={cn(
        "rounded-chip bg-success-soft px-2.5 py-1 text-2xs font-heading uppercase tracking-wide text-success",
        className,
      )}
    >
      {tag}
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
          <Tag offer={offer} className="absolute left-2 top-2" />
        </span>
        <span className="mt-3 block px-1">
          <span className="block truncate font-heading text-text">{item.names.en}</span>
          <span className="mt-1 block truncate text-xs text-text-secondary">{packLabel(pack)}</span>
          <span className="mt-1 block truncate text-xs text-text-muted">{shop.name}</span>
          <span className="tabular mt-2 block text-lg font-heading text-text">{rupees(pack.pricePaise)}</span>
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
          {bestPrice ? (
            <span className="mb-1.5 inline-flex items-center gap-1 rounded-chip bg-success-soft px-2.5 py-1 text-2xs font-heading uppercase tracking-wide text-success">
              <BadgeIndianRupee className="size-3.5" aria-hidden="true" />
              Best price
            </span>
          ) : (
            <Tag offer={offer} className="mb-1.5" />
          )}
          <span className="block w-full truncate text-lg font-heading text-text">{item.names.en}</span>
          <span className="tabular mt-0.5 block w-full truncate text-xs text-text-secondary">
            {packLabel(pack)} · {rupees(item.price_per_kg_paise)}/kg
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
          <span className="tabular mt-auto block pt-1.5 text-lg font-heading text-text">{rupees(pack.pricePaise)}</span>
        </span>
      </Link>
      <SaveButton fish={item.fish} className="absolute right-3 top-3" />
      <QuickAdd offer={offer} pack={pack} className="absolute bottom-3 right-3" />
    </div>
  );
}

export { OfferRow, OfferTile };
