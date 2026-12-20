import * as React from "react";

import { cn } from "@/lib/utils";

/** A shimmering bar in the shape of content that has not arrived yet. */
function Skeleton({ className, ...props }: React.ComponentProps<"div">) {
  return <div aria-hidden="true" className={cn("skeleton h-4", className)} {...props} />;
}

export { Skeleton };
