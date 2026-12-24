"use client";

import * as React from "react";
import { Monitor, Moon, Sun, type LucideIcon } from "lucide-react";

import { Card } from "@/components/ui/card";
import { useT } from "@/lib/i18n/provider";
import { getServerTheme, getTheme, setTheme, subscribeToTheme, type Theme } from "@/lib/theme";
import { cn } from "@/lib/utils";

const CHOICES: readonly { value: Theme; icon: LucideIcon }[] = [
  { value: "system", icon: Monitor },
  { value: "light", icon: Sun },
  { value: "dark", icon: Moon },
];

/** Light, dark, or the same as the device. */
function ThemeSetting() {
  const theme = React.useSyncExternalStore(subscribeToTheme, getTheme, getServerTheme);
  const t = useT().account.theme;
  return (
    <Card elevation="raised" className="mt-card-gap">
      <h2 id="theme-heading" className="font-heading text-text">
        {t.heading}
      </h2>
      <p className="mt-1 text-sm text-text-secondary">
        {theme === "system" ? t.following : t.always[theme]}
      </p>
      <div
        role="radiogroup"
        aria-labelledby="theme-heading"
        className="mt-4 grid grid-cols-3 rounded-field border border-border bg-bg p-1"
      >
        {CHOICES.map((choice) => {
          const selected = choice.value === theme;
          return (
            <button
              key={choice.value}
              type="button"
              role="radio"
              aria-checked={selected}
              data-ripple=""
              onClick={() => setTheme(choice.value)}
              className={cn(
                "relative flex h-10 items-center justify-center gap-2 rounded-card text-sm transition-[background-color,color] duration-200 ease-soft focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-1",
                selected
                  ? "lit bg-primary font-heading text-primary-foreground [--ripple:var(--color-on-primary)]"
                  : "font-medium text-text-secondary",
              )}
            >
              <choice.icon className="size-4" aria-hidden="true" />
              {t.choices[choice.value]}
            </button>
          );
        })}
      </div>
    </Card>
  );
}

export { ThemeSetting };
