import type { Metadata } from "next";
import { ChevronRight } from "lucide-react";

import { InfoBanner } from "@/components/info-banner";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Input } from "@/components/ui/input";

export const metadata: Metadata = { title: "Vendor sign in" };

// This screen is a styled shell only. The form is disabled, not faked: it is
// connected to sign-in when the layout is rebuilt from the Figma export
// (design/vendor/), together with the rest of the vendor onboarding screens.
export default function VendorLoginPage() {
  return (
    <main className="flex min-h-dvh flex-col px-gutter pb-8 pt-12">
      <header>
        <p className="text-sm font-heading text-primary">MAACH Vendor</p>
        <h1 className="mt-2 text-2xl text-text">Sign in to your store</h1>
        <p className="mt-1 text-sm text-text-secondary">
          Enter your mobile number and we will text you a 6-digit code.
        </p>
      </header>

      <Card className="mt-6">
        <form>
          <label htmlFor="phone" className="text-sm font-heading text-text">
            Mobile number
          </label>
          <div className="mt-2 flex gap-2">
            <span className="flex h-12 shrink-0 items-center rounded-button border border-input bg-bg px-4 text-base text-text-secondary">
              +91
            </span>
            <Input
              id="phone"
              name="phone"
              type="tel"
              inputMode="numeric"
              autoComplete="tel-national"
              placeholder="98300 12345"
              maxLength={10}
              disabled
            />
          </div>
          <Button type="submit" fullWidth className="mt-card" disabled>
            Send OTP
            <ChevronRight aria-hidden="true" />
          </Button>
        </form>
      </Card>

      <InfoBanner className="mt-card-gap">Vendor sign-in is not connected yet.</InfoBanner>
    </main>
  );
}
