import * as React from "react";

import { cn } from "@/lib/utils";

/**
 * The fish drawn the way it is on Bengali alpona and kantha work: one bold
 * outline, a gill line, an eye and a few scales. Used as decoration, so it is
 * hidden from screen readers. It takes the colour of the text around it;
 * `tinted` washes the body in the same colour.
 */
function FishMotif({ className, tinted = false, ...props }: React.ComponentProps<"svg"> & { tinted?: boolean }) {
  return (
    <svg
      viewBox="0 0 120 60"
      fill="none"
      stroke="currentColor"
      strokeWidth="2.5"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
      className={cn("h-6 w-12", className)}
      {...props}
    >
      <path
        d="M4 30C20 6 62 4 92 26l24-18c-6 16-6 28 0 44L92 34C62 56 20 54 4 30Z"
        fill={tinted ? "currentColor" : undefined}
        fillOpacity={tinted ? 0.22 : undefined}
      />
      <path d="M34 13c7 12 7 22 0 34" />
      <circle cx="21" cy="26" r="2.6" fill="currentColor" stroke="none" />
      <path
        strokeWidth="2"
        d="M46 20q5 5 0 10m0 2q5 5 0 10m11-26q5 6 0 12m0 2q5 6 0 12m11-24q5 6 0 12m0 2q5 5 0 10m11-18q4 6 0 12"
      />
    </svg>
  );
}

/**
 * Jora maach, the pair of fish that stands for good fortune at a Bengali
 * wedding, facing each other across a wave. It closes every customer screen.
 */
function FishPair({ className }: { className?: string }) {
  return (
    <div className={cn("flex items-center justify-center gap-3 text-primary/25", className)} aria-hidden="true">
      <Wave />
      <FishMotif className="h-5 w-10 -scale-x-100" />
      <span className="size-1.5 rounded-chip bg-current" />
      <FishMotif className="h-5 w-10" />
      <Wave />
    </div>
  );
}

function Wave() {
  return (
    <svg viewBox="0 0 64 8" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" className="h-2 w-16">
      <path d="M1 5q8-6 16 0t16 0 16 0 14 0" />
    </svg>
  );
}

export { FishMotif, FishPair };
