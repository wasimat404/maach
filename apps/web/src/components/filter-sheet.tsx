"use client";

import * as React from "react";
import { ChevronRight, X } from "lucide-react";

import { TodayToggles } from "@/components/today-toggles";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogTitle } from "@/components/ui/dialog";
import { RangeSlider } from "@/components/ui/range-slider";
import { Select } from "@/components/ui/select";
import {
  CUTS,
  NOTHING,
  PRICE,
  priceLabel,
  RATINGS,
  SORTS,
  toggleToday,
  toOfferFilter,
  type Arrangement,
} from "@/lib/arrangement";
import { useT } from "@/lib/i18n/provider";
import type { Place } from "@/lib/place";
import { useOffers, type Sort } from "@/lib/use-offers";
import { cn } from "@/lib/utils";
import { KINDS, WATERS } from "@/photos";

// How long the choices rest before the sheet asks how many fish they leave:
// dragging the price slider is one question, not fifty.
const COUNT_DELAY_MS = 350;
// As many as the API gives at once. More than that is shown as "100+".
const COUNT_LIMIT = 100;

interface FilterSheetProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  place: Place;
  /** The search in force, which the count has to respect. */
  query: string;
  /** What Explore is showing now; the sheet starts from it each time it opens. */
  arrangement: Arrangement;
  onApply: (arrangement: Arrangement) => void;
}

/**
 * The approved design's filter sheet. Choices are made on a draft and only
 * take effect with the button at its foot, which says how many fish they leave.
 */
function FilterSheet({ open, onOpenChange, place, query, arrangement, onApply }: FilterSheetProps) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="flex max-h-[92dvh] flex-col px-0 pb-0 sm:pb-0">
        {/* Mounted afresh each time the sheet opens, so the draft starts from what is showing. */}
        <Choices place={place} query={query} arrangement={arrangement} onApply={onApply} onClose={() => onOpenChange(false)} />
      </DialogContent>
    </Dialog>
  );
}

interface ChoicesProps extends Omit<FilterSheetProps, "open" | "onOpenChange"> {
  onClose: () => void;
}

function Choices({ place, query, arrangement, onApply, onClose }: ChoicesProps) {
  const words = useT();
  const t = words.explore;
  const [draft, setDraft] = React.useState(arrangement);
  const set = (change: Partial<Arrangement>) => setDraft((current) => ({ ...current, ...change }));

  const [settled, setSettled] = React.useState(draft);
  React.useEffect(() => {
    const timer = window.setTimeout(() => setSettled(draft), COUNT_DELAY_MS);
    return () => window.clearTimeout(timer);
  }, [draft]);
  const { state } = useOffers(place, { ...toOfferFilter(settled, query), limit: COUNT_LIMIT });
  const count =
    state.status === "ready" && settled === draft
      ? { shown: state.offers.length, more: Boolean(state.nextCursor) }
      : null;

  const price = draft.price ?? [PRICE.min, PRICE.max];

  return (
    <>
      <header className="flex items-start justify-between gap-4 px-card">
        <div>
          <DialogTitle>{t.sheet.title}</DialogTitle>
          <DialogDescription className="mt-1">{t.sheet.description}</DialogDescription>
        </div>
        <button
          type="button"
          aria-label={t.sheet.close}
          data-ripple=""
          onClick={onClose}
          className="relative flex size-10 shrink-0 items-center justify-center rounded-card bg-bg text-text transition-transform duration-200 ease-soft active:scale-90 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        >
          <X className="size-5" aria-hidden="true" />
        </button>
      </header>

      <div className="mt-4 flex-1 space-y-6 overflow-y-auto border-t border-border px-card py-5">
        <section>
          <h3 className="font-heading text-text">{t.today.heading}</h3>
          <TodayToggles
            on="card"
            value={draft.today}
            onToggle={(value) => setDraft((current) => toggleToday(current, value))}
            className="mt-3 flex-wrap"
          />
        </section>
        <Chips
          heading={t.sheet.water}
          options={[
            { value: undefined, label: t.sheet.any },
            ...WATERS.map((water) => ({ value: water.value, label: words.catalogue.waters[water.value].label })),
          ]}
          value={draft.habitat}
          onChange={(habitat) => set({ habitat })}
        />
        <Chips
          heading={t.sheet.kind}
          options={[
            { value: undefined, label: t.sheet.any },
            ...KINDS.map((kind) => ({ value: kind.value, label: words.catalogue.kinds[kind.value] })),
          ]}
          value={draft.kind}
          onChange={(kind) => set({ kind })}
        />

        <section aria-labelledby="filter-price">
          <div className="flex items-baseline justify-between gap-3">
            <h3 id="filter-price" className="font-heading text-text">
              {t.price.heading}
            </h3>
            <p className="tabular text-sm font-heading text-primary" aria-live="polite">
              {draft.price ? priceLabel(draft.price, t.price) : t.price.any}
            </p>
          </div>
          <div className="mt-3 px-1">
            <RangeSlider
              min={PRICE.min}
              max={PRICE.max}
              step={PRICE.step}
              value={price}
              labels={[t.price.lowest, t.price.highest]}
              format={t.price.rupees}
              // Both thumbs back at the ends is "any price" again.
              onChange={([low, high]) => set({ price: low === PRICE.min && high === PRICE.max ? null : [low, high] })}
            />
          </div>
          <div className="tabular mt-1 flex justify-between text-xs text-text-secondary" aria-hidden="true">
            <span>₹{PRICE.min}</span>
            <span>₹{PRICE.max.toLocaleString("en-IN")}+</span>
          </div>
        </section>

        <Chips
          heading={t.sheet.rating}
          options={[
            { value: undefined, label: t.sheet.anyRating },
            ...RATINGS.map((rating) => ({ value: rating, label: `${rating}+ ★` })),
          ]}
          value={draft.minRating}
          onChange={(minRating) => set({ minRating })}
        />
        <Chips
          heading={t.sheet.cut}
          options={[
            { value: undefined, label: t.sheet.any },
            ...CUTS.map((cut) => ({ value: cut.value, label: t.cuts[cut.value] })),
          ]}
          value={draft.cut}
          onChange={(cut) => set({ cut })}
        />

        <section>
          <label htmlFor="filter-sort" className="font-heading text-text">
            {t.sheet.sortBy}
          </label>
          <Select
            id="filter-sort"
            className="mt-3"
            value={draft.sort}
            onChange={(event) => set({ sort: event.target.value as Sort })}
          >
            {SORTS.map((sort) => (
              <option key={sort.value} value={sort.value}>
                {t.sorts[sort.value]}
              </option>
            ))}
          </Select>
        </section>
      </div>

      <footer className="flex gap-3 border-t border-border px-card pb-[max(1.25rem,env(safe-area-inset-bottom))] pt-4">
        <Button variant="ghost" className="bg-primary-soft" onClick={() => setDraft(NOTHING)}>
          {t.sheet.reset}
        </Button>
        <Button
          className="flex-1 justify-between"
          onClick={() => {
            onApply(draft);
            onClose();
          }}
        >
          <span aria-live="polite">{count === null ? t.sheet.show : t.sheet.showCount(count.shown, count.more)}</span>
          <ChevronRight aria-hidden="true" />
        </Button>
      </footer>
    </>
  );
}

interface ChipsProps<T> {
  heading: string;
  options: readonly { value: T; label: string }[];
  value: T;
  onChange: (value: T) => void;
}

/** One question of the sheet, answered by picking one chip. */
function Chips<T extends string | number | undefined>({ heading, options, value, onChange }: ChipsProps<T>) {
  const id = React.useId();
  return (
    <section>
      <h3 id={id} className="font-heading text-text">
        {heading}
      </h3>
      <div role="radiogroup" aria-labelledby={id} className="mt-3 flex flex-wrap gap-2">
        {options.map((option) => {
          const selected = option.value === value;
          return (
            <button
              key={option.label}
              type="button"
              role="radio"
              aria-checked={selected}
              data-ripple=""
              onClick={() => onChange(option.value)}
              className={cn(
                "relative h-10 rounded-card border px-4 text-sm transition-[transform,background-color,border-color,color] duration-200 ease-soft active:scale-95 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-card",
                selected
                  ? "border-primary bg-primary font-heading text-primary-foreground [--ripple:var(--color-on-primary)]"
                  : "border-border bg-surface font-medium text-text hover:border-primary/40",
              )}
            >
              {option.label}
            </button>
          );
        })}
      </div>
    </section>
  );
}

export { FilterSheet };
