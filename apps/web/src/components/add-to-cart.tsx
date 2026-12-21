"use client";

import * as React from "react";
import Link from "next/link";
import { Check } from "lucide-react";
import type { Schemas } from "@maach/api-client";

import { Stepper } from "@/components/stepper";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogTitle } from "@/components/ui/dialog";
import { addToCart, belongsToAnotherStore, getCart, type Cart } from "@/lib/cart";
import { rupees, weight } from "@/lib/format";
import { useCart } from "@/lib/use-cart";
import { cn } from "@/lib/utils";

type Item = Schemas["ShopItem"];

const ADDED_NOTE_MS = 1400;

interface AddToCartProps {
  store: Cart["store"];
  item: Item;
}

/**
 * Choosing a cut and a weight of one fish and putting it in the cart. Weights
 * move in the item's own steps, from its minimum up to what the store has.
 */
function AddToCart({ store, item }: AddToCartProps) {
  const cart = useCart();
  const [cutCode, setCutCode] = React.useState(item.cuts[0]?.code);
  const [grams, setGrams] = React.useState(item.min_order_grams);
  const [confirming, setConfirming] = React.useState(false);

  // The button says "Added" for a moment after a press, so the tap is seen to
  // have landed even when the cart bar is off screen.
  const [added, setAdded] = React.useState(false);
  React.useEffect(() => {
    if (!added) {
      return;
    }
    const timer = window.setTimeout(() => setAdded(false), ADDED_NOTE_MS);
    return () => window.clearTimeout(timer);
  }, [added]);

  const cut = item.cuts.find((c) => c.code === cutCode);
  if (!cut) {
    return null;
  }

  // What this browser already holds of the item, across cuts: the store's
  // stock has to cover all of it together.
  const inCart = (cart?.store.id === store.id ? cart.lines : [])
    .filter((l) => l.itemId === item.id)
    .reduce((sum, l) => sum + l.grams, 0);
  const room = item.available_grams - inCart;
  const canAdd = grams <= room;

  const add = () => {
    addToCart(store, {
      itemId: item.id,
      cutCode: cut.code,
      grams,
      names: item.names,
      cutNames: cut.names,
      minGrams: item.min_order_grams,
      stepGrams: item.step_grams,
    });
    setGrams(item.min_order_grams);
    setConfirming(false);
    setAdded(true);
  };

  return (
    <div className="mt-3">
      <div role="radiogroup" aria-label={`Cut for ${item.names.en}`} className="flex flex-wrap gap-2">
        {item.cuts.map((c) => {
          const selected = c.code === cut.code;
          return (
            <button
              key={c.code}
              type="button"
              role="radio"
              aria-checked={selected}
              onClick={() => setCutCode(c.code)}
              data-ripple=""
              className={cn(
                "relative h-9 rounded-chip border px-4 text-sm transition-[transform,background-color,border-color,color] duration-200 ease-soft active:scale-95 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2",
                selected
                  ? "border-primary bg-primary font-heading text-primary-foreground [--ripple:var(--color-on-primary)]"
                  : "border-border bg-surface text-text hover:border-primary/40",
              )}
            >
              {c.names.en}
              {c.surcharge_per_kg_paise > 0 ? (
                <span className={selected ? undefined : "text-text-secondary"}> +{rupees(c.surcharge_per_kg_paise)}/kg</span>
              ) : null}
            </button>
          );
        })}
      </div>

      <div className="mt-4 flex items-center justify-between gap-3">
        <Stepper
          label={weight(grams)}
          less={{
            label: `Less ${item.names.en}`,
            disabled: grams <= item.min_order_grams,
            onPress: () => setGrams(grams - item.step_grams),
          }}
          more={{
            label: `More ${item.names.en}`,
            disabled: grams + item.step_grams > room,
            onPress: () => setGrams(grams + item.step_grams),
          }}
        />
        <Button
          type="button"
          size="sm"
          className="min-w-32"
          disabled={!canAdd}
          onClick={() => (belongsToAnotherStore(store.id) ? setConfirming(true) : add())}
        >
          {added ? (
            <span key="added" className="inline-flex animate-pop items-center gap-2">
              <Check aria-hidden="true" />
              Added
            </span>
          ) : (
            "Add to cart"
          )}
        </Button>
      </div>

      {inCart > 0 ? (
        <p className="mt-2 text-sm text-text-secondary">
          {weight(inCart)} in your cart
          {canAdd ? "" : ", which is all this shop has left"}.{" "}
          <Link href="/cart" className="font-heading text-primary">
            View cart
          </Link>
        </p>
      ) : null}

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
    </div>
  );
}

export { AddToCart };
