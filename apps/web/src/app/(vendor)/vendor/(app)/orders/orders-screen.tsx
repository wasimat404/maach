"use client";

import * as React from "react";
import Link from "next/link";
import { Clock } from "lucide-react";
import type { Schemas } from "@maach/api-client";

import { ListSkeleton } from "@/components/list-skeleton";
import { StoreDecline } from "@/components/store-decline";
import { StoreOrderStatus } from "@/components/store-order-status";
import { Button } from "@/components/ui/button";
import { api, describeError } from "@/lib/api";
import { rupees } from "@/lib/format";
import { useFormat, useNames, useT } from "@/lib/i18n/provider";
import { stagger } from "@/lib/motion";
import { takeStep, type Outcome } from "@/lib/store-order-actions";
import { minutesToAnswer, nextStep, pileQuery, type Pile } from "@/lib/store-orders";
import { cn } from "@/lib/utils";

type Order = Schemas["Order"];

type Loaded =
  | { status: "loading" }
  | { status: "failed"; message: string }
  | { status: "ready"; orders: Order[]; nextCursor: string | null; loadingMore: boolean };

const ORDER_OF_PILES: readonly Pile[] = ["new", "in-hand", "cash", "done"];

/** How often the lists are asked for again while the screen is in front of someone. */
const REFRESH_MS = 15_000;

/**
 * The shop's orders in three piles: new ones waiting for an answer, the ones
 * in hand, and the ones that are over. Each card carries the one button that
 * moves its order on, so that an ordinary order never needs opening.
 *
 * The piles are asked for again every quarter of a minute while the screen is
 * showing, and at once when the phone comes back to it: a new order has ten
 * minutes, and must not sit unseen behind a screen that was loaded an hour ago.
 */
function StoreOrdersScreen({ start = "new" }: { start?: Pile }) {
  const words = useT();
  const t = words.store.orders;
  const errors = words.errors;
  const [pile, setPile] = React.useState<Pile>(start);
  const [loaded, setLoaded] = React.useState<Loaded>({ status: "loading" });
  // How many orders are waiting for an answer, whichever pile is on screen.
  const [waiting, setWaiting] = React.useState<number | null>(null);
  const [now, setNow] = React.useState(() => Date.now());
  const [busy, setBusy] = React.useState<string | null>(null);
  const [error, setError] = React.useState<string | null>(null);
  const [declining, setDeclining] = React.useState<Order | null>(null);
  const latest = React.useRef(0);

  const load = React.useCallback(
    async (which: Pile, quietly: boolean) => {
      const request = ++latest.current;
      if (!quietly) {
        setLoaded({ status: "loading" });
      }
      try {
        const { data, error: failure, response } = await api.GET("/v1/vendor/orders", {
          params: { query: { ...pileQuery(which), limit: 30 } },
        });
        if (request !== latest.current) {
          return;
        }
        if (data) {
          // Oldest first among new orders: the one with least time left leads.
          const orders = which === "new" ? [...data.items].reverse() : data.items;
          setLoaded({ status: "ready", orders, nextCursor: data.next_cursor, loadingMore: false });
          if (which === "new") {
            setWaiting(data.items.length);
          }
        } else if (!quietly) {
          setLoaded({ status: "failed", message: describeError(failure, response, errors) });
        }
      } catch {
        // A refresh that fails leaves what is on screen; the next one is fifteen seconds off.
        if (request === latest.current && !quietly) {
          setLoaded({ status: "failed", message: errors.network });
        }
      }
      setNow(Date.now());
    },
    [errors],
  );

  /** The count on the "New" chip, when another pile is on screen. */
  const countWaiting = React.useCallback(async () => {
    try {
      const { data } = await api.GET("/v1/vendor/orders", { params: { query: { ...pileQuery("new"), limit: 30 } } });
      if (data) {
        setWaiting(data.items.length);
      }
    } catch {
      // The chip keeps its last count.
    }
  }, []);

  React.useEffect(() => {
    void load(pile, false);
  }, [pile, load]);

  React.useEffect(() => {
    const refresh = () => {
      if (document.visibilityState !== "visible") {
        return;
      }
      void load(pile, true);
      if (pile !== "new") {
        void countWaiting();
      }
    };
    const timer = window.setInterval(refresh, REFRESH_MS);
    document.addEventListener("visibilitychange", refresh);
    window.addEventListener("online", refresh);
    return () => {
      window.clearInterval(timer);
      document.removeEventListener("visibilitychange", refresh);
      window.removeEventListener("online", refresh);
    };
  }, [pile, load, countWaiting]);

  /** Takes what came of an action: the order moved on, or it had already moved and the pile is stale. */
  const settle = (outcome: Outcome) => {
    if ("order" in outcome) {
      setError(null);
    } else {
      setError(outcome.moved ? t.moved : outcome.refused);
    }
    // Either way the pile on screen is no longer right.
    void load(pile, true);
  };

  const advance = async (order: Order) => {
    const step = nextStep(order.status);
    if (!step) {
      return;
    }
    setBusy(order.id);
    settle(await takeStep(order.id, step, errors));
    setBusy(null);
  };

  const more = async () => {
    if (loaded.status !== "ready" || !loaded.nextCursor) {
      return;
    }
    setLoaded({ ...loaded, loadingMore: true });
    try {
      const { data } = await api.GET("/v1/vendor/orders", { params: { query: { ...pileQuery(pile), limit: 30, cursor: loaded.nextCursor } } });
      setLoaded(data ? { status: "ready", orders: [...loaded.orders, ...data.items], nextCursor: data.next_cursor, loadingMore: false } : { ...loaded, loadingMore: false });
    } catch {
      setLoaded({ ...loaded, loadingMore: false });
    }
  };

  return (
    <main className="px-gutter pb-6 pt-8">
      <h1 className="text-[1.75rem] leading-tight text-text">{t.title}</h1>

      <div role="radiogroup" aria-label={t.piles.label} className="mt-5 grid grid-cols-4 rounded-field border border-border bg-surface p-1">
        {ORDER_OF_PILES.map((option) => {
          const selected = option === pile;
          return (
            <button
              key={option}
              type="button"
              role="radio"
              aria-checked={selected}
              data-ripple=""
              onClick={() => setPile(option)}
              className={cn(
                "tabular relative h-10 rounded-card text-sm transition-[background-color,color] duration-200 ease-soft focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
                selected ? "lit bg-primary font-heading text-primary-foreground [--ripple:var(--color-on-primary)]" : "font-medium text-text-secondary",
              )}
            >
              {option === "new" && waiting ? t.counted(t.piles.new, waiting) : t.piles[option]}
            </button>
          );
        })}
      </div>

      {error ? (
        <p role="alert" className="mt-4 rounded-card bg-danger-soft p-4 text-sm text-danger">
          {error}
        </p>
      ) : null}

      <div className="mt-5" aria-live="polite">
        {loaded.status === "loading" ? <ListSkeleton label={words.chrome.loading} /> : null}
        {loaded.status === "failed" ? (
          <div>
            <p role="alert" className="rounded-card bg-danger-soft p-4 text-sm text-danger">
              {t.failed} {loaded.message}
            </p>
            <Button variant="secondary" className="mt-4" onClick={() => void load(pile, false)}>
              {words.chrome.tryAgain}
            </Button>
          </div>
        ) : null}
        {loaded.status === "ready" && loaded.orders.length === 0 ? (
          <p className="rounded-card border border-dashed border-border p-6 text-center text-sm text-text-secondary">{t.empty[pile]}</p>
        ) : null}
        {loaded.status === "ready" ? (
          <ul className="grid gap-card-gap">
            {loaded.orders.map((order, index) => (
              <li key={order.id} className="animate-rise" style={stagger(index)}>
                <OrderCard order={order} now={now} busy={busy === order.id} onAdvance={() => void advance(order)} onDecline={() => setDeclining(order)} />
              </li>
            ))}
          </ul>
        ) : null}
        {loaded.status === "ready" && loaded.nextCursor ? (
          <Button variant="secondary" fullWidth className="mt-4" disabled={loaded.loadingMore} onClick={() => void more()}>
            {loaded.loadingMore ? words.chrome.loading : t.more}
          </Button>
        ) : null}
      </div>

      <StoreDecline
        order={declining}
        onClose={() => setDeclining(null)}
        onDone={(outcome) => {
          setDeclining(null);
          settle(outcome);
        }}
      />
    </main>
  );
}

interface OrderCardProps {
  order: Order;
  now: number;
  busy: boolean;
  onAdvance: () => void;
  onDecline: () => void;
}

function OrderCard({ order, now, busy, onAdvance, onDecline }: OrderCardProps) {
  const t = useT().store.orders;
  const f = useFormat();
  const named = useNames();
  const step = nextStep(order.status);
  const isNew = order.status === "placed";

  return (
    <article className="rounded-tile border border-border bg-card p-4 shadow-card">
      <Link href={`/vendor/orders/${order.id}`} className="block rounded-card focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring">
        <div className="flex items-start justify-between gap-3">
          <div className="min-w-0">
            <h2 className="tabular font-heading text-text">{order.number}</h2>
            <p className="tabular mt-0.5 text-sm text-text-secondary">{f.dateTime(order.placed_at ?? order.created_at)}</p>
          </div>
          <StoreOrderStatus status={order.status} />
        </div>
        <ul className="mt-3 grid gap-1 text-sm text-text">
          {order.items.map((item) => (
            <li key={`${item.vendor_item_id}:${item.cut_code}`}>
              {named(item.names).name}, <span className="tabular">{f.weight(item.quantity_grams)}</span>
              <span className="text-text-secondary"> · {named(item.cut_names).name}</span>
            </li>
          ))}
        </ul>
        <p className="tabular mt-3 text-sm text-text-secondary">
          <span className="font-heading text-text">{t.cash(rupees(order.total_paise))}</span> · {order.address.line1}, {order.address.pincode}
        </p>
      </Link>

      {isNew && order.placed_at ? (
        <p className="tabular mt-3 flex items-center gap-2 rounded-card bg-warning-soft px-3 py-2 text-sm font-heading text-warning">
          <Clock className="size-4 shrink-0" aria-hidden="true" />
          {t.answerIn(minutesToAnswer(order.placed_at, now))}
        </p>
      ) : null}

      {order.status === "delivered" && order.payment_status === "cod_due" ? (
        <Link
          href={`/vendor/orders/${order.id}#cash`}
          className="tabular mt-3 flex min-h-11 items-center justify-between gap-2 rounded-card bg-warning-soft px-3 py-2 text-sm font-heading text-warning focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        >
          {t.cashDue}
          <span className="underline underline-offset-2">{t.cashDesk.record}</span>
        </Link>
      ) : null}

      {step ? (
        <div className="mt-3 flex gap-2">
          {isNew ? (
            <Button variant="secondary" size="sm" className="flex-1" disabled={busy} onClick={onDecline}>
              {t.decline}
            </Button>
          ) : null}
          <Button size="sm" className="flex-[2]" disabled={busy} onClick={onAdvance}>
            {t.steps[step]}
          </Button>
        </div>
      ) : null}
    </article>
  );
}

export { StoreOrdersScreen };
