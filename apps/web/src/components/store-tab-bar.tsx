"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { House, LayoutGrid, ReceiptText, UserRound, type LucideIcon } from "lucide-react";

import { useT } from "@/lib/i18n/provider";
import { cn } from "@/lib/utils";

interface Tab {
  href: string;
  /** Which of the tab names in the dictionary this one is. */
  name: "home" | "products" | "orders" | "account";
  icon: LucideIcon;
}

// The four places the approved design keeps one tap away in the shop's app.
const TABS: readonly Tab[] = [
  { href: "/vendor", name: "home", icon: House },
  { href: "/vendor/products", name: "products", icon: LayoutGrid },
  { href: "/vendor/orders", name: "orders", icon: ReceiptText },
  { href: "/vendor/account", name: "account", icon: UserRound },
];

/**
 * The bar along the foot of the shop's top-level screens. As in the
 * customer's app, a screen further in (a listing, an order) has a back
 * chevron instead and its foot to itself.
 */
function StoreTabBar() {
  const pathname = usePathname();
  const t = useT().store.tabs;
  if (!TABS.some((tab) => tab.href === pathname)) {
    return null;
  }
  return (
    <>
      {/* Keeps the last of the page clear of the bar. */}
      <div className="h-20" aria-hidden="true" />
      <nav aria-label={t.label} className="glass fixed inset-x-0 bottom-0 z-30 mx-auto w-full max-w-md pb-[env(safe-area-inset-bottom)] print:hidden">
        <ul className="grid h-[4.5rem] grid-cols-4">
          {TABS.map((tab) => {
            const current = tab.href === pathname;
            return (
              <li key={tab.href}>
                <Link
                  href={tab.href}
                  data-ripple=""
                  aria-current={current ? "page" : undefined}
                  className={cn(
                    "relative flex h-full flex-col items-center justify-center gap-1.5 text-xs transition-colors duration-200 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring",
                    current ? "font-heading text-primary" : "text-text-secondary",
                  )}
                >
                  <tab.icon className="size-6" aria-hidden="true" />
                  {t[tab.name]}
                </Link>
              </li>
            );
          })}
        </ul>
      </nav>
    </>
  );
}

export { StoreTabBar };
