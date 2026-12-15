"use client";

import * as React from "react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { UserRound } from "lucide-react";

import { api } from "@/lib/api";
import { useSession } from "@/lib/use-session";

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

/** A count in a small filled pill, for unread notifications. */
function UnreadBadge({ count }: { count: number }) {
  if (count === 0) {
    return null;
  }
  return (
    <span className="rounded-chip bg-primary px-2 py-0.5 text-xs font-heading text-primary-foreground">
      {count > 99 ? "99+" : count}
      <span className="sr-only"> unread</span>
    </span>
  );
}

// "Sign in" for a visitor; the way to their account for someone signed in.
function AccountLink() {
  const session = useSession();
  const unread = useUnreadCount();

  if (session.status === "loading") {
    return <span className="h-5" aria-hidden="true" />;
  }
  if (session.status === "signed-out") {
    return (
      <Link href="/login" className="text-sm font-heading text-primary">
        Sign in
      </Link>
    );
  }
  return (
    <Link href="/account" className="inline-flex shrink-0 items-center gap-2 text-sm font-heading text-primary">
      <UserRound className="size-4" aria-hidden="true" />
      Account
      <UnreadBadge count={unread} />
    </Link>
  );
}

export { AccountLink, UnreadBadge, useUnreadCount };
