import * as React from "react";

import { cn } from "@/lib/utils";

// A native select styled to sit beside Input. Native on purpose: on a phone it
// opens the platform picker, which no custom listbox improves on.
function Select({ className, children, ...props }: React.ComponentProps<"select">) {
  return (
    <select
      className={cn(
        "flex h-12 w-full rounded-button border border-input bg-surface px-4 text-base text-text focus-visible:border-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring/20 disabled:cursor-not-allowed disabled:opacity-60",
        className,
      )}
      {...props}
    >
      {children}
    </select>
  );
}

export { Select };
