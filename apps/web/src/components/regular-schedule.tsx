"use client";

import * as React from "react";

import { Input } from "@/components/ui/input";
import { Select } from "@/components/ui/select";
import { useFormat, useT } from "@/lib/i18n/provider";
import { TIMES, WEEK } from "@/lib/regular";
import { cn } from "@/lib/utils";

/** When a regular order is placed and what it may cost, as the form holds it. */
interface Schedule {
  /** Days of the week as the API numbers them: 0 is Sunday. */
  weekdays: number[];
  /** The time of day, as "07:00". */
  placeAt: string;
  /** The price limit in whole rupees as typed; empty for none. */
  limitRupees: string;
}

interface RegularScheduleProps {
  value: Schedule;
  onChange: (next: Schedule) => void;
  disabled?: boolean;
  /** What the cart comes to today, already formatted, to say beside the limit. Left out when it is not known. */
  today?: string;
}

/**
 * The days, the time of day and the price limit of a regular order. It is the
 * same three questions when one is set up from the cart and when its days or
 * time are changed later.
 */
function RegularSchedule({ value, onChange, disabled = false, today }: RegularScheduleProps) {
  const t = useT().regular.setup;
  const f = useFormat();
  const id = React.useId();
  const chosen = new Set(value.weekdays);

  const toggle = (day: number) => {
    const next = new Set(chosen);
    if (next.has(day)) {
      next.delete(day);
    } else {
      next.add(day);
    }
    onChange({ ...value, weekdays: [...next].sort((a, b) => a - b) });
  };

  return (
    <div className="grid gap-5">
      <fieldset disabled={disabled}>
        <legend className="text-sm font-heading text-text">{t.days}</legend>
        <div className="mt-2 flex flex-wrap gap-2">
          {WEEK.map((day) => (
            <button
              key={day}
              type="button"
              aria-pressed={chosen.has(day)}
              aria-label={f.weekday(day)}
              onClick={() => toggle(day)}
              className={cn(
                "h-11 min-w-12 rounded-chip border px-3 text-sm transition-colors duration-200 ease-soft focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
                chosen.has(day)
                  ? "border-primary bg-primary font-heading text-primary-foreground"
                  : "border-border bg-surface text-text hover:border-primary/40",
              )}
            >
              {f.weekdayShort(day)}
            </button>
          ))}
        </div>
        {value.weekdays.length === 0 ? (
          <p role="alert" className="mt-2 text-sm text-danger">
            {t.needDay}
          </p>
        ) : null}
      </fieldset>

      <div>
        <label htmlFor={`${id}-time`} className="text-sm font-heading text-text">
          {t.time}
        </label>
        <Select
          id={`${id}-time`}
          className="mt-2"
          value={value.placeAt}
          disabled={disabled}
          onChange={(event) => onChange({ ...value, placeAt: event.target.value })}
        >
          {TIMES.map((time) => (
            <option key={time} value={time}>
              {f.clockTime(time)}
            </option>
          ))}
        </Select>
        <p className="mt-1 text-xs text-text-secondary">{t.timeHint}</p>
      </div>

      <div>
        <label htmlFor={`${id}-limit`} className="text-sm font-heading text-text">
          {t.limit}
        </label>
        <div className="relative mt-2">
          <span className="pointer-events-none absolute left-4 top-1/2 -translate-y-1/2 text-text-secondary" aria-hidden="true">
            ₹
          </span>
          <Input
            id={`${id}-limit`}
            className="tabular pl-9"
            inputMode="numeric"
            pattern="[0-9]*"
            maxLength={6}
            aria-describedby={`${id}-limit-hint`}
            value={value.limitRupees}
            disabled={disabled}
            // Digits only: a limit is a whole number of rupees.
            onChange={(event) => onChange({ ...value, limitRupees: event.target.value.replace(/[^0-9]/g, "") })}
          />
        </div>
        <p id={`${id}-limit-hint`} className="mt-1 text-xs text-text-secondary">
          {today ? `${t.limitHint(today)} ` : ""}
          {t.noLimit}
        </p>
      </div>
    </div>
  );
}

/**
 * The price limit as the API takes it: paise, or null for none. A limit under
 * one rupee is none.
 */
function limitPaise(limitRupees: string): number | null {
  const rupees = Number.parseInt(limitRupees, 10);
  return Number.isFinite(rupees) && rupees >= 1 ? rupees * 100 : null;
}

export { limitPaise, RegularSchedule };
export type { Schedule };
