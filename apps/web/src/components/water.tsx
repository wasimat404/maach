import * as React from "react";

import { FishMotif } from "@/components/art/fish-motif";
import { cn } from "@/lib/utils";

interface WaterProps extends React.ComponentProps<"div"> {
  /** Something to lie on the water behind the content, such as a photograph. */
  backdrop?: React.ReactNode;
}

/**
 * The blue water surface the home and sign-in screens open on. The light, the
 * rings and the fish swimming through are decoration only; everything inside
 * is ordinary content, shown in white.
 */
function Water({ className, backdrop, children, ...props }: WaterProps) {
  return (
    <div className={cn("water", className)} {...props}>
      <div className="water-light" aria-hidden="true" />
      {backdrop}
      <div className="water-rings" aria-hidden="true">
        <i />
        <i />
        <i />
      </div>
      <div className="water-fish" aria-hidden="true">
        <FishMotif />
        <FishMotif />
        <FishMotif />
      </div>
      {children}
    </div>
  );
}

export { Water };
