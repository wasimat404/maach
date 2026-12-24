"use client";

import * as React from "react";
import { Check } from "lucide-react";

import { FishMotif } from "@/components/art/fish-motif";
import { Water } from "@/components/water";
import { haptic } from "@/lib/haptics";
import { useT } from "@/lib/i18n/provider";
import { cn } from "@/lib/utils";

// How long the screen is held before it clears to show the order, and how long
// the clearing takes. The leap itself is 1.8s of this (see `.leap` in globals.css).
const HOLD_MS = 2900;
const FADE_MS = 450;

// Where each drop of the two splashes flies: `x` is where along the water line
// it starts, `dx`/`dy` how far it travels, `at` when. The first three go up
// with the fish as it leaves the water, the last four when it lands.
const DROPS = [
  { x: "-5.5rem", dx: "-1.6rem", dy: "-3.2rem", at: "0.34s" },
  { x: "-5rem", dx: "-0.2rem", dy: "-4.2rem", at: "0.3s" },
  { x: "-4.5rem", dx: "1.2rem", dy: "-3rem", at: "0.38s" },
  { x: "4rem", dx: "-1.8rem", dy: "-3.4rem", at: "1.62s" },
  { x: "4.5rem", dx: "-0.4rem", dy: "-4.6rem", at: "1.58s" },
  { x: "5rem", dx: "0.9rem", dy: "-3.8rem", at: "1.64s" },
  { x: "5.5rem", dx: "2rem", dy: "-2.6rem", at: "1.7s" },
] as const;

interface OrderPlacedProps {
  /** The shop that now has to answer, once the order has loaded. */
  shop: string | undefined;
  /** Called when the celebration has cleared and can be taken off the screen. */
  onDone: () => void;
}

/**
 * Covers the order screen for three seconds after an order is placed: a fish
 * leaps from the water and dives back, then the tick. The order's own screen
 * is already loaded underneath and shows through as this fades.
 */
function OrderPlaced({ shop, onDone }: OrderPlacedProps) {
  const [leaving, setLeaving] = React.useState(false);
  const t = useT().cart.placed;

  React.useEffect(() => {
    haptic("success");
    const fade = window.setTimeout(() => setLeaving(true), HOLD_MS);
    const done = window.setTimeout(onDone, HOLD_MS + FADE_MS);
    return () => {
      window.clearTimeout(fade);
      window.clearTimeout(done);
    };
  }, [onDone]);

  return (
    <div
      role="status"
      className={cn(
        "fixed inset-y-0 left-1/2 z-50 w-full max-w-md -translate-x-1/2 transition-opacity ease-soft",
        leaving && "pointer-events-none opacity-0",
      )}
      style={{ transitionDuration: `${FADE_MS}ms` }}
    >
      <Water className="flex h-full flex-col items-center justify-center px-gutter text-center">
        <div className="leap" aria-hidden="true">
          <FishMotif tinted className="leap-fish" />
          <div className="leap-drops">
            {DROPS.map((drop, index) => (
              <i
                key={index}
                style={{ left: drop.x, "--dx": drop.dx, "--dy": drop.dy, "--at": drop.at } as React.CSSProperties}
              />
            ))}
          </div>
        </div>
        <div className="w-64 overflow-hidden" aria-hidden="true">
          <svg viewBox="0 0 512 12" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" className="leap-water h-3">
            <path d="M0 7q16-10 32 0t32 0 32 0 32 0 32 0 32 0 32 0 32 0 32 0 32 0 32 0 32 0 32 0 32 0 32 0 32 0" />
          </svg>
        </div>

        <span className="mt-8 flex size-14 animate-pop items-center justify-center rounded-chip bg-on-primary text-primary [animation-delay:1.75s]">
          <Check className="size-7" strokeWidth={3} aria-hidden="true" />
        </span>
        <p className="mt-5 animate-rise text-2xl font-heading [animation-delay:1.85s]">{t.title}</p>
        <p className="mt-2 max-w-[26ch] animate-rise text-sm text-on-primary/80 [animation-delay:1.95s]">
          {shop === undefined ? t.acceptUnnamed : t.accept(shop)}
        </p>
      </Water>
    </div>
  );
}

export { OrderPlaced };
