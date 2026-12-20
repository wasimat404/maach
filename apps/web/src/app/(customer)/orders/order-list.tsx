"use client";

import * as React from "react";
import Image from "next/image";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { ChevronLeft, ChevronRight, ReceiptIndianRupee, Search, Truck } from "lucide-react";
import type { Schemas } from "@maach/api-client";

import { ListSkeleton } from "@/components/list-skeleton";
import { OrderStatusChip } from "@/components/order-status";
import { Button } from "@/components/ui/button";
import { api, describeError, NETWORK_ERROR } from "@/lib/api";
import { calendarDay, rupees, weight } from "@/lib/format";
import { stagger } from "@/lib/motion";
import { useSession } from "@/lib/use-session";
import { cn } from "@/lib/utils";
import { photoFor } from "@/photos";

type Order = Schemas["Order"];
type Status = Schemas["OrderStatus"];

// The three views of the approved screen, and the statuses each one keeps.
// "Ongoing" is every status an order can still move on from.
const VIEWS: readonly { id: string; label: string; statuses?: Status[] }[] = [
  { id: "all", label: "All Orders" },
  {
    id: "ongoing",
    label: "Ongoing",
    statuses: ["created", "placed", "accepted", "preparing", "ready_for_pickup", "out_for_delivery"],
  },
  { id: "delivered", label: "Delivered", statuses: ["delivered"] },
];

// Long enough that typing "ilish" is one request, short enough to feel live.
const SEARCH_DELAY_MS = 300;

type Listing =
  | { status: "loading" }
  | { status: "failed"; message: string }
  | { status: "ready"; orders: Order[]; nextCursor: string | null; loadingMore: boolean };

/** "Fresh Rohu + Tiger Prawns", or "Rohu + 2 more" when there are many. */
function title(order: Order): string {
  const names = order.items.map((item) => item.names.en);
  return names.length <= 2 ? names.join(" + ") : `${names[0]} + ${names.length - 1} more`;
}

/** One line: its cut and weight. Several: "1 kg Rohu · 500 g Ilish". */
function contents(order: Order): string {
  const [only, ...rest] = order.items;
  if (only && rest.length === 0) {
    return `${only.cut_names.en} · ${weight(only.quantity_grams)}`;
  }
  return order.items
    .slice(0, 2)
    .map((item) => `${weight(item.quantity_grams)} ${item.names.en}`)
    .join(" · ");
}

/**
 * The customer's orders, laid out as the approved "My Orders": a search box,
 * three views, and a card per order with what was in it and where it stands.
 */
function OrderList() {
  const session = useSession();
  const router = useRouter();
  const pathname = usePathname();
  const [view, setView] = React.useState(VIEWS[0]!);
  const [typed, setTyped] = React.useState("");
  const [query, setQuery] = React.useState("");
  const [listing, setListing] = React.useState<Listing>({ status: "loading" });
  const latestRequest = React.useRef(0);

  React.useEffect(() => {
    if (session.status === "signed-out") {
      router.replace(`/login?next=${encodeURIComponent(pathname)}`);
    }
  }, [session.status, router, pathname]);

  React.useEffect(() => {
    const timer = window.setTimeout(() => setQuery(typed.trim()), SEARCH_DELAY_MS);
    return () => window.clearTimeout(timer);
  }, [typed]);

  const load = React.useCallback(
    async (cursor: string | null, shown: Order[]) => {
      // Only the latest request may write to state: a view or a search that
      // has since changed makes the earlier answer the wrong one.
      const request = ++latestRequest.current;
      setListing(cursor ? { status: "ready", orders: shown, nextCursor: cursor, loadingMore: true } : { status: "loading" });
      try {
        const { data, error, response } = await api.GET("/v1/orders", {
          params: { query: { q: query || undefined, status: view.statuses, cursor: cursor ?? undefined } },
        });
        if (request !== latestRequest.current) {
          return;
        }
        setListing(
          data
            ? { status: "ready", orders: [...shown, ...data.items], nextCursor: data.next_cursor, loadingMore: false }
            : { status: "failed", message: describeError(error, response) },
        );
      } catch {
        if (request === latestRequest.current) {
          setListing({ status: "failed", message: NETWORK_ERROR });
        }
      }
    },
    [query, view],
  );

  const signedIn = session.status === "signed-in";
  React.useEffect(() => {
    if (signedIn) {
      void load(null, []);
    }
  }, [signedIn, load]);

  const narrowed = view.statuses !== undefined || query !== "";

  return (
    <main className="min-h-dvh bg-bg pb-6">
      <header className="bg-surface px-gutter pb-5 pt-4">
        <div className="flex items-center gap-2">
          <Link
            href="/"
            aria-label="Home"
            data-ripple=""
            className="relative -ml-2.5 flex size-11 shrink-0 items-center justify-center rounded-chip text-text transition-transform duration-200 ease-soft active:scale-90 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          >
            <ChevronLeft className="size-6" aria-hidden="true" />
          </Link>
          <h1 className="text-2xl text-text">My Orders</h1>
        </div>
        <p className="mt-1 text-sm text-text-secondary">Your fresh catch, every step</p>
      </header>

      <div className="px-gutter pt-4">
        <label htmlFor="order-search" className="sr-only">
          Search your orders
        </label>
        <div className="relative">
          <Search
            className="pointer-events-none absolute left-4 top-1/2 size-5 -translate-y-1/2 text-text-secondary"
            aria-hidden="true"
          />
          <input
            id="order-search"
            type="search"
            value={typed}
            maxLength={60}
            onChange={(event) => setTyped(event.target.value)}
            placeholder="Search order ID or fish"
            className="h-[3.25rem] w-full rounded-field border border-border bg-surface pl-12 pr-4 text-base text-text transition-shadow duration-200 ease-soft placeholder:text-text-secondary focus-visible:border-primary focus-visible:outline-none focus-visible:ring-4 focus-visible:ring-ring/15"
          />
        </div>

        <div
          role="radiogroup"
          aria-label="Which orders"
          className="mt-4 grid grid-cols-3 rounded-field border border-border bg-surface p-1"
        >
          {VIEWS.map((option) => {
            const selected = option.id === view.id;
            return (
              <button
                key={option.id}
                type="button"
                role="radio"
                aria-checked={selected}
                data-ripple=""
                onClick={() => setView(option)}
                className={cn(
                  "relative h-10 rounded-card text-sm transition-[background-color,color] duration-200 ease-soft focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-1",
                  selected
                    ? "lit bg-primary font-heading text-primary-foreground [--ripple:var(--color-on-primary)]"
                    : "font-medium text-text-secondary",
                )}
              >
                {option.label}
              </button>
            );
          })}
        </div>

        <div className="mt-6 flex items-baseline justify-between gap-3">
          <h2 className="text-lg text-text">{narrowed ? "Orders" : "Recent orders"}</h2>
          {/* The API pages its answer and gives no total, so the count is shown once it is exact. */}
          {signedIn && listing.status === "ready" && !listing.nextCursor && listing.orders.length > 0 ? (
            <p className="tabular text-sm text-text-secondary" aria-live="polite">
              {listing.orders.length} {listing.orders.length === 1 ? "order" : "orders"}
            </p>
          ) : null}
        </div>

        <div className="mt-3">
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

          {signedIn && listing.status === "ready" && listing.orders.length === 0 ? (
            narrowed ? (
              <p className="text-sm text-text-secondary">
                {query ? `No order matches “${query}”.` : `No ${view.label.toLowerCase()} orders.`}
              </p>
            ) : (
              <div className="flex animate-rise flex-col items-center pt-8 text-center">
                <span className="flex size-20 items-center justify-center rounded-chip bg-primary-soft text-primary">
                  <ReceiptIndianRupee className="size-9" aria-hidden="true" />
                </span>
                <p className="mt-6 text-sm text-text-secondary">You have not ordered anything yet.</p>
                <Button asChild className="mt-6">
                  <Link href="/explore">Explore fish</Link>
                </Button>
              </div>
            )
          ) : null}

          {signedIn && listing.status === "ready" && listing.orders.length > 0 ? (
            <>
              <ul className="grid grid-cols-1 gap-3">
                {listing.orders.map((order, index) => (
                  <li key={order.id} className="animate-rise" style={stagger(index)}>
                    <OrderCard order={order} />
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
          ) : null}
        </div>
      </div>
    </main>
  );
}

function OrderCard({ order }: { order: Order }) {
  const first = order.items[0];
  const photo = first ? photoFor(first.fish) : null;
  const count = order.items.length;
  return (
    <article className="rounded-tile border border-border bg-card p-4 shadow-card">
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0">
          <h3 className="tabular text-sm font-heading text-text">#{order.number}</h3>
          <p className="tabular mt-1 text-xs text-text-secondary">{calendarDay(order.created_at)}</p>
        </div>
        <OrderStatusChip status={order.status} />
      </div>

      <div className="mt-3 flex items-center gap-3 border-t border-border pt-3">
        {photo ? (
          <Image
            src={photo.image}
            alt={photo.exact ? photo.alt : ""}
            placeholder="blur"
            sizes="76px"
            className="h-16 w-[4.75rem] shrink-0 rounded-card object-cover"
          />
        ) : null}
        <div className="min-w-0">
          <p className="truncate font-heading text-text">{title(order)}</p>
          <p className="mt-0.5 truncate text-xs text-text-secondary">
            {contents(order)} · {order.store.name}
          </p>
          <p className="tabular mt-1 text-sm font-medium text-text">
            {count} {count === 1 ? "item" : "items"} • {rupees(order.total_paise)}
          </p>
        </div>
      </div>

      <div className="mt-3 flex justify-end border-t border-border pt-3">
        {order.status === "out_for_delivery" ? (
          <Button asChild size="sm">
            <Link href={`/orders/${order.id}`}>
              <Truck aria-hidden="true" />
              Track order
            </Link>
          </Button>
        ) : (
          <Link
            href={`/orders/${order.id}`}
            data-ripple=""
            className="relative inline-flex h-10 items-center gap-6 rounded-card bg-primary-soft pl-5 pr-3 text-sm font-heading text-primary transition-transform duration-200 ease-soft active:scale-95 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          >
            View order
            <ChevronRight className="size-5" aria-hidden="true" />
          </Link>
        )}
      </div>
    </article>
  );
}

export { OrderList };
