"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { House, LayoutGrid, ReceiptText, UserRound, type LucideIcon } from "lucide-react";

import { useT } from "@/lib/i18n/provider";
import { cn } from "@/lib/utils";

interface Tab {
  href: string;
  /** Which of the tab names in the dictionary this one is. */
  name: "home" | "explore" | "orders" | "profile";
  icon: LucideIcon;
}

// The four places the approved design keeps one tap away.
const TABS: readonly Tab[] = [
  { href: "/", name: "home", icon: House },
  { href: "/explore", name: "explore", icon: LayoutGrid },
  { href: "/orders", name: "orders", icon: ReceiptText },
  { href: "/account", name: "profile", icon: UserRound },
];

/**
 * Whether a screen carries the tab bar. Only the four tabs' own screens do: a
 * screen further in (a shop, the cart, an order) has a back chevron instead,
 * and its foot is free for what that screen needs.
 */
function hasTabBar(pathname: string): boolean {
  return TABS.some((tab) => tab.href === pathname);
}

/** The bar along the foot of the customer's top-level screens. */
function TabBar() {
  const pathname = usePathname();
  const t = useT().chrome.tabs;
  if (!hasTabBar(pathname)) {
    return null;
  }
  return (
    <>
      {/* Keeps the last of the page clear of the bar. */}
      <div className="h-20" aria-hidden="true" />
      <nav
        aria-label={t.label}
        className="glass fixed inset-x-0 bottom-0 z-30 mx-auto w-full max-w-md pb-[env(safe-area-inset-bottom)]"
      >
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
                  <tab.icon
                    className={cn("size-6 transition-transform duration-300 ease-spring", current && "scale-110")}
                    aria-hidden="true"
                  />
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

export { hasTabBar, TabBar };
