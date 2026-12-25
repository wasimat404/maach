"use client";

import * as React from "react";
import { MapPin, Phone } from "lucide-react";
import type { Schemas } from "@maach/api-client";

import { AfterCut } from "@/components/after-cut";
import { CashDesk } from "@/components/cash-desk";
import { ListSkeleton } from "@/components/list-skeleton";
import { PhotoStrip } from "@/components/review-photos";
import { StoreDecline } from "@/components/store-decline";
import { StoreOrderStatus } from "@/components/store-order-status";
import { TopBar } from "@/components/top-bar";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { api, describeError } from "@/lib/api";
import { rupees } from "@/lib/format";
import { useFormat, useNames, useT } from "@/lib/i18n/provider";
import { isFinal } from "@/lib/order-stream";
import { takeStep, type Outcome } from "@/lib/store-order-actions";
import { minutesToAnswer, nextStep } from "@/lib/store-orders";

type Order = Schemas["Order"];

type Page = { status: "loading" } | { status: "missing" } | { status: "failed"; message: string } | { status: "ready"; order: Order };

/** How often an order still in hand is asked for again: the customer may cancel it. */
const REFRESH_MS = 15_000;

/**
 * One order as the shop needs it: what to pack and how to cut it, what the
 * customer was told each cut would leave, where it goes and whom to ring, how
 * much cash to take at the door, and the one button that moves it on.
 */
function StoreOrderScreen({ id }: { id: string }) {
  const words = useT();
  const t = words.store.orders;
  const errors = words.errors;
  const f = useFormat();
  const [page, setPage] = React.useState<Page>({ status: "loading" });
  const [busy, setBusy] = React.useState(false);
  const [error, setError] = React.useState<string | null>(null);
  const [declining, setDeclining] = React.useState(false);
  const [now, setNow] = React.useState(() => Date.now());

  const load = React.useCallback(
    async (quietly: boolean) => {
      try {
        const { data, error: failure, response } = await api.GET("/v1/vendor/orders/{id}", { params: { path: { id } } });
        if (data) {
          setPage({ status: "ready", order: data });
        } else if (!quietly) {
          setPage(response.status === 404 ? { status: "missing" } : { status: "failed", message: describeError(failure, response, errors) });
        }
      } catch {
        if (!quietly) {
          setPage({ status: "failed", message: errors.network });
        }
      }
      setNow(Date.now());
    },
    [id, errors],
  );
  React.useEffect(() => {
    void load(false);
  }, [load]);

  const open = page.status === "ready" && !isFinal(page.order.status);
  React.useEffect(() => {
    if (!open) {
      return;
    }
    const refresh = () => {
      if (document.visibilityState === "visible") {
        void load(true);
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
  }, [open, load]);

  const settle = (outcome: Outcome) => {
    if ("order" in outcome) {
      setError(null);
      setPage({ status: "ready", order: outcome.order });
    } else if (outcome.moved) {
      setError(t.moved);
      void load(true);
    } else {
      setError(outcome.refused);
    }
  };

  const order = page.status === "ready" ? page.order : null;
  const step = order ? nextStep(order.status) : null;

  const advance = async () => {
    if (!order || !step) {
      return;
    }
    setBusy(true);
    settle(await takeStep(order.id, step, errors));
    setBusy(false);
  };

  return (
    <main className="pb-10">
      <TopBar title={order ? t.order(order.number) : t.title} back={{ href: "/vendor/orders", label: t.back }} />
      <div className="px-gutter pt-5">
        {page.status === "loading" ? <ListSkeleton label={words.chrome.loading} /> : null}
        {page.status === "missing" || page.status === "failed" ? (
          <p role="alert" className="rounded-card bg-danger-soft p-4 text-sm text-danger">
            {page.status === "missing" ? t.missing : page.message}
          </p>
        ) : null}

        {order ? (
          <>
            <div className="flex items-center justify-between gap-3">
              <p className="tabular text-sm text-text-secondary">{t.placed(f.dateTime(order.placed_at ?? order.created_at))}</p>
              <StoreOrderStatus status={order.status} />
            </div>
            {order.status === "placed" && order.placed_at ? (
              <p className="tabular mt-3 rounded-card bg-warning-soft px-3 py-2 text-sm font-heading text-warning">
                {t.answerIn(minutesToAnswer(order.placed_at, now))}
              </p>
            ) : null}
            {order.status === "declined" && order.decline_reason ? (
              <p className="mt-3 rounded-card bg-danger-soft px-3 py-2 text-sm text-danger">{t.declinedBecause(order.decline_reason)}</p>
            ) : null}

            <Lines order={order} />
            <CashDesk order={order} onDone={settle} />
            <Delivery order={order} />
            <Problem order={order} />

            {error ? (
              <p role="alert" className="mt-4 rounded-card bg-danger-soft p-4 text-sm text-danger">
                {error}
              </p>
            ) : null}
            {step ? (
              <div className="mt-6 flex gap-2">
                {order.status === "placed" ? (
                  <Button variant="secondary" className="flex-1" disabled={busy} onClick={() => setDeclining(true)}>
                    {t.decline}
                  </Button>
                ) : null}
                <Button className="flex-[2]" disabled={busy} onClick={() => void advance()}>
                  {t.steps[step]}
                </Button>
              </div>
            ) : null}
          </>
        ) : null}
      </div>

      <StoreDecline
        order={declining ? order : null}
        onClose={() => setDeclining(false)}
        onDone={(outcome) => {
          setDeclining(false);
          settle(outcome);
        }}
      />
    </main>
  );
}

/** What to pack, line by line, with what each cut was said to leave. */
function Lines({ order }: { order: Order }) {
  const t = useT().store.orders;
  const f = useFormat();
  const named = useNames();
  return (
    <Card elevation="raised" className="mt-card-gap">
      <h2 className="font-heading text-text">{t.items}</h2>
      <ul className="mt-3 grid gap-3">
        {order.items.map((item) => (
          <li key={`${item.vendor_item_id}:${item.cut_code}`}>
            <div className="flex justify-between gap-3">
              <span className="text-text">
                <span className="font-heading">{named(item.names).name}</span>, <span className="tabular">{f.weight(item.quantity_grams)}</span>
                <span className="text-text-secondary"> · {named(item.cut_names).name}</span>
              </span>
              <span className="tabular shrink-0 text-text">{rupees(item.line_total_paise)}</span>
            </div>
            {item.after_cut_percent || item.pieces_per_kg ? (
              <div className="mt-0.5 text-xs text-text-secondary">
                {t.told}{" "}
                <AfterCut grams={item.quantity_grams} afterCutPercent={item.after_cut_percent} piecesPerKg={item.pieces_per_kg} className="inline" />
              </div>
            ) : null}
          </li>
        ))}
      </ul>
      {order.customer_note ? (
        <div className="mt-4 rounded-card bg-primary-soft p-3">
          <p className="text-xs font-heading uppercase tracking-wide text-text-secondary">{t.note}</p>
          <p className="mt-1 text-sm text-text">{order.customer_note}</p>
        </div>
      ) : null}
      <p className="tabular mt-4 border-t border-border pt-3 text-sm font-heading text-text">
        {order.payment_status === "void"
          ? t.nothingDue
          : order.cash
            ? t.collected(rupees(order.cash.collected_paise))
            : order.status === "delivered"
              ? t.cashDue
              : t.collect(rupees(order.total_paise))}
      </p>
    </Card>
  );
}

/** Where it goes and whom to ring on the way. */
function Delivery({ order }: { order: Order }) {
  const t = useT().store.orders;
  const { address } = order;
  const link = "inline-flex min-h-11 items-center gap-2 rounded-button text-sm font-heading text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring";
  return (
    <Card elevation="raised" className="mt-card-gap">
      <h2 className="font-heading text-text">{t.deliverTo}</h2>
      <p className="mt-2 text-sm text-text">{[address.line1, address.line2].filter(Boolean).join(", ")}</p>
      {address.landmark ? <p className="text-sm text-text-secondary">{t.landmark(address.landmark)}</p> : null}
      <p className="tabular text-sm text-text-secondary">
        {address.city} {address.pincode}
      </p>
      <div className="mt-2 flex flex-wrap gap-x-6">
        {/* A link out to whichever maps the phone has; nothing of a map is loaded into this page. */}
        <a
          href={`https://www.google.com/maps/search/?api=1&query=${address.location.lat},${address.location.lng}`}
          target="_blank"
          rel="noreferrer"
          className={link}
        >
          <MapPin className="size-4" aria-hidden="true" />
          {t.map}
        </a>
        {order.customer_phone ? (
          <a href={`tel:${order.customer_phone}`} className={link}>
            <Phone className="size-4" aria-hidden="true" />
            {t.call}
          </a>
        ) : null}
      </div>
    </Card>
  );
}

/** What the customer said afterwards: a problem reported with the order, and their rating. */
function Problem({ order }: { order: Order }) {
  const words = useT();
  const t = words.store.orders;
  if (!order.issue && !order.review) {
    return null;
  }
  return (
    <>
      {order.issue ? (
        <Card elevation="raised" className="mt-card-gap border-warning/40">
          <h2 className="font-heading text-text">{t.problem.heading}</h2>
          <p className="mt-2 text-sm text-text">{words.issues.kinds[order.issue.kind]}</p>
          {order.issue.note ? <p className="mt-1 text-sm text-text-secondary">{order.issue.note}</p> : null}
          <PhotoStrip photos={order.issue.photos} className="mt-3" />
          {order.issue.resolution ? (
            <div className="mt-3 rounded-card bg-success-soft p-3">
              <p className="text-sm font-heading text-text">{t.problem.answered}</p>
              <p className="mt-1 text-sm text-text">{order.issue.resolution}</p>
            </div>
          ) : (
            <p className="mt-3 rounded-card bg-primary-soft p-3 text-sm text-text">{t.problem.open}</p>
          )}
        </Card>
      ) : null}
      {order.review ? <p className="mt-4 text-center text-sm text-text-secondary">{t.review(order.review.rating)}</p> : null}
    </>
  );
}

export { StoreOrderScreen };
