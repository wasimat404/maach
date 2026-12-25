"use client";

import * as React from "react";
import Link from "next/link";
import { Bell, ChevronRight } from "lucide-react";
import type { Schemas } from "@maach/api-client";

import { UnreadBadge, useUnreadCount } from "@/components/account-link";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { Switch } from "@/components/ui/switch";
import { api, describeError } from "@/lib/api";
import { rupees } from "@/lib/format";
import { useFormat, useNames, useT } from "@/lib/i18n/provider";
import { useStore } from "@/lib/store";
import { changeSettings } from "@/lib/store-profile";
import { today } from "@/lib/store-settings";
import { cn } from "@/lib/utils";

type Stats = Schemas["StoreStats"];

type Loaded = { status: "loading" } | { status: "failed"; message: string } | { status: "ready"; stats: Stats };

/** How often the day's figures are asked for again while the screen is showing. */
const REFRESH_MS = 30_000;

/**
 * What a shopkeeper looks at first: whether the shop is taking orders, with
 * the switch for it; how many orders are waiting for an answer; the day so
 * far; and what is running out.
 */
function StoreHomeScreen() {
  const words = useT();
  const t = words.store.home;
  const errors = words.errors;
  const f = useFormat();
  const named = useNames();
  const { shop, setShop } = useStore();
  const [loaded, setLoaded] = React.useState<Loaded>({ status: "loading" });
  const unread = useUnreadCount();
  const [switching, setSwitching] = React.useState(false);
  const [error, setError] = React.useState<string | null>(null);

  const load = React.useCallback(
    async (quietly: boolean) => {
      try {
        const { data, error: failure, response } = await api.GET("/v1/vendor/stats");
        if (data) {
          setLoaded({ status: "ready", stats: data });
        } else if (!quietly) {
          setLoaded({ status: "failed", message: describeError(failure, response, errors) });
        }
      } catch {
        if (!quietly) {
          setLoaded({ status: "failed", message: errors.network });
        }
      }
    },
    [errors],
  );
  React.useEffect(() => {
    void load(false);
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
  }, [load]);

  const take = async (accepting: boolean) => {
    setSwitching(true);
    setError(null);
    const outcome = await changeSettings({ accepting_orders: accepting }, errors);
    if ("shop" in outcome) {
      setShop(outcome.shop);
    } else {
      setError(outcome.refused);
    }
    setSwitching(false);
  };

  // Read when the screen is drawn; the figures below are refreshed on their own clock.
  const hours = today(shop.hours, Date.now());
  const stats = loaded.status === "ready" ? loaded.stats : null;

  return (
    <main className="px-gutter pb-6 pt-8">
      <div className="flex items-start justify-between gap-4">
        <div className="min-w-0">
          <p className="text-sm text-text-secondary">{t.lead}</p>
          <h1 className="mt-1 text-[1.75rem] leading-tight text-text">{shop.name}</h1>
        </div>
        <Link
          href="/vendor/notifications"
          aria-label={words.notifications.title}
          data-ripple=""
          className="relative flex h-11 shrink-0 items-center gap-2 rounded-chip bg-primary-soft px-3 text-primary transition-transform duration-200 ease-soft active:scale-95 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        >
          <Bell className="size-5" aria-hidden="true" />
          <UnreadBadge count={unread} />
        </Link>
      </div>

      <Card elevation="raised" className="mt-5">
        <div className="flex items-center justify-between gap-4">
          <div className="min-w-0">
            <p id="taking-orders" className="font-heading text-text">
              {t.taking.label}
            </p>
            <p className="mt-0.5 text-sm text-text-secondary">
              {shop.vacation_mode ? t.taking.holiday : shop.accepting_orders ? t.taking.on : t.taking.off}
            </p>
          </div>
          <Switch aria-labelledby="taking-orders" checked={shop.accepting_orders} disabled={switching} onChange={(next) => void take(next)} />
        </div>
        <div className="mt-4 flex flex-wrap items-center gap-x-3 gap-y-2 border-t border-border pt-3">
          <Badge tone={shop.open_now ? "success" : "neutral"} live={shop.open_now}>
            {shop.open_now ? t.openNow : t.closedNow}
          </Badge>
          <span className="tabular text-sm text-text-secondary">
            {hours && !hours.closed && hours.opens && hours.closes ? t.hoursToday(f.clockTime(hours.opens.slice(0, 5)), f.clockTime(hours.closes.slice(0, 5))) : t.closedToday}
          </span>
        </div>
        {error ? (
          <p role="alert" className="mt-3 rounded-card bg-danger-soft p-3 text-sm text-danger">
            {error}
          </p>
        ) : null}
      </Card>

      {loaded.status === "failed" ? (
        <div className="mt-card-gap">
          <p role="alert" className="rounded-card bg-danger-soft p-4 text-sm text-danger">
            {t.failed} {loaded.message}
          </p>
          <Button variant="secondary" className="mt-4" onClick={() => void load(false)}>
            {words.chrome.tryAgain}
          </Button>
        </div>
      ) : (
        <>
          <Link
            href="/vendor/orders"
            data-ripple=""
            className={cn(
              "relative mt-card-gap flex items-center justify-between gap-3 rounded-tile border p-4 shadow-card transition-colors duration-200 ease-soft focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
              stats && stats.awaiting_count > 0 ? "border-warning/50 bg-warning-soft" : "border-border bg-card",
            )}
          >
            <span>
              <span className="block text-sm text-text-secondary">{t.figures.waiting}</span>
              <Figure value={stats ? String(stats.awaiting_count) : null} className="text-3xl" />
            </span>
            <span className="flex items-center gap-1 text-sm font-heading text-primary">
              {t.seeOrders}
              <ChevronRight className="size-4" aria-hidden="true" />
            </span>
          </Link>

          <dl className="mt-card-gap grid grid-cols-2 gap-card-gap">
            {(
              [
                [t.figures.inHand, stats ? String(stats.in_progress_count) : null],
                [t.figures.received, stats ? String(stats.received_today) : null],
                [t.figures.delivered, stats ? String(stats.delivered_today) : null],
                [t.figures.takings, stats ? rupees(stats.revenue_today_paise) : null],
              ] as const
            ).map(([label, value]) => (
              <div key={label} className="rounded-tile border border-border bg-card p-4 shadow-card">
                <dt className="text-sm text-text-secondary">{label}</dt>
                <dd className="mt-1">
                  <Figure value={value} className="text-2xl" />
                </dd>
              </div>
            ))}
          </dl>

          {stats && stats.cash_to_record_count > 0 ? (
            <Link
              href="/vendor/orders?pile=cash"
              className="mt-card-gap flex min-h-11 items-center justify-between gap-3 rounded-tile border border-warning/40 bg-warning-soft p-4 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
            >
              <span className="tabular text-sm font-heading text-text">
                {t.cashToRecord(stats.cash_to_record_count)} · {rupees(stats.cash_to_record_paise)}
              </span>
              <span className="flex shrink-0 items-center gap-1 text-sm font-heading text-primary">
                {t.recordCash}
                <ChevronRight className="size-4" aria-hidden="true" />
              </span>
            </Link>
          ) : null}
          {stats && stats.balance_paise !== 0 ? (
            <p className="tabular mt-3 text-sm text-text-secondary">
              {stats.balance_paise < 0 ? t.owes(rupees(-stats.balance_paise)) : t.owedToYou(rupees(stats.balance_paise))}
            </p>
          ) : null}

          <section aria-labelledby="low-heading" className="mt-6">
            <h2 id="low-heading" className="text-xs font-heading uppercase tracking-wide text-text-secondary">
              {t.low.heading}
            </h2>
            {stats && stats.low_stock.length === 0 ? <p className="mt-3 text-sm text-text-secondary">{t.low.none}</p> : null}
            <ul className="mt-3 grid gap-2">
              {(stats?.low_stock ?? []).map((item) => {
                const name = named(item.names).name;
                return (
                  <li key={item.id}>
                    <Link
                      href={`/vendor/products/${item.id}`}
                      aria-label={t.low.restock(name)}
                      className="flex items-center justify-between gap-3 rounded-tile border border-border bg-card px-4 py-3 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                    >
                      <span className="truncate font-heading text-text">{name}</span>
                      <span className="tabular flex shrink-0 items-center gap-2 text-sm text-warning">
                        {item.stock_grams < item.min_order_grams ? t.low.soldOut : t.low.left(f.weight(item.stock_grams))}
                        <ChevronRight className="size-4 text-text-secondary" aria-hidden="true" />
                      </span>
                    </Link>
                  </li>
                );
              })}
            </ul>
          </section>
        </>
      )}
    </main>
  );
}

/** A figure, or the bar that holds its place until it is known. */
function Figure({ value, className }: { value: string | null; className?: string }) {
  return value === null ? <Skeleton className="mt-1 h-7 w-12" /> : <span className={cn("tabular block font-heading text-text", className)}>{value}</span>;
}

export { StoreHomeScreen };
