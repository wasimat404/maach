"use client";

import * as React from "react";
import { usePathname, useRouter } from "next/navigation";
import { Bike, Check, ChefHat, Clock, Package, Phone, ThumbsUp, X, type LucideIcon } from "lucide-react";
import type { Schemas } from "@maach/api-client";

import { InfoBanner } from "@/components/info-banner";
import { ListSkeleton } from "@/components/list-skeleton";
import { OrderAgain } from "@/components/order-again";
import { OrderPlaced } from "@/components/order-placed";
import { OrderReview } from "@/components/order-review";
import { statusLabel, statusTone } from "@/components/order-status";
import { TopBar } from "@/components/top-bar";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogTitle } from "@/components/ui/dialog";
import { api, describeError, NETWORK_ERROR } from "@/lib/api";
import { rupees, timeOfDay, weight } from "@/lib/format";
import { takeJustPlaced } from "@/lib/just-placed";
import { followOrder, isFinal, type OrderEvent } from "@/lib/order-stream";
import { useSession } from "@/lib/use-session";
import { cn } from "@/lib/utils";

type Order = Schemas["Order"];
type Status = Schemas["OrderStatus"];

type Page =
  | { status: "loading" }
  | { status: "missing" }
  | { status: "failed"; message: string }
  | { status: "ready"; order: Order };

// The road an order travels when nothing goes wrong.
const STEPS: readonly Status[] = ["placed", "accepted", "preparing", "ready_for_pickup", "out_for_delivery", "delivered"];

// The status hero takes the colour of the order's chip (see STATUS in
// components/order-status.tsx).
const HERO_TONE = {
  success: "bg-success-soft text-success",
  info: "bg-primary-soft text-primary",
  warning: "bg-warning-soft text-warning",
  danger: "bg-danger-soft text-danger",
  neutral: "bg-bg text-text-secondary",
} as const;

// The picture for each step, shown large above the timeline.
const STEP_ICON: Partial<Record<Status, LucideIcon>> = {
  placed: Clock,
  accepted: ThumbsUp,
  preparing: ChefHat,
  ready_for_pickup: Package,
  out_for_delivery: Bike,
  delivered: Check,
};

const STEP_TEXT: Record<string, string> = {
  placed: "Order placed",
  accepted: "The shop accepted it",
  preparing: "Your fish is being prepared",
  ready_for_pickup: "Packed and ready",
  out_for_delivery: "On its way to you",
  delivered: "Delivered",
};

/**
 * Applies one step of history to the order on screen. Only what a step
 * changes is touched; the rest of the order was fixed when it was placed.
 */
function applyEvent(order: Order, event: OrderEvent): Order {
  const events = order.events ?? [];
  if (events.some((e) => e.id === event.id)) {
    return order;
  }
  const next: Order = { ...order, status: event.to_status, events: [...events, event] };
  if (event.to_status === "declined") {
    next.decline_reason = event.note;
  }
  if (order.payment_method === "cod") {
    if (event.to_status === "delivered") {
      next.payment_status = "paid";
    } else if (event.to_status === "declined" || event.to_status === "cancelled") {
      next.payment_status = "void";
    }
  }
  return next;
}

/** Why an order fell through, in words for the customer. */
function endedBecause(order: Order): string {
  if (order.status === "declined") {
    return order.decline_reason === "vendor_timeout"
      ? "The shop did not respond in time, so the order was closed. You have not been charged."
      : `The shop could not take this order: ${order.decline_reason ?? "no reason given"}. You have not been charged.`;
  }
  const last = order.events?.at(-1);
  return last?.actor_role === "customer"
    ? "You cancelled this order. You have not been charged."
    : "This order was cancelled by MAACH support. You have not been charged.";
}

function OrderScreen({ id }: { id: string }) {
  const session = useSession();
  const router = useRouter();
  const pathname = usePathname();
  const [page, setPage] = React.useState<Page>({ status: "loading" });
  const [confirming, setConfirming] = React.useState(false);
  const [cancelling, setCancelling] = React.useState(false);
  const [error, setError] = React.useState<string | null>(null);

  // Arriving here straight from placing the order is celebrated, once, unless
  // the person has asked their device for less motion. Decided before the
  // first paint, so the loading bars are never seen under it.
  const [celebrating, setCelebrating] = React.useState(false);
  React.useLayoutEffect(() => {
    if (takeJustPlaced(id) && !window.matchMedia("(prefers-reduced-motion: reduce)").matches) {
      setCelebrating(true);
    }
  }, [id]);
  const endCelebration = React.useCallback(() => setCelebrating(false), []);

  React.useEffect(() => {
    if (session.status === "signed-out") {
      router.replace(`/login?next=${encodeURIComponent(pathname)}`);
    }
  }, [session.status, router, pathname]);

  const signedIn = session.status === "signed-in";
  React.useEffect(() => {
    if (!signedIn) {
      return;
    }
    let stop: (() => void) | undefined;
    let cancelled = false;
    void (async () => {
      try {
        const { data, error: failure, response } = await api.GET("/v1/orders/{id}", { params: { path: { id } } });
        if (cancelled) {
          return;
        }
        if (!data) {
          setPage(response.status === 404 ? { status: "missing" } : { status: "failed", message: describeError(failure, response) });
          return;
        }
        setPage({ status: "ready", order: data });
        if (!isFinal(data.status)) {
          // Everything up to the last event is already on screen; ask for
          // what follows.
          const seen = data.events?.at(-1)?.id ?? 0;
          stop = followOrder(id, seen, (event) =>
            setPage((current) => (current.status === "ready" ? { status: "ready", order: applyEvent(current.order, event) } : current)),
          );
        }
      } catch {
        if (!cancelled) {
          setPage({ status: "failed", message: NETWORK_ERROR });
        }
      }
    })();
    return () => {
      cancelled = true;
      stop?.();
    };
  }, [id, signedIn]);

  const cancel = async () => {
    setCancelling(true);
    setError(null);
    try {
      const { data, error: failure, response } = await api.POST("/v1/orders/{id}/cancel", { params: { path: { id } } });
      if (data) {
        setPage({ status: "ready", order: data });
      } else {
        setError(describeError(failure, response));
      }
    } catch {
      setError(NETWORK_ERROR);
    } finally {
      setCancelling(false);
      setConfirming(false);
    }
  };

  const order = page.status === "ready" ? page.order : null;

  return (
    <main className="pb-10">
      <TopBar
        title={order ? `Order ${order.number}` : "Your order"}
        subtitle={order ? `From ${order.store.name}` : undefined}
        back={{ href: "/orders", label: "My Orders" }}
      />

      <div className="px-gutter pt-5">
        {!signedIn || page.status === "loading" ? <ListSkeleton label="Loading your order…" rows={2} /> : null}
        {signedIn && page.status === "missing" ? (
          <Card elevation="raised" className="animate-rise">
            <h2 className="text-xl text-text">We cannot find that order</h2>
            <p className="mt-2 text-sm text-text-secondary">It may belong to a different account.</p>
          </Card>
        ) : null}
        {signedIn && page.status === "failed" ? (
          <p role="alert" className="rounded-card bg-danger-soft p-4 text-sm text-danger">
            {page.message}
          </p>
        ) : null}

        {signedIn && order ? (
          <Tracked
            order={order}
            error={error}
            onCancel={() => setConfirming(true)}
            onReviewed={(reviewed) => setPage({ status: "ready", order: reviewed })}
          />
        ) : null}
      </div>

      {celebrating ? <OrderPlaced shop={order?.store.name} onDone={endCelebration} /> : null}

      <Dialog open={confirming} onOpenChange={setConfirming}>
        <DialogContent>
          <DialogTitle>Cancel this order?</DialogTitle>
          <DialogDescription>The shop will be told, and the fish goes back on sale.</DialogDescription>
          <DialogFooter>
            <Button variant="secondary" onClick={() => setConfirming(false)} disabled={cancelling}>
              Keep it
            </Button>
            <Button variant="destructive" onClick={() => void cancel()} disabled={cancelling}>
              {cancelling ? "Cancelling…" : "Cancel order"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </main>
  );
}

interface TrackedProps {
  order: Order;
  error: string | null;
  onCancel: () => void;
  onReviewed: (order: Order) => void;
}

function Tracked({ order, error, onCancel, onReviewed }: TrackedProps) {
  const fellThrough = order.status === "declined" || order.status === "cancelled";
  const reached = STEPS.indexOf(order.status);
  // When each step was reached, from the order's history.
  const reachedAt = new Map((order.events ?? []).map((e) => [e.to_status, e.created_at]));
  const mayCancel = order.status === "placed" || order.status === "accepted";

  const Icon = fellThrough ? X : (STEP_ICON[order.status] ?? Clock);
  const moving = !isFinal(order.status);

  return (
    <>
      {/* The status hero of the component inventory: a large icon in a circle,
          with rings going out from it for as long as the order can still move. */}
      <div className="flex animate-rise flex-col items-center pb-2 pt-3 text-center">
        <span
          className={cn(
            "relative flex size-20 items-center justify-center rounded-chip",
            HERO_TONE[statusTone(order.status)],
            moving && "pulse [--pulse-reach:1.45]",
          )}
        >
          <Icon key={order.status} className="size-9 animate-pop" aria-hidden="true" />
        </span>
        <h2 className="mt-5 text-2xl text-text" aria-live="polite">
          {statusLabel(order.status)}
        </h2>
      </div>

      {fellThrough ? (
        <p role="status" className="mt-4 rounded-card bg-danger-soft p-4 text-sm text-danger">
          {endedBecause(order)}
        </p>
      ) : (
        <Card elevation="raised" className="mt-4">
          <ol>
            {STEPS.map((step, i) => {
              const done = i <= reached;
              const at = reachedAt.get(step);
              return (
                <li
                  key={step}
                  className="relative flex gap-3 pb-5 last:pb-0"
                  aria-current={i === reached ? "step" : undefined}
                >
                  {/* The line down to the next step, green once that step is reached too. */}
                  {i < STEPS.length - 1 ? (
                    <span
                      className={cn(
                        "absolute bottom-0 left-[11px] top-6 w-0.5 rounded-chip transition-colors duration-500",
                        i < reached ? "bg-success" : "bg-border",
                      )}
                      aria-hidden="true"
                    />
                  ) : null}
                  <span
                    className={cn(
                      "relative flex size-6 shrink-0 items-center justify-center rounded-chip border transition-colors duration-500",
                      done ? "border-success bg-success text-on-primary" : "border-border bg-surface",
                    )}
                    aria-hidden="true"
                  >
                    {done ? <Check className="size-3.5 animate-pop" /> : null}
                  </span>
                  <span className="tabular flex min-w-0 flex-1 items-baseline justify-between gap-3 pt-0.5 text-sm">
                    <span className={done ? "font-heading text-text" : "text-text-muted"}>{STEP_TEXT[step]}</span>
                    {at ? <span className="shrink-0 text-text-secondary">{timeOfDay(at)}</span> : null}
                  </span>
                </li>
              );
            })}
          </ol>
          {order.status === "placed" ? (
            <InfoBanner className="mt-4">
              Waiting for {order.store.name} to accept. Shops have ten minutes to answer.
            </InfoBanner>
          ) : null}
        </Card>
      )}

      {order.status === "delivered" ? <OrderReview order={order} onReviewed={onReviewed} /> : null}

      <Card elevation="raised" className="mt-card-gap">
        <h3 className="font-heading text-text">What you ordered</h3>
        <ul className="tabular mt-3 grid gap-2 text-sm">
          {order.items.map((item) => (
            <li key={`${item.vendor_item_id}:${item.cut_code}`} className="flex justify-between gap-3">
              <span className="text-text">
                {item.names.en}, {weight(item.quantity_grams)}
                <span className="text-text-secondary"> · {item.cut_names.en}</span>
              </span>
              <span className="shrink-0 text-text">{rupees(item.line_total_paise)}</span>
            </li>
          ))}
        </ul>
        <dl className="tabular mt-3 grid grid-cols-[1fr_auto] items-baseline gap-y-1 border-t border-border pt-3 text-sm">
          <dt className="text-text-secondary">Delivery</dt>
          <dd className="text-right text-text">
            {order.delivery_fee_paise === 0 ? "Free" : rupees(order.delivery_fee_paise)}
          </dd>
          <dt className="text-base font-heading text-text">Total</dt>
          <dd className="text-right text-xl font-heading text-text">{rupees(order.total_paise)}</dd>
        </dl>
        <p className="mt-3 text-sm text-text-secondary">
          {order.payment_status === "paid"
            ? "Paid in cash on delivery."
            : order.payment_status === "void"
              ? "Nothing to pay."
              : `Pay ${rupees(order.total_paise)} in cash when it arrives.`}
        </p>
      </Card>

      <Card elevation="raised" className="mt-card-gap">
        <h3 className="font-heading text-text">Delivering to</h3>
        <p className="mt-2 text-sm text-text-secondary">
          {[order.address.label, order.address.line1, order.address.line2, order.address.city, order.address.pincode]
            .filter(Boolean)
            .join(", ")}
        </p>
        {order.customer_note ? <p className="mt-2 text-sm text-text-secondary">Your note: {order.customer_note}</p> : null}
        <a
          href={`tel:${order.store.phone}`}
          className="mt-4 inline-flex items-center gap-2 rounded-button text-sm font-heading text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        >
          <Phone className="size-4" aria-hidden="true" />
          Call {order.store.name}
        </a>
      </Card>

      {error ? (
        <p role="alert" className="mt-4 rounded-card bg-danger-soft p-4 text-sm text-danger">
          {error}
        </p>
      ) : null}
      {mayCancel ? (
        <Button variant="secondary" fullWidth className="mt-6" onClick={onCancel}>
          Cancel order
        </Button>
      ) : null}
      {/* A finished order can be had again; one still on its way cannot be doubled by a slip of the thumb. */}
      {isFinal(order.status) ? <OrderAgain order={order} /> : null}
    </>
  );
}

export { OrderScreen };
