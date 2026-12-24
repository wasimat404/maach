"use client";

import { BadgePercent, Sprout, Sunrise, type LucideIcon } from "lucide-react";

import { TODAY, type Today } from "@/lib/arrangement";
import { useT } from "@/lib/i18n/provider";
import { cn } from "@/lib/utils";

const ICONS: Record<Today, LucideIcon> = { deals: BadgePercent, fresh: Sunrise, new: Sprout };

interface TodayTogglesProps {
  /** Which of them are on. */
  value: readonly Today[];
  onToggle: (value: Today) => void;
  /** Where the chips sit, for the ring around a focused one. */
  on?: "surface" | "card";
  className?: string;
}

/**
 * On offer, fresh today, new: three switches, any number of them on at once.
 * They are switches and not a choice of one, because the answer to "what is
 * both fresh and marked down?" is the best thing on the counter.
 */
function TodayToggles({ value, onToggle, on = "surface", className }: TodayTogglesProps) {
  const t = useT().explore.today;
  return (
    <div role="group" aria-label={t.heading} className={cn("flex gap-2", className)}>
      {TODAY.map((option) => {
        const pressed = value.includes(option.value);
        const Icon = ICONS[option.value];
        return (
          <button
            key={option.value}
            type="button"
            aria-pressed={pressed}
            data-ripple=""
            onClick={() => onToggle(option.value)}
            className={cn(
              "relative inline-flex h-10 shrink-0 items-center gap-1.5 rounded-card border pl-3 pr-4 text-sm transition-[transform,background-color,border-color,color] duration-200 ease-soft active:scale-95 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2",
              on === "card" && "focus-visible:ring-offset-card",
              pressed
                ? "border-primary bg-primary-soft font-heading text-primary"
                : "border-border bg-surface font-medium text-text hover:border-primary/40",
            )}
          >
            <Icon className="size-4" aria-hidden="true" />
            {t.options[option.value]}
          </button>
        );
      })}
    </div>
  );
}

export { TodayToggles };
