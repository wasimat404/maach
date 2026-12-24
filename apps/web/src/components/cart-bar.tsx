"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { ShoppingBag } from "lucide-react";

import { hasTabBar } from "@/components/tab-bar";
import { rupees } from "@/lib/format";
import { useT } from "@/lib/i18n/provider";
import { useCart } from "@/lib/use-cart";
import { useCartNudge } from "@/lib/use-cart-nudge";
import { cn } from "@/lib/utils";

/** A bar along the bottom of the customer screens while there is a cart. */
function CartBar() {
  const cart = useCart();
  const pathname = usePathname();
  const t = useT().chrome.cartBar;
  const nudge = useCartNudge();
  // The cart screen is where the bar leads; it does not need it.
  if (!cart || pathname === "/cart") {
    return null;
  }
  const count = cart.lines.length;
  return (
    <>
      {/* Keeps the last of the page clear of the bar. */}
      <div className="h-24" aria-hidden="true" />
      <div
        className={cn(
          "fixed inset-x-0 z-30 mx-auto w-full max-w-md animate-rise px-gutter",
          // On a screen with the tab bar, the cart bar floats just above it.
          hasTabBar(pathname)
            ? "bottom-[calc(4.5rem+env(safe-area-inset-bottom))] pb-3"
            : "bottom-0 pb-[max(1rem,env(safe-area-inset-bottom))]",
        )}
      >
        <Link
          href="/cart"
          data-ripple=""
          className="lit relative flex h-14 items-center justify-between gap-3 rounded-chip bg-primary pl-2 pr-5 text-primary-foreground transition-transform duration-200 ease-soft [--ripple:var(--color-on-primary)] active:scale-[0.98] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2"
        >
          <span className="flex min-w-0 items-center gap-3">
            {/* Keyed on the count, so the bubble bounces when a fish is added. */}
            <span
              key={count}
              className="flex size-10 shrink-0 animate-pop items-center justify-center rounded-chip bg-on-primary/20"
            >
              <ShoppingBag className="size-5" aria-hidden="true" />
            </span>
            <span className="min-w-0">
              <span className="block truncate">{t.summary(count, cart.store.name)}</span>
              {/* What the cart is short of, where it can be reckoned. */}
              {nudge ? (
                <span className="tabular block truncate text-xs text-on-primary/85">
                  {nudge.kind === "free-delivery-reached" ? t.nudge[nudge.kind] : t.nudge[nudge.kind](rupees(nudge.morePaise))}
                </span>
              ) : null}
            </span>
          </span>
          <span className="shrink-0 font-heading">{t.view}</span>
        </Link>
      </div>
    </>
  );
}

export { CartBar };
