"use client";

import * as React from "react";
import Link from "next/link";
import { CalendarClock, Check } from "lucide-react";
import type { Schemas } from "@maach/api-client";

import { limitPaise, RegularSchedule, type Schedule } from "@/components/regular-schedule";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogTitle } from "@/components/ui/dialog";
import { api, describeError } from "@/lib/api";
import { rupees } from "@/lib/format";
import { useFormat, useT } from "@/lib/i18n/provider";
import { suggestedLimit, USUAL_TIME, WEEK, type Regular } from "@/lib/regular";

interface RegularSetupProps {
  /** The cart as the API prices it: the shop, the address and the lines. */
  cart: Schemas["Cart"];
  shop: string;
  /** What the cart comes to today, in paise. */
  totalPaise: number;
}

/**
 * "Get this regularly", under the cart: asks on which days and at what time
 * the cart should be ordered for the customer, and sets that up. The cart
 * itself is left as it is; the customer can still place today's order.
 */
function RegularSetup({ cart, shop, totalPaise }: RegularSetupProps) {
  const { regular: words, errors } = useT();
  const t = words.setup;
  const f = useFormat();
  const [open, setOpen] = React.useState(false);
  const [schedule, setSchedule] = React.useState<Schedule>(() => ({
    weekdays: [...WEEK].sort((a, b) => a - b),
    placeAt: USUAL_TIME,
    limitRupees: String(suggestedLimit(totalPaise) / 100),
  }));
  const [saving, setSaving] = React.useState(false);
  const [error, setError] = React.useState<string | null>(null);
  const [made, setMade] = React.useState<Regular | null>(null);

  const start = () => {
    // Each time it is opened the limit starts from what the cart comes to now.
    setSchedule((current) => ({ ...current, limitRupees: String(suggestedLimit(totalPaise) / 100) }));
    setError(null);
    setMade(null);
    setOpen(true);
  };

  const save = async () => {
    setSaving(true);
    setError(null);
    try {
      const limit = limitPaise(schedule.limitRupees);
      const { data, error: failure, response } = await api.POST("/v1/me/regular-orders", {
        body: {
          ...cart,
          weekdays: schedule.weekdays,
          place_at: schedule.placeAt,
          ...(limit === null ? {} : { max_total_paise: limit }),
        },
      });
      if (data) {
        setMade(data);
      } else {
        setError(describeError(failure, response, errors));
      }
    } catch {
      setError(errors.network);
    } finally {
      setSaving(false);
    }
  };

  return (
    <>
      <div className="mt-4 text-center">
        <Button variant="ghost" onClick={start}>
          <CalendarClock aria-hidden="true" />
          {words.offer}
        </Button>
        <p className="text-xs text-text-secondary">{words.offerHint}</p>
      </div>

      <Dialog open={open} onOpenChange={(next) => (saving ? undefined : setOpen(next))}>
        <DialogContent className="max-h-[90dvh] overflow-y-auto">
          {made ? (
            <>
              <span className="flex size-14 animate-pop items-center justify-center rounded-chip bg-success-soft text-success">
                <Check className="size-7" aria-hidden="true" />
              </span>
              <DialogTitle className="mt-4">{t.done}</DialogTitle>
              <DialogDescription>
                {made.next_on ? t.first(f.dayOfWeekAndDate(made.next_on), f.clockTime(made.place_at)) : ""}
              </DialogDescription>
              <DialogFooter>
                <Button variant="secondary" asChild>
                  <Link href="/account/regular">{t.see}</Link>
                </Button>
                <Button onClick={() => setOpen(false)}>{t.close}</Button>
              </DialogFooter>
            </>
          ) : (
            <form
              onSubmit={(event) => {
                event.preventDefault();
                if (schedule.weekdays.length > 0 && !saving) {
                  void save();
                }
              }}
            >
              <DialogTitle>{t.title}</DialogTitle>
              <DialogDescription>{t.intro(shop)}</DialogDescription>
              <div className="mt-5">
                <RegularSchedule value={schedule} onChange={setSchedule} disabled={saving} today={rupees(totalPaise)} />
              </div>
              {error ? (
                <p role="alert" className="mt-4 rounded-card bg-danger-soft p-3 text-sm text-danger">
                  {error}
                </p>
              ) : null}
              <DialogFooter>
                <Button type="submit" fullWidth disabled={schedule.weekdays.length === 0 || saving}>
                  {saving ? t.saving : t.save}
                </Button>
              </DialogFooter>
            </form>
          )}
        </DialogContent>
      </Dialog>
    </>
  );
}

export { RegularSetup };
