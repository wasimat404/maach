import { FishSymbol } from "lucide-react";

import { cn } from "@/lib/utils";

/**
 * The mark and the name together, as they head the home screen in the approved
 * design: a white fish on a blue square, then the name in lower case.
 */
function BrandMark({ className }: { className?: string }) {
  return (
    <span className={cn("inline-flex items-center gap-2.5", className)}>
      <span className="lit flex size-9 items-center justify-center rounded-button bg-primary text-primary-foreground">
        <FishSymbol className="size-5" aria-hidden="true" />
      </span>
      <span className="text-2xl font-heading leading-none tracking-[-0.02em] text-text">maach</span>
    </span>
  );
}

export { BrandMark };
