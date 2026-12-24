"use client";

import * as React from "react";
import Link from "next/link";
import { Check } from "lucide-react";
import type { Schemas } from "@maach/api-client";

import { AfterCut } from "@/components/after-cut";
import { Stepper } from "@/components/stepper";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogTitle } from "@/components/ui/dialog";
import { addToCart, belongsToAnotherStore, getCart, type Cart } from "@/lib/cart";
import { rupees } from "@/lib/format";
import { useFormat, useNames, useT } from "@/lib/i18n/provider";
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
  const words = useT();
  const t = words.shop.add;
  const f = useFormat();
  const named = useNames();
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
  const fish = named(item.names).name;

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
      <div role="radiogroup" aria-label={t.cutFor(fish)} className="flex flex-wrap gap-2">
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
              {named(c.names).name}
              {c.surcharge_per_kg_paise > 0 ? (
                <span className={selected ? undefined : "text-text-secondary"}>
                  {` +${rupees(c.surcharge_per_kg_paise)}${words.units.perKg}`}
                </span>
              ) : null}
            </button>
          );
        })}
      </div>

      {/* What the chosen weight comes to in the chosen cut, where the shop has said. */}
      {cut && (cut.after_cut_percent || cut.pieces_per_kg) ? (
        <div className="mt-3">
          <AfterCut grams={grams} afterCutPercent={cut.after_cut_percent} piecesPerKg={cut.pieces_per_kg} />
          <p className="mt-0.5 text-xs text-text-muted">{words.catalogue.cut.weighedWhole}</p>
        </div>
      ) : null}

      <div className="mt-4 flex items-center justify-between gap-3">
        <Stepper
          label={f.weight(grams)}
          less={{
            label: words.shop.stepper.less(fish),
            disabled: grams <= item.min_order_grams,
            onPress: () => setGrams(grams - item.step_grams),
          }}
          more={{
            label: words.shop.stepper.more(fish),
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
              {t.added}
            </span>
          ) : (
            t.add
          )}
        </Button>
      </div>

      {inCart > 0 ? (
        <p className="mt-2 text-sm text-text-secondary">
          {canAdd ? t.inCart(f.weight(inCart)) : t.inCartAllLeft(f.weight(inCart))}{" "}
          <Link href="/cart" className="font-heading text-primary">
            {t.viewCart}
          </Link>
        </p>
      ) : null}

      <Dialog open={confirming} onOpenChange={setConfirming}>
        <DialogContent>
          <DialogTitle>{t.newCart.title}</DialogTitle>
          <DialogDescription>{t.newCart.body(getCart()?.store.name ?? "")}</DialogDescription>
          <DialogFooter>
            <Button variant="secondary" onClick={() => setConfirming(false)}>
              {t.newCart.keep}
            </Button>
            <Button onClick={add}>{t.newCart.start}</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}

export { AddToCart };
