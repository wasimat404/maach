"use client";

import * as React from "react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { UserRound } from "lucide-react";

import { api } from "@/lib/api";
import { useT } from "@/lib/i18n/provider";
import { useSession } from "@/lib/use-session";
import { cn } from "@/lib/utils";

/**
 * How many notifications the signed-in person has not read. Asked once per
 * screen: a count that is a page-load old is good enough for a badge, and the
 * order page itself is live.
 */
function useUnreadCount(): number {
  const session = useSession();
  const pathname = usePathname();
  const signedIn = session.status === "signed-in";
  const [count, setCount] = React.useState(0);
  React.useEffect(() => {
    if (!signedIn) {
      return;
    }
    let cancelled = false;
    api
      .GET("/v1/me/notifications", { params: { query: { limit: 1 } } })
      .then(({ data }) => {
        if (!cancelled && data) {
          setCount(data.unread_count);
        }
      })
      .catch(() => undefined);
    return () => {
      cancelled = true;
    };
  }, [signedIn, pathname]);
  return signedIn ? count : 0;
}

/** A count in a small filled pill, for unread notifications. White on the blue header. */
function UnreadBadge({ count, onWater = false }: { count: number; onWater?: boolean }) {
  const t = useT().chrome;
  if (count === 0) {
    return null;
  }
  return (
    <span
      className={cn(
        "tabular animate-pop rounded-chip px-2 py-0.5 text-xs font-heading",
        onWater ? "bg-on-primary text-primary" : "bg-primary text-primary-foreground",
      )}
    >
      {count > 99 ? "99+" : count}
      <span className="sr-only"> {t.unread}</span>
    </span>
  );
}

// "Sign in" for a visitor; the way to their account for someone signed in.
// On the home screen's blue header (`onWater`) it is a pill of clear glass.
function AccountLink({ onWater = false }: { onWater?: boolean }) {
  const session = useSession();
  const unread = useUnreadCount();
  const t = useT().chrome;

  if (session.status === "loading") {
    return <span className="h-10" aria-hidden="true" />;
  }
  const pill = cn(
    "relative inline-flex h-10 shrink-0 items-center gap-2 rounded-chip px-4 text-sm font-heading transition-transform duration-200 ease-soft active:scale-95 focus-visible:outline-none focus-visible:ring-2",
    onWater
      ? "border border-on-primary/25 bg-on-primary/15 text-on-primary [--ripple:var(--color-on-primary)] focus-visible:ring-on-primary"
      : "bg-primary-soft text-primary focus-visible:ring-ring",
  );
  if (session.status === "signed-out") {
    return (
      <Link href="/login" data-ripple="" className={pill}>
        {t.signIn}
      </Link>
    );
  }
  return (
    <Link href="/account" data-ripple="" className={pill}>
      <UserRound className="size-4" aria-hidden="true" />
      {t.account}
      <UnreadBadge count={unread} onWater={onWater} />
    </Link>
  );
}

export { AccountLink, UnreadBadge, useUnreadCount };
