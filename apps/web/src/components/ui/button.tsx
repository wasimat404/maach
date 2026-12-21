import * as React from "react";
import { Slot } from "@radix-ui/react-slot";
import { cva, type VariantProps } from "class-variance-authority";

import { cn } from "@/lib/utils";

// shadcn/ui button, restyled to the MAACH tokens: primary, secondary outline and
// destructive, each available full-width for the mobile screens.
//
// A press shrinks the button a touch and sends a water ring out from the finger
// (see components/press-feedback.tsx). `--ripple` is the ring's colour: white on the
// filled buttons, the brand blue (the default) on the light ones.
const buttonVariants = cva(
  "relative inline-flex select-none items-center justify-center gap-2 whitespace-nowrap rounded-button text-base font-heading transition-[transform,background-color,border-color,box-shadow,filter] duration-200 ease-soft active:scale-[0.97] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background disabled:pointer-events-none disabled:opacity-50 disabled:shadow-none [&_svg]:pointer-events-none [&_svg]:size-5 [&_svg]:shrink-0",
  {
    variants: {
      variant: {
        primary: "lit bg-primary text-primary-foreground [--ripple:var(--color-on-primary)] hover:brightness-110",
        secondary: "border border-primary/30 bg-surface text-primary shadow-card hover:border-primary hover:bg-primary-soft",
        destructive: "bg-danger text-destructive-foreground [--ripple:var(--color-on-primary)] hover:brightness-110",
        ghost: "text-primary hover:bg-primary-soft",
      },
      size: {
        default: "h-12 px-5",
        sm: "h-10 px-4 text-sm",
        icon: "size-10",
      },
      fullWidth: {
        true: "w-full",
        false: "",
      },
    },
    defaultVariants: {
      variant: "primary",
      size: "default",
      fullWidth: false,
    },
  },
);

export interface ButtonProps
  extends React.ButtonHTMLAttributes<HTMLButtonElement>,
    VariantProps<typeof buttonVariants> {
  asChild?: boolean;
}

function Button({ className, variant, size, fullWidth, asChild = false, ...props }: ButtonProps) {
  const Comp = asChild ? Slot : "button";
  return <Comp data-ripple="" className={cn(buttonVariants({ variant, size, fullWidth }), className)} {...props} />;
}

export { Button, buttonVariants };
