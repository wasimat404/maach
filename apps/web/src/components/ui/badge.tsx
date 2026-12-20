import * as React from "react";
import { cva, type VariantProps } from "class-variance-authority";

import { cn } from "@/lib/utils";

// The status chip from the component inventory: green, blue, amber, red or neutral.
const badgeVariants = cva("inline-flex items-center rounded-chip px-3 py-1 text-sm font-heading whitespace-nowrap", {
  variants: {
    tone: {
      success: "bg-success-soft text-success",
      info: "bg-primary-soft text-primary",
      warning: "bg-warning-soft text-warning",
      danger: "bg-danger-soft text-danger",
      neutral: "bg-bg text-text-secondary",
    },
  },
  defaultVariants: { tone: "neutral" },
});

interface BadgeProps extends React.ComponentProps<"span">, VariantProps<typeof badgeVariants> {
  /**
   * Puts a dot before the label with rings going out from it, for a state that
   * is true at this moment and may change: a shop that is open, an order on
   * its way.
   */
  live?: boolean;
}

function Badge({ className, tone, live = false, children, ...props }: BadgeProps) {
  return (
    <span className={cn(badgeVariants({ tone }), live && "gap-2", className)} {...props}>
      {live ? <span className="pulse relative size-1.5 rounded-chip bg-current" aria-hidden="true" /> : null}
      {children}
    </span>
  );
}

export { Badge };
