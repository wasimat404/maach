import * as React from "react";
import { ChevronDown } from "lucide-react";

import { cn } from "@/lib/utils";

// A native select styled to sit beside Input. Native on purpose: on a phone it
// opens the platform picker, which no custom listbox improves on. Only the
// arrow is ours, so that it matches the other icons; `className` goes to the
// wrapper that holds the two together.
function Select({ className, children, ...props }: React.ComponentProps<"select">) {
  return (
    <div className={cn("relative", className)}>
      <select
        className="flex h-12 w-full appearance-none rounded-button border border-input bg-surface pl-4 pr-11 text-base text-text transition-[border-color,box-shadow] duration-200 ease-soft focus-visible:border-primary focus-visible:outline-none focus-visible:ring-4 focus-visible:ring-ring/15 disabled:cursor-not-allowed disabled:opacity-60"
        {...props}
      >
        {children}
      </select>
      <ChevronDown
        className="pointer-events-none absolute right-4 top-1/2 size-4 -translate-y-1/2 text-text-secondary"
        aria-hidden="true"
      />
    </div>
  );
}

export { Select };
