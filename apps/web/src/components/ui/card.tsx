import * as React from "react";

import { cn } from "@/lib/utils";

function Card({ className, ...props }: React.ComponentProps<"div">) {
  return (
    <div
      className={cn("rounded-card border border-border bg-card p-card text-card-foreground shadow-card", className)}
      {...props}
    />
  );
}

export { Card };
