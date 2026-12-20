import * as React from "react";
import Link from "next/link";
import { ChevronLeft } from "lucide-react";

import { FishMotif } from "@/components/art/fish-motif";

interface TopBarProps {
  title: string;
  subtitle?: React.ReactNode;
  /** Where the back chevron leads, and what a screen reader calls it. */
  back: { href: string; label: string };
  /** Something for the right-hand end, such as a link or a count. */
  action?: React.ReactNode;
}

/**
 * The bar from the component inventory: back chevron, title and subtitle. It
 * stays at the top while the screen scrolls underneath it, as frosted glass.
 * The title is the screen's `h1`.
 */
function TopBar({ title, subtitle, back, action }: TopBarProps) {
  return (
    <header className="glass sticky top-0 z-20 flex min-h-16 items-center gap-2 px-2 py-2">
      <Link
        href={back.href}
        aria-label={back.label}
        data-ripple=""
        className="relative flex size-11 shrink-0 items-center justify-center rounded-chip text-primary transition-transform duration-200 ease-soft active:scale-90 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
      >
        <ChevronLeft className="size-6" aria-hidden="true" />
      </Link>
      <div className="min-w-0 flex-1">
        <h1 className="truncate text-base text-text">{title}</h1>
        {subtitle ? <p className="truncate text-sm text-text-secondary">{subtitle}</p> : null}
      </div>
      {action ? (
        <div className="shrink-0 pr-2">{action}</div>
      ) : (
        <FishMotif className="mr-3 h-5 w-10 shrink-0 text-primary/20" />
      )}
    </header>
  );
}

export { TopBar };
