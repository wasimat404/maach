import * as React from "react";

import { cn } from "@/lib/utils";

/**
 * The blue water surface the home and sign-in screens open on. The light and
 * the rings are decoration only; everything inside is ordinary content, shown
 * in white.
 */
function Water({ className, children, ...props }: React.ComponentProps<"div">) {
  return (
    <div className={cn("water", className)} {...props}>
      <div className="water-light" aria-hidden="true" />
      <div className="water-rings" aria-hidden="true">
        <i />
        <i />
        <i />
      </div>
      {children}
    </div>
  );
}

export { Water };
