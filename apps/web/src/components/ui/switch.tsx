"use client";

import * as React from "react";

import { cn } from "@/lib/utils";

interface SwitchProps extends Omit<React.ComponentProps<"button">, "onChange" | "role" | "type"> {
  checked: boolean;
  onChange: (checked: boolean) => void;
}

/**
 * An on-off switch for a setting that takes effect when it is touched, such
 * as a shop taking orders. It is a button with the switch role, so a screen
 * reader says "on" or "off" and a keyboard works it with space; name it with
 * aria-label or aria-labelledby.
 */
function Switch({ checked, onChange, className, disabled, ...props }: SwitchProps) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      disabled={disabled}
      onClick={() => onChange(!checked)}
      className={cn(
        "relative h-8 w-14 shrink-0 rounded-chip border transition-colors duration-200 ease-soft focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background disabled:opacity-50",
        checked ? "border-primary bg-primary" : "border-border bg-surface",
        className,
      )}
      {...props}
    >
      <span
        aria-hidden="true"
        className={cn(
          "absolute top-1/2 size-6 -translate-y-1/2 rounded-chip shadow-card transition-[left,background-color] duration-200 ease-spring",
          checked ? "left-[1.75rem] bg-on-primary" : "left-1 bg-text-muted",
        )}
      />
    </button>
  );
}

export { Switch };
