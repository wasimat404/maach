"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { ShoppingBag } from "lucide-react";

import { useCart } from "@/lib/use-cart";

/** A bar along the bottom of the customer screens while there is a cart. */
function CartBar() {
  const cart = useCart();
  const pathname = usePathname();
  // The cart screen is where the bar leads; it does not need it.
  if (!cart || pathname === "/cart") {
    return null;
  }
  const count = cart.lines.length;
  return (
    <>
      {/* Keeps the last of the page clear of the bar. */}
      <div className="h-20" aria-hidden="true" />
      <div className="fixed inset-x-0 bottom-0 z-30 mx-auto w-full max-w-md px-gutter pb-4">
        <Link
          href="/cart"
          className="flex h-14 items-center justify-between gap-3 rounded-button bg-primary px-5 text-primary-foreground shadow-card focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2"
        >
          <span className="flex min-w-0 items-center gap-3">
            <ShoppingBag className="size-5 shrink-0" aria-hidden="true" />
            <span className="truncate">
              {count} {count === 1 ? "item" : "items"} from {cart.store.name}
            </span>
          </span>
          <span className="shrink-0 font-heading">View cart</span>
        </Link>
      </div>
    </>
  );
}

export { CartBar };
