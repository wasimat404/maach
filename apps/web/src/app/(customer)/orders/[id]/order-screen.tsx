"use client";

import * as React from "react";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { ArrowLeft, Check, Phone } from "lucide-react";
import type { Schemas } from "@maach/api-client";

import { InfoBanner } from "@/components/info-banner";
import { OrderReview } from "@/components/order-review";
import { statusLabel } from "@/components/order-status";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogTitle } from "@/components/ui/dialog";
import { api, describeError, NETWORK_ERROR } from "@/lib/api";
import { rupees, timeOfDay, weight } from "@/lib/format";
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

  return (
    <main className="px-gutter pb-10 pt-6">
      <Link href="/orders" className="inline-flex items-center gap-2 text-sm font-heading text-primary">
        <ArrowLeft className="size-4" aria-hidden="true" />
        Your orders
      </Link>

      {!signedIn || page.status === "loading" ? (
        <p className="mt-8 text-sm text-text-secondary" aria-live="polite">
          Loading your order…
        </p>
      ) : null}
      {signedIn && page.status === "missing" ? (
        <Card className="mt-8">
          <h1 className="text-xl text-text">We cannot find that order</h1>
          <p className="mt-2 text-sm text-text-secondary">It may belong to a different account.</p>
        </Card>
      ) : null}
      {signedIn && page.status === "failed" ? (
        <p role="alert" className="mt-8 rounded-card bg-danger-soft p-4 text-sm text-danger">
          {page.message}
        </p>
      ) : null}

      {signedIn && page.status === "ready" ? (
        <Tracked
          order={page.order}
          error={error}
          onCancel={() => setConfirming(true)}
          onReviewed={(order) => setPage({ status: "ready", order })}
        />
      ) : null}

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

  return (
    <>
      <header className="mt-6">
        <p className="text-sm text-text-secondary">Order {order.number}</p>
        <h1 className="mt-1 text-2xl text-text" aria-live="polite">
          {statusLabel(order.status)}
        </h1>
        <p className="mt-1 text-sm text-text-secondary">From {order.store.name}</p>
      </header>

      {fellThrough ? (
        <p role="status" className="mt-4 rounded-card bg-danger-soft p-4 text-sm text-danger">
          {endedBecause(order)}
        </p>
      ) : (
        <Card className="mt-6">
          <ol>
            {STEPS.map((step, i) => {
              const done = i <= reached;
              const at = reachedAt.get(step);
              return (
                <li key={step} className="flex gap-3 pb-4 last:pb-0" aria-current={i === reached ? "step" : undefined}>
                  <span
                    className={cn(
                      "mt-0.5 flex size-5 shrink-0 items-center justify-center rounded-chip border",
                      done ? "border-success bg-success text-surface" : "border-border bg-surface",
                    )}
                    aria-hidden="true"
                  >
                    {done ? <Check className="size-3" /> : null}
                  </span>
                  <span className="flex min-w-0 flex-1 items-baseline justify-between gap-3 text-sm">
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

      <Card className="mt-card-gap">
        <h2 className="font-heading text-text">What you ordered</h2>
        <ul className="mt-3 grid gap-2 text-sm">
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
        <dl className="mt-3 grid grid-cols-[1fr_auto] gap-y-1 border-t border-border pt-3 text-sm">
          <dt className="text-text-secondary">Delivery</dt>
          <dd className="text-right text-text">
            {order.delivery_fee_paise === 0 ? "Free" : rupees(order.delivery_fee_paise)}
          </dd>
          <dt className="font-heading text-text">Total</dt>
          <dd className="text-right font-heading text-text">{rupees(order.total_paise)}</dd>
        </dl>
        <p className="mt-3 text-sm text-text-secondary">
          {order.payment_status === "paid"
            ? "Paid in cash on delivery."
            : order.payment_status === "void"
              ? "Nothing to pay."
              : `Pay ${rupees(order.total_paise)} in cash when it arrives.`}
        </p>
      </Card>

      <Card className="mt-card-gap">
        <h2 className="font-heading text-text">Delivering to</h2>
        <p className="mt-2 text-sm text-text-secondary">
          {[order.address.label, order.address.line1, order.address.line2, order.address.city, order.address.pincode]
            .filter(Boolean)
            .join(", ")}
        </p>
        {order.customer_note ? <p className="mt-2 text-sm text-text-secondary">Your note: {order.customer_note}</p> : null}
        <a href={`tel:${order.store.phone}`} className="mt-4 inline-flex items-center gap-2 text-sm font-heading text-primary">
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
    </>
  );
}

export { OrderScreen };
