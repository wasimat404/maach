import * as React from "react";
import Link from "next/link";

import { cn } from "@/lib/utils";

interface CardProps extends React.ComponentProps<"div"> {
  /**
   * How far the card stands off the page. "flat" is the card of the store and
   * admin screens, as designed; "raised" casts a longer shadow and is what the
   * customer screens use.
   */
  elevation?: "flat" | "raised";
}

function Card({ className, elevation = "flat", ...props }: CardProps) {
  return (
    <div
      className={cn(
        "rounded-card border border-border bg-card p-card text-card-foreground",
        elevation === "raised" ? "shadow-raised" : "shadow-card",
        className,
      )}
      {...props}
    />
  );
}

/**
 * A raised card that is a link from edge to edge: a shop in a list, an order
 * in the history. It lifts under the pointer and ripples where it is pressed.
 */
function CardLink({ className, ...props }: React.ComponentProps<typeof Link>) {
  return (
    <Link
      data-ripple=""
      className={cn(
        "lift relative block rounded-card border border-border bg-card p-card text-card-foreground shadow-raised focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
        className,
      )}
      {...props}
    />
  );
}

export { Card, CardLink };
