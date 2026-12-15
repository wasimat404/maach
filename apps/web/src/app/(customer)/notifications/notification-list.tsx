"use client";

import * as React from "react";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { ArrowLeft } from "lucide-react";
import type { Schemas } from "@maach/api-client";

import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { api, describeError, NETWORK_ERROR } from "@/lib/api";
import { dateTime } from "@/lib/format";
import { useSession } from "@/lib/use-session";
import { cn } from "@/lib/utils";

type Notification = Schemas["Notification"];

type Listing =
  | { status: "loading" }
  | { status: "failed"; message: string }
  | { status: "ready"; items: Notification[]; nextCursor: string | null; loadingMore: boolean };

/**
 * What the customer has been told, newest first. Opening the screen marks
 * what it shows as read, up to the newest notification on it: one that arrives
 * a moment later is still new the next time.
 */
function NotificationList() {
  const session = useSession();
  const router = useRouter();
  const pathname = usePathname();
  const [listing, setListing] = React.useState<Listing>({ status: "loading" });

  React.useEffect(() => {
    if (session.status === "signed-out") {
      router.replace(`/login?next=${encodeURIComponent(pathname)}`);
    }
  }, [session.status, router, pathname]);

  const load = React.useCallback(async (cursor: string | null, shown: Notification[]) => {
    setListing(cursor ? { status: "ready", items: shown, nextCursor: cursor, loadingMore: true } : { status: "loading" });
    try {
      const { data, error, response } = await api.GET("/v1/me/notifications", {
        params: { query: { cursor: cursor ?? undefined } },
      });
      if (!data) {
        setListing({ status: "failed", message: describeError(error, response) });
        return;
      }
      setListing({ status: "ready", items: [...shown, ...data.items], nextCursor: data.next_cursor, loadingMore: false });
      // The first page holds the newest; everything up to it has now been seen.
      const newest = data.items[0];
      if (!cursor && newest && data.unread_count > 0) {
        void api.POST("/v1/me/notifications/read", { body: { up_to: newest.created_at } }).catch(() => undefined);
      }
    } catch {
      setListing({ status: "failed", message: NETWORK_ERROR });
    }
  }, []);

  const signedIn = session.status === "signed-in";
  React.useEffect(() => {
    if (signedIn) {
      void load(null, []);
    }
  }, [signedIn, load]);

  return (
    <main className="px-gutter pb-10 pt-6">
      <Link href="/account" className="inline-flex items-center gap-2 text-sm font-heading text-primary">
        <ArrowLeft className="size-4" aria-hidden="true" />
        Your account
      </Link>
      <h1 className="mt-6 text-2xl text-text">Notifications</h1>

      {!signedIn || listing.status === "loading" ? (
        <p className="mt-6 text-sm text-text-secondary" aria-live="polite">
          Loading…
        </p>
      ) : null}

      {signedIn && listing.status === "failed" ? (
        <div className="mt-6">
          <p role="alert" className="rounded-card bg-danger-soft p-4 text-sm text-danger">
            {listing.message}
          </p>
          <Button variant="secondary" className="mt-4" onClick={() => void load(null, [])}>
            Try again
          </Button>
        </div>
      ) : null}

      {signedIn && listing.status === "ready" ? (
        listing.items.length === 0 ? (
          <p className="mt-6 text-sm text-text-secondary">Nothing yet. News of your orders will appear here.</p>
        ) : (
          <>
            <ul className="mt-6 grid gap-card-gap">
              {listing.items.map((item) => {
                const unread = item.read_at === null;
                // A store owner's inbox also holds notices about orders placed
                // with the store. Those are not theirs as a customer, and the
                // order page here would not find them.
                const orderId = item.data.audience === "customer" ? item.data.order_id : undefined;
                const body = (
                  <Card className={cn(unread && "border-primary bg-primary-soft")}>
                    <div className="flex items-start justify-between gap-3">
                      <h2 className="font-heading text-text">
                        {item.title}
                        {unread ? <span className="sr-only"> (new)</span> : null}
                      </h2>
                      <span className="shrink-0 text-sm text-text-secondary">{dateTime(item.created_at)}</span>
                    </div>
                    <p className="mt-1 text-sm text-text-secondary">{item.body}</p>
                  </Card>
                );
                return (
                  <li key={item.id}>
                    {orderId ? (
                      <Link
                        href={`/orders/${orderId}`}
                        className="block rounded-card focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                      >
                        {body}
                      </Link>
                    ) : (
                      body
                    )}
                  </li>
                );
              })}
            </ul>
            {listing.nextCursor ? (
              <Button
                variant="secondary"
                fullWidth
                className="mt-4"
                disabled={listing.loadingMore}
                onClick={() => void load(listing.nextCursor, listing.items)}
              >
                {listing.loadingMore ? "Loading…" : "Show older"}
              </Button>
            ) : null}
          </>
        )
      ) : null}
    </main>
  );
}

export { NotificationList };
