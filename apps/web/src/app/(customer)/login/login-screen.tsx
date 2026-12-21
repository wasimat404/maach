"use client";

import * as React from "react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";

import { SignInForm } from "@/components/sign-in-form";
import { Card } from "@/components/ui/card";
import { Water } from "@/components/water";
import { useSession } from "@/lib/use-session";

/**
 * Where to go after signing in. Only a path on this site is accepted, so a
 * crafted link cannot bounce a freshly signed-in user to another origin.
 */
function safeNext(raw: string | null): string {
  if (raw && raw.startsWith("/") && !raw.startsWith("//") && !raw.includes("\\")) {
    return raw;
  }
  return "/";
}

function LoginScreen() {
  const router = useRouter();
  const next = safeNext(useSearchParams().get("next"));
  const session = useSession();

  // Someone who is already signed in has no use for this screen.
  React.useEffect(() => {
    if (session.status === "signed-in") {
      router.replace(next);
    }
  }, [session.status, next, router]);

  return (
    <main className="min-h-dvh pb-8">
      <Water className="rounded-b-sheet px-gutter pb-20 pt-5">
        <Link
          href="/"
          className="inline-flex min-h-11 items-center rounded-button text-xl font-heading tracking-[0.18em] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-on-primary"
        >
          MAACH
        </Link>
        <div className="animate-rise">
          <h1 className="mt-10 text-2xl leading-tight">Sign in</h1>
          <p className="mt-3 max-w-[32ch] text-sm text-on-primary/80">
            Enter your mobile number and we will text you a 6-digit code.
          </p>
        </div>
      </Water>

      <div className="relative -mt-10 px-gutter">
        <Card className="animate-rise shadow-float">
          {session.status === "signed-out" ? (
            <SignInForm role="customer" onSignedIn={() => router.replace(next)} />
          ) : (
            <p className="text-sm text-text-secondary" aria-live="polite">
              {session.status === "loading" ? "Checking your session…" : "You are signed in. Taking you back…"}
            </p>
          )}
        </Card>
      </div>
    </main>
  );
}

export { LoginScreen };
