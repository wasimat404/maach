"use client";

import * as React from "react";
import { useRouter, useSearchParams } from "next/navigation";

import { SignInForm } from "@/components/sign-in-form";
import { Card } from "@/components/ui/card";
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
    <main className="flex min-h-dvh flex-col px-gutter pb-8 pt-12">
      <header>
        <p className="text-sm font-heading text-primary">MAACH</p>
        <h1 className="mt-2 text-2xl text-text">Sign in</h1>
        <p className="mt-1 text-sm text-text-secondary">
          Enter your mobile number and we will text you a 6-digit code.
        </p>
      </header>

      <Card className="mt-6">
        {session.status === "signed-out" ? (
          <SignInForm role="customer" onSignedIn={() => router.replace(next)} />
        ) : (
          <p className="text-sm text-text-secondary" aria-live="polite">
            {session.status === "loading" ? "Checking your session…" : "You are signed in. Taking you back…"}
          </p>
        )}
      </Card>
    </main>
  );
}

export { LoginScreen };
