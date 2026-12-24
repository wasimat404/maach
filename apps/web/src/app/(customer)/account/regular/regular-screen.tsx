"use client";

import * as React from "react";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { CalendarClock } from "lucide-react";
import type { Schemas } from "@maach/api-client";

import { ListSkeleton } from "@/components/list-skeleton";
import { limitPaise, RegularSchedule, type Schedule } from "@/components/regular-schedule";
import { TopBar } from "@/components/top-bar";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogTitle } from "@/components/ui/dialog";
import { api, describeError } from "@/lib/api";
import { useAgainWhenOnline } from "@/lib/connection";
import { rupees } from "@/lib/format";
import { useFormat, useNames, useT } from "@/lib/i18n/provider";
import { stagger } from "@/lib/motion";
import { everyDay, inWeekOrder, type Regular } from "@/lib/regular";
import { useSession } from "@/lib/use-session";

type Listing =
  | { status: "loading" }
  | { status: "failed"; message: string }
  | { status: "ready"; regulars: Regular[] };

/**
 * The customer's regular orders: what each orders, from where and when, what
 * happened on its last few days, and the three things that can be done to
 * one, which are to pause it, to change its days or time, and to end it.
 */
function RegularScreen() {
  const session = useSession();
  const router = useRouter();
  const pathname = usePathname();
  const words = useT();
  const t = words.regular;
  const errors = words.errors;
  const [listing, setListing] = React.useState<Listing>({ status: "loading" });

  React.useEffect(() => {
    if (session.status === "signed-out") {
      router.replace(`/login?next=${encodeURIComponent(pathname)}`);
    }
  }, [session.status, router, pathname]);

  const load = React.useCallback(async () => {
    try {
      const { data, error, response } = await api.GET("/v1/me/regular-orders");
      setListing(data ? { status: "ready", regulars: data.items } : { status: "failed", message: describeError(error, response, errors) });
    } catch {
      setListing({ status: "failed", message: errors.network });
    }
  }, [errors]);

  const signedIn = session.status === "signed-in";
  React.useEffect(() => {
    if (signedIn) {
      void load();
    }
  }, [signedIn, load]);
  useAgainWhenOnline(signedIn && listing.status === "failed", () => void load());

  /** Puts a changed regular order in its place in the list, or takes an ended one out. */
  const changed = (regular: Regular) =>
    setListing((current) =>
      current.status === "ready"
        ? {
            status: "ready",
            regulars:
              regular.status === "ended"
                ? current.regulars.filter((r) => r.id !== regular.id)
                : current.regulars.map((r) => (r.id === regular.id ? regular : r)),
          }
        : current,
    );

  return (
    <main className="pb-10">
      <TopBar title={t.title} back={{ href: "/account", label: t.back }} />
      <div className="px-gutter pt-5">
        {!signedIn || listing.status === "loading" ? <ListSkeleton label={words.chrome.loading} /> : null}

        {signedIn && listing.status === "failed" ? (
          <div>
            <p role="alert" className="rounded-card bg-danger-soft p-4 text-sm text-danger">
              {listing.message}
            </p>
            <Button variant="secondary" className="mt-4" onClick={() => void load()}>
              {words.chrome.tryAgain}
            </Button>
          </div>
        ) : null}

        {signedIn && listing.status === "ready" ? (
          listing.regulars.length === 0 ? (
            <div className="flex animate-rise flex-col items-center pt-11 text-center">
              <span className="flex size-20 items-center justify-center rounded-chip bg-primary-soft text-primary">
                <CalendarClock className="size-9" aria-hidden="true" />
              </span>
              <p className="mt-6 max-w-[30ch] text-sm text-text-secondary">{t.empty}</p>
              <Button className="mt-6" asChild>
                <Link href="/">{t.toShops}</Link>
              </Button>
            </div>
          ) : (
            <ul className="grid gap-card-gap">
              {listing.regulars.map((regular, index) => (
                <li key={regular.id} className="animate-rise" style={stagger(index)}>
                  <RegularCard regular={regular} onChanged={changed} />
                </li>
              ))}
            </ul>
          )
        ) : null}
      </div>
    </main>
  );
}

/** What is being done to a regular order, while a dialog about it is open or a request is out. */
type Doing = null | "pausing" | "changing" | "ending";

function RegularCard({ regular, onChanged }: { regular: Regular; onChanged: (regular: Regular) => void }) {
  const words = useT();
  const t = words.regular;
  const errors = words.errors;
  const f = useFormat();
  const named = useNames();
  const [doing, setDoing] = React.useState<Doing>(null);
  const [busy, setBusy] = React.useState(false);
  const [error, setError] = React.useState<string | null>(null);
  const [schedule, setSchedule] = React.useState<Schedule>(() => scheduleOf(regular));

  const days = everyDay(regular.weekdays)
    ? t.everyDay
    : inWeekOrder(regular.weekdays)
        .map((day) => f.weekdayShort(day))
        .join(", ");
  const paused = regular.status === "paused";

  /** Sends a change and takes the answer as the regular order's new state. */
  const change = async (body: Schemas["RegularOrderChange"]) => {
    setBusy(true);
    setError(null);
    try {
      const { data, error: failure, response } = await api.PATCH("/v1/me/regular-orders/{id}", {
        params: { path: { id: regular.id } },
        body,
      });
      if (data) {
        onChanged(data);
        setDoing(null);
      } else {
        setError(describeError(failure, response, errors));
      }
    } catch {
      setError(errors.network);
    } finally {
      setBusy(false);
    }
  };

  const end = async () => {
    setBusy(true);
    setError(null);
    try {
      const { error: failure, response } = await api.DELETE("/v1/me/regular-orders/{id}", {
        params: { path: { id: regular.id } },
      });
      if (response.ok) {
        onChanged({ ...regular, status: "ended" });
      } else {
        setError(describeError(failure, response, errors));
      }
    } catch {
      setError(errors.network);
    } finally {
      setBusy(false);
    }
  };

  return (
    <Card elevation="raised">
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0">
          <h2 className="font-heading text-text">
            {regular.items.map((item) => `${named(item.names).name}, ${f.weight(item.quantity_grams)}`).join(" · ")}
          </h2>
          <p className="mt-1 text-sm text-text-secondary">
            {regular.items.map((item) => named(item.cut_names).name).join(" · ")}
          </p>
        </div>
        {paused ? <Badge tone="neutral">{t.paused}</Badge> : null}
      </div>

      <p className="tabular mt-3 text-sm text-text">{t.schedule(days, f.clockTime(regular.place_at))}</p>
      {regular.next_on ? (
        <p className="tabular mt-1 text-sm font-heading text-primary">{t.next(f.dayOfWeekAndDate(regular.next_on))}</p>
      ) : null}
      <p className="mt-3 text-sm text-text-secondary">
        <Link href={`/v/${regular.store.slug}`} className="font-heading text-primary">
          {t.from(regular.store.name)}
        </Link>
      </p>
      <p className="mt-1 text-sm text-text-secondary">{t.to(regular.address.label, regular.address.line1)}</p>
      {regular.address.removed ? (
        <p className="mt-2 rounded-card bg-warning-soft p-3 text-sm text-warning">{t.addressRemoved}</p>
      ) : null}
      {regular.max_total_paise !== null ? (
        <p className="tabular mt-1 text-sm text-text-secondary">{t.limit(rupees(regular.max_total_paise))}</p>
      ) : null}

      {regular.runs.length > 0 ? (
        <div className="mt-4 border-t border-border pt-3">
          <h3 className="text-xs font-heading uppercase tracking-wide text-text-muted">{t.recent}</h3>
          <ul className="tabular mt-2 grid gap-1 text-sm">
            {regular.runs.map((run) => (
              <li key={run.on} className="flex justify-between gap-3">
                <span className="shrink-0 text-text-secondary">{f.dayOfWeekAndDate(run.on)}</span>
                {run.order_id && run.order_number ? (
                  <Link href={`/orders/${run.order_id}`} className="text-right font-heading text-primary">
                    {t.placed(run.order_number)}
                  </Link>
                ) : (
                  <span className="text-right text-text">{run.reason ? t.notPlaced(t.reasons[run.reason]) : ""}</span>
                )}
              </li>
            ))}
          </ul>
        </div>
      ) : null}

      {error && doing === null ? (
        <p role="alert" className="mt-3 rounded-card bg-danger-soft p-3 text-sm text-danger">
          {error}
        </p>
      ) : null}

      <div className="mt-4 flex flex-wrap gap-2">
        <Button
          variant="secondary"
          size="sm"
          disabled={busy || regular.address.removed}
          onClick={() => void change({ status: paused ? "active" : "paused" })}
        >
          {paused ? t.resume : t.pause}
        </Button>
        <Button
          variant="secondary"
          size="sm"
          disabled={busy}
          onClick={() => {
            setSchedule(scheduleOf(regular));
            setError(null);
            setDoing("changing");
          }}
        >
          {t.change}
        </Button>
        <Button
          variant="ghost"
          size="sm"
          className="text-danger hover:bg-danger-soft"
          disabled={busy}
          onClick={() => {
            setError(null);
            setDoing("ending");
          }}
        >
          {t.end}
        </Button>
      </div>

      <Dialog open={doing === "changing"} onOpenChange={(next) => (next || busy ? undefined : setDoing(null))}>
        <DialogContent className="max-h-[90dvh] overflow-y-auto">
          <form
            onSubmit={(event) => {
              event.preventDefault();
              if (schedule.weekdays.length > 0 && !busy) {
                void change({ weekdays: schedule.weekdays, place_at: schedule.placeAt, max_total_paise: limitPaise(schedule.limitRupees) });
              }
            }}
          >
            <DialogTitle>{t.changeTitle}</DialogTitle>
            <div className="mt-5">
              <RegularSchedule value={schedule} onChange={setSchedule} disabled={busy} />
            </div>
            {error ? (
              <p role="alert" className="mt-4 rounded-card bg-danger-soft p-3 text-sm text-danger">
                {error}
              </p>
            ) : null}
            <DialogFooter>
              <Button type="submit" fullWidth disabled={schedule.weekdays.length === 0 || busy}>
                {busy ? t.saving : t.saveChange}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>

      <Dialog open={doing === "ending"} onOpenChange={(next) => (next || busy ? undefined : setDoing(null))}>
        <DialogContent>
          <DialogTitle>{t.endTitle}</DialogTitle>
          <DialogDescription>{t.endBody}</DialogDescription>
          {error ? (
            <p role="alert" className="mt-4 rounded-card bg-danger-soft p-3 text-sm text-danger">
              {error}
            </p>
          ) : null}
          <DialogFooter>
            <Button variant="secondary" disabled={busy} onClick={() => setDoing(null)}>
              {t.keep}
            </Button>
            <Button variant="destructive" disabled={busy} onClick={() => void end()}>
              {t.endConfirm}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </Card>
  );
}

/** A regular order's days, time and limit as the form holds them. */
function scheduleOf(regular: Regular): Schedule {
  return {
    weekdays: regular.weekdays,
    placeAt: regular.place_at,
    limitRupees: regular.max_total_paise === null ? "" : String(Math.floor(regular.max_total_paise / 100)),
  };
}

export { RegularScreen };
