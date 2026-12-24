"use client";

import { Languages } from "lucide-react";

import { Card } from "@/components/ui/card";
import { LANGUAGES } from "@/lib/i18n/languages";
import { useLanguage, useT } from "@/lib/i18n/provider";
import { cn } from "@/lib/utils";

interface LanguageChoiceProps {
  /** Named for a screen reader; the heading it sits under, where there is one. */
  labelledBy?: string;
  label?: string;
  /** On the home screen's blue header the choice is drawn in clear glass. */
  onWater?: boolean;
  className?: string;
}

/**
 * English, বাংলা, हिन्दी: one of three, each written in itself so that it can
 * be found by someone who cannot read the language on screen.
 */
function LanguageChoice({ labelledBy, label, onWater = false, className }: LanguageChoiceProps) {
  const { language, choose } = useLanguage();
  return (
    <div
      role="radiogroup"
      aria-labelledby={labelledBy}
      aria-label={label}
      className={cn(
        "grid grid-cols-3 rounded-field p-1",
        onWater ? "bg-on-primary/15 backdrop-blur" : "border border-border bg-bg",
        className,
      )}
    >
      {LANGUAGES.map((option) => {
        const selected = option.code === language;
        return (
          <button
            key={option.code}
            type="button"
            role="radio"
            aria-checked={selected}
            lang={option.code}
            data-ripple=""
            onClick={() => choose(option.code)}
            className={cn(
              "relative flex h-10 items-center justify-center rounded-card px-3 text-sm transition-[background-color,color] duration-200 ease-soft focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-offset-1",
              onWater ? "focus-visible:ring-on-primary" : "focus-visible:ring-ring",
              selected
                ? onWater
                  ? "bg-on-primary font-heading text-primary"
                  : "lit bg-primary font-heading text-primary-foreground [--ripple:var(--color-on-primary)]"
                : onWater
                  ? "font-medium text-on-primary"
                  : "font-medium text-text-secondary",
            )}
          >
            {option.name}
          </button>
        );
      })}
    </div>
  );
}

/** The language card on the account screen. */
function LanguageSetting() {
  const t = useT().account.language;
  return (
    <Card elevation="raised" className="mt-card-gap">
      <div className="flex items-center gap-2">
        <Languages className="size-5 text-primary" aria-hidden="true" />
        <h2 id="language-heading" className="font-heading text-text">
          {t.heading}
        </h2>
      </div>
      <p className="mt-1 text-sm text-text-secondary">{t.line}</p>
      <LanguageChoice labelledBy="language-heading" className="mt-4" />
    </Card>
  );
}

export { LanguageChoice, LanguageSetting };
