"use client";

import * as React from "react";
import Link from "next/link";
import { Minus, Plus } from "lucide-react";
import type { Schemas } from "@maach/api-client";

import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogTitle } from "@/components/ui/dialog";
import { addToCart, belongsToAnotherStore, getCart, type Cart } from "@/lib/cart";
import { rupees, weight } from "@/lib/format";
import { useCart } from "@/lib/use-cart";
import { cn } from "@/lib/utils";

type Item = Schemas["ShopItem"];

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
              className={cn(
                "rounded-chip border px-3 py-1 text-sm transition-colors",
                selected ? "border-primary bg-primary text-primary-foreground" : "border-border bg-primary-soft text-text",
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

      <div className="mt-3 flex items-center justify-between gap-3">
        <div className="flex items-center gap-2">
          <Button
            type="button"
            variant="secondary"
            size="icon"
            aria-label={`Less ${item.names.en}`}
            disabled={grams <= item.min_order_grams}
            onClick={() => setGrams(grams - item.step_grams)}
          >
            <Minus aria-hidden="true" />
          </Button>
          <output aria-live="polite" className="min-w-16 text-center font-heading text-text">
            {weight(grams)}
          </output>
          <Button
            type="button"
            variant="secondary"
            size="icon"
            aria-label={`More ${item.names.en}`}
            disabled={grams + item.step_grams > room}
            onClick={() => setGrams(grams + item.step_grams)}
          >
            <Plus aria-hidden="true" />
          </Button>
        </div>
        <Button
          type="button"
          size="sm"
          disabled={!canAdd}
          onClick={() => (belongsToAnotherStore(store.id) ? setConfirming(true) : add())}
        >
          Add to cart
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
