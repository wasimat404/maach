import * as React from "react";
import { cva, type VariantProps } from "class-variance-authority";
import { Info } from "lucide-react";

import { cn } from "@/lib/utils";

// Icon + text banner from the component inventory: light blue (info) or mint (success).
const bannerVariants = cva("flex items-start gap-3 rounded-card p-4 text-sm", {
  variants: {
    tone: {
      info: "bg-primary-soft text-text [&_svg]:text-primary",
      success: "bg-success-soft text-text [&_svg]:text-success",
    },
  },
  defaultVariants: { tone: "info" },
});

interface InfoBannerProps extends React.ComponentProps<"div">, VariantProps<typeof bannerVariants> {
  icon?: React.ReactNode;
}

function InfoBanner({ className, tone, icon, children, ...props }: InfoBannerProps) {
  return (
    <div role="note" className={cn(bannerVariants({ tone }), className)} {...props}>
      <span className="mt-0.5 shrink-0 [&_svg]:size-5" aria-hidden="true">
        {icon ?? <Info />}
      </span>
      <div>{children}</div>
    </div>
  );
}

export { InfoBanner };
