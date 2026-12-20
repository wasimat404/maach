"use client";

import * as React from "react";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { ReceiptIndianRupee } from "lucide-react";
import type { Schemas } from "@maach/api-client";

import { ListSkeleton } from "@/components/list-skeleton";
import { OrderStatusBadge } from "@/components/order-status";
import { TopBar } from "@/components/top-bar";
import { Button } from "@/components/ui/button";
import { CardLink } from "@/components/ui/card";
import { api, describeError, NETWORK_ERROR } from "@/lib/api";
import { dateTime, rupees } from "@/lib/format";
import { stagger } from "@/lib/motion";
import { useSession } from "@/lib/use-session";

type Order = Schemas["Order"];

type Listing =
  | { status: "loading" }
  | { status: "failed"; message: string }
  | { status: "ready"; orders: Order[]; nextCursor: string | null; loadingMore: boolean };

function OrderList() {
  const session = useSession();
  const router = useRouter();
  const pathname = usePathname();
  const [listing, setListing] = React.useState<Listing>({ status: "loading" });

  React.useEffect(() => {
    if (session.status === "signed-out") {
      router.replace(`/login?next=${encodeURIComponent(pathname)}`);
    }
  }, [session.status, router, pathname]);

  const load = React.useCallback(async (cursor: string | null, shown: Order[]) => {
    setListing(cursor ? { status: "ready", orders: shown, nextCursor: cursor, loadingMore: true } : { status: "loading" });
    try {
      const { data, error, response } = await api.GET("/v1/orders", { params: { query: { cursor: cursor ?? undefined } } });
      setListing(
        data
          ? { status: "ready", orders: [...shown, ...data.items], nextCursor: data.next_cursor, loadingMore: false }
          : { status: "failed", message: describeError(error, response) },
      );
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
    <main className="pb-10">
      <TopBar title="Your orders" back={{ href: "/account", label: "Your account" }} />

      <div className="px-gutter pt-5">
        {!signedIn || listing.status === "loading" ? <ListSkeleton label="Loading…" /> : null}

        {signedIn && listing.status === "failed" ? (
          <div>
            <p role="alert" className="rounded-card bg-danger-soft p-4 text-sm text-danger">
              {listing.message}
            </p>
            <Button variant="secondary" className="mt-4" onClick={() => void load(null, [])}>
              Try again
            </Button>
          </div>
        ) : null}

        {signedIn && listing.status === "ready" ? (
          listing.orders.length === 0 ? (
            <div className="flex animate-rise flex-col items-center pt-11 text-center">
              <span className="flex size-20 items-center justify-center rounded-chip bg-primary-soft text-primary">
                <ReceiptIndianRupee className="size-9" aria-hidden="true" />
              </span>
              <p className="mt-6 text-sm text-text-secondary">You have not ordered anything yet.</p>
              <Button asChild className="mt-6">
                <Link href="/">Find fish shops</Link>
              </Button>
            </div>
          ) : (
            <>
              <ul className="grid gap-card-gap">
                {listing.orders.map((order, index) => (
                  <li key={order.id} className="animate-rise" style={stagger(index)}>
                    <CardLink href={`/orders/${order.id}`}>
                      <div className="flex items-start justify-between gap-3">
                        <div className="min-w-0">
                          <h2 className="font-heading text-text">{order.store.name}</h2>
                          <p className="tabular text-sm text-text-secondary">
                            {order.number} · {dateTime(order.created_at)}
                          </p>
                        </div>
                        <p className="tabular shrink-0 font-heading text-text">{rupees(order.total_paise)}</p>
                      </div>
                      <p className="mt-2 text-sm text-text-secondary">
                        {order.items.map((item) => item.names.en).join(", ")}
                      </p>
                      <div className="mt-3">
                        <OrderStatusBadge status={order.status} />
                      </div>
                    </CardLink>
                  </li>
                ))}
              </ul>
              {listing.nextCursor ? (
                <Button
                  variant="secondary"
                  fullWidth
                  className="mt-4"
                  disabled={listing.loadingMore}
                  onClick={() => void load(listing.nextCursor, listing.orders)}
                >
                  {listing.loadingMore ? "Loading…" : "Show older orders"}
                </Button>
              ) : null}
            </>
          )
        ) : null}
      </div>
    </main>
  );
}

export { OrderList };
