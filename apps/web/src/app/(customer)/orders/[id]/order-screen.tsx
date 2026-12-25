"use client";

import * as React from "react";
import { usePathname, useRouter } from "next/navigation";
import Link from "next/link";
import { Bike, Check, ChefHat, Clock, Package, Phone, ReceiptText, ThumbsUp, X, type LucideIcon } from "lucide-react";
import type { Schemas } from "@maach/api-client";

import { AfterCut } from "@/components/after-cut";
import { InfoBanner } from "@/components/info-banner";
import { ListSkeleton } from "@/components/list-skeleton";
import { OrderAgain } from "@/components/order-again";
import { OrderPlaced } from "@/components/order-placed";
import { OrderIssue } from "@/components/order-issue";
import { OrderReview } from "@/components/order-review";
import { statusTone } from "@/components/order-status";
import { UsualDelivery } from "@/components/shop-status";
import { TopBar } from "@/components/top-bar";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogTitle } from "@/components/ui/dialog";
import { api, describeError } from "@/lib/api";
import { rupees } from "@/lib/format";
import { useFormat, useNames, useT } from "@/lib/i18n/provider";
import { takeJustPlaced } from "@/lib/just-placed";
import { followOrder, isFinal, type OrderEvent } from "@/lib/order-stream";
import { useSession } from "@/lib/use-session";
import { cn } from "@/lib/utils";
import type { Messages } from "@/messages";

type Order = Schemas["Order"];
type Status = Schemas["OrderStatus"];

type Page =
  | { status: "loading" }
  | { status: "missing" }
  | { status: "failed"; message: string }
  | { status: "ready"; order: Order };

// The road an order travels when nothing goes wrong. What each step is called
// is in the dictionary under the same name (`orders.screen.steps`).
/**
 * The statuses an order has a receipt in: from the shop taking it on. Before
 * that nothing has been agreed, and an order that was declined or cancelled
 * came to nothing.
 */
const RECEIPTED: ReadonlySet<Status> = new Set<Status>([
  "accepted",
  "preparing",
  "ready_for_pickup",
  "out_for_delivery",
  "delivered",
]);

const STEPS = [
  "placed",
  "accepted",
  "preparing",
  "ready_for_pickup",
  "out_for_delivery",
  "delivered",
] as const satisfies readonly Status[];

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
  // Delivery does not settle a cash order: it is paid when the shop records
  // what it was handed, which is not a step of this history.
  if (order.payment_method === "cod" && (event.to_status === "declined" || event.to_status === "cancelled")) {
    next.payment_status = "void";
  }
  return next;
}

/** Why an order fell through, in words for the customer. */
function endedBecause(order: Order, t: Messages["orders"]["screen"]["ended"]): string {
  if (order.status === "declined") {
    if (order.decline_reason === "vendor_timeout") {
      return t.timedOut;
    }
    return order.decline_reason == null ? t.declinedNoReason : t.declined(order.decline_reason);
  }
  const last = order.events?.at(-1);
  return last?.actor_role === "customer" ? t.cancelledByYou : t.cancelledBySupport;
}

function OrderScreen({ id }: { id: string }) {
  const session = useSession();
  const router = useRouter();
  const pathname = usePathname();
  const words = useT();
  const t = words.orders.screen;
  const errors = words.errors;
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
          setPage(response.status === 404 ? { status: "missing" } : { status: "failed", message: describeError(failure, response, errors) });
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
          setPage({ status: "failed", message: errors.network });
        }
      }
    })();
    return () => {
      cancelled = true;
      stop?.();
    };
  }, [id, signedIn, errors]);

  const cancel = async () => {
    setCancelling(true);
    setError(null);
    try {
      const { data, error: failure, response } = await api.POST("/v1/orders/{id}/cancel", { params: { path: { id } } });
      if (data) {
        setPage({ status: "ready", order: data });
      } else {
        setError(describeError(failure, response, errors));
      }
    } catch {
      setError(errors.network);
    } finally {
      setCancelling(false);
      setConfirming(false);
    }
  };

  const order = page.status === "ready" ? page.order : null;

  return (
    <main className="pb-10">
      <TopBar
        title={order ? t.title(order.number) : t.titleLoading}
        subtitle={order ? t.from(order.store.name) : undefined}
        back={{ href: "/orders", label: words.orders.title }}
      />

      <div className="px-gutter pt-5">
        {!signedIn || page.status === "loading" ? <ListSkeleton label={t.loading} rows={2} /> : null}
        {signedIn && page.status === "missing" ? (
          <Card elevation="raised" className="animate-rise">
            <h2 className="text-xl text-text">{t.missing.title}</h2>
            <p className="mt-2 text-sm text-text-secondary">{t.missing.line}</p>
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
          <DialogTitle>{t.confirm.title}</DialogTitle>
          <DialogDescription>{t.confirm.line}</DialogDescription>
          <DialogFooter>
            <Button variant="secondary" onClick={() => setConfirming(false)} disabled={cancelling}>
              {t.confirm.keep}
            </Button>
            <Button variant="destructive" onClick={() => void cancel()} disabled={cancelling}>
              {cancelling ? t.cancelling : t.cancel}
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
  const words = useT();
  const t = words.orders.screen;
  const f = useFormat();
  const named = useNames();
  const fellThrough = order.status === "declined" || order.status === "cancelled";
  const reached = (STEPS as readonly Status[]).indexOf(order.status);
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
          {words.orders.status[order.status].label}
        </h2>
        {/* While it is on its way: how long this shop's deliveries usually take, from order to door. */}
        {moving ? <UsualDelivery shop={order.store} full className="mt-2 text-left" /> : null}
      </div>

      {fellThrough ? (
        <p role="status" className="mt-4 rounded-card bg-danger-soft p-4 text-sm text-danger">
          {endedBecause(order, t.ended)}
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
                    <span className={done ? "font-heading text-text" : "text-text-muted"}>{t.steps[step]}</span>
                    {at ? <span className="shrink-0 text-text-secondary">{f.timeOfDay(at)}</span> : null}
                  </span>
                </li>
              );
            })}
          </ol>
          {order.status === "placed" ? (
            <InfoBanner className="mt-4">{t.waiting(order.store.name)}</InfoBanner>
          ) : null}
        </Card>
      )}

      {order.status === "delivered" ? <OrderReview order={order} onReviewed={onReviewed} /> : null}

      <Card elevation="raised" className="mt-card-gap">
        <h3 className="font-heading text-text">{t.ordered}</h3>
        <ul className="tabular mt-3 grid gap-2 text-sm">
          {order.items.map((item) => (
            <li key={`${item.vendor_item_id}:${item.cut_code}`}>
              <div className="flex justify-between gap-3">
                <span className="text-text">
                  {named(item.names).name}, {f.weight(item.quantity_grams)}
                  <span className="text-text-secondary"> · {named(item.cut_names).name}</span>
                </span>
                <span className="shrink-0 text-text">{rupees(item.line_total_paise)}</span>
              </div>
              {/* As the customer was told when they ordered. */}
              <AfterCut
                grams={item.quantity_grams}
                afterCutPercent={item.after_cut_percent}
                piecesPerKg={item.pieces_per_kg}
                className="mt-0.5"
              />
            </li>
          ))}
        </ul>
        <dl className="tabular mt-3 grid grid-cols-[1fr_auto] items-baseline gap-y-1 border-t border-border pt-3 text-sm">
          <dt className="text-text-secondary">{t.delivery}</dt>
          <dd className="text-right text-text">
            {order.delivery_fee_paise === 0 ? t.free : rupees(order.delivery_fee_paise)}
          </dd>
          <dt className="text-base font-heading text-text">{t.total}</dt>
          <dd className="text-right text-xl font-heading text-text">{rupees(order.total_paise)}</dd>
        </dl>
        <p className="mt-3 text-sm text-text-secondary">
          {order.payment_status === "void"
            ? t.payment.void
            : order.cash
              ? order.cash.collected_paise === order.cash.due_paise
                ? t.payment.recorded(rupees(order.cash.collected_paise))
                : t.payment.short(rupees(order.cash.collected_paise), rupees(order.cash.due_paise))
              : order.status === "delivered"
                ? t.payment.awaiting
                : t.payment.due(rupees(order.total_paise))}
        </p>
        {/* An order that came to nothing has nothing to give a receipt for. */}
        {RECEIPTED.has(order.status) ? (
          <Link
            href={`/orders/${order.id}/receipt`}
            className="mt-3 inline-flex items-center gap-2 rounded-button text-sm font-heading text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          >
            <ReceiptText className="size-4" aria-hidden="true" />
            {words.receipt.link}
          </Link>
        ) : null}
      </Card>

      <Card elevation="raised" className="mt-card-gap">
        <h3 className="font-heading text-text">{t.deliveringTo}</h3>
        <p className="mt-2 text-sm text-text-secondary">
          {[order.address.label, order.address.line1, order.address.line2, order.address.city, order.address.pincode]
            .filter(Boolean)
            .join(", ")}
        </p>
        {order.customer_note ? <p className="mt-2 text-sm text-text-secondary">{t.yourNote(order.customer_note)}</p> : null}
        <a
          href={`tel:${order.store.phone}`}
          className="mt-4 inline-flex items-center gap-2 rounded-button text-sm font-heading text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        >
          <Phone className="size-4" aria-hidden="true" />
          {t.call(order.store.name)}
        </a>
      </Card>

      {/* The report of a problem and its answer, or the way to make one. */}
      <OrderIssue order={order} onReported={onReviewed} />

      {error ? (
        <p role="alert" className="mt-4 rounded-card bg-danger-soft p-4 text-sm text-danger">
          {error}
        </p>
      ) : null}
      {mayCancel ? (
        <>
          <Button variant="secondary" fullWidth className="mt-6" onClick={onCancel}>
            {t.cancel}
          </Button>
          <p className="mt-2 text-center text-xs text-text-secondary">{t.cancelUntil}</p>
        </>
      ) : null}
      {/* Past the point of cancelling and not yet delivered: say so, and say what can be done. */}
      {!mayCancel && moving ? (
        <p className="mt-6 text-center text-xs text-text-secondary">{t.cancelTooLate(order.store.name)}</p>
      ) : null}
      {/* A finished order can be had again; one still on its way cannot be doubled by a slip of the thumb. */}
      {isFinal(order.status) ? <OrderAgain order={order} /> : null}
    </>
  );
}

export { OrderScreen };
