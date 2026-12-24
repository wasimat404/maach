"use client";

import * as React from "react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";

import { SignInForm } from "@/components/sign-in-form";
import { Card } from "@/components/ui/card";
import { Water } from "@/components/water";
import { useT } from "@/lib/i18n/provider";
import { safeNext } from "@/lib/safe-next";
import { useSession } from "@/lib/use-session";

/** Where a shopkeeper lands when the link that brought them named nowhere in the shop's app. */
const STORE_HOME = "/vendor";

/**
 * Sign-in for a shop. It is the customer's sign-in with one difference that
 * matters: a number signing in here for the first time becomes a shop's
 * account, not a customer's.
 */
function StoreLoginScreen() {
  const router = useRouter();
  const asked = safeNext(useSearchParams().get("next"));
  // Only somewhere inside the shop's app; a link to the shop front does not belong after this sign-in.
  const next = asked.startsWith("/vendor") && !asked.startsWith("/vendor/login") ? asked : STORE_HOME;
  const session = useSession();
  const words = useT();
  const t = words.store.signIn;

  // Someone who is already signed in has no use for this screen.
  React.useEffect(() => {
    if (session.status === "signed-in") {
      router.replace(next);
    }
  }, [session.status, next, router]);

  return (
    <main className="min-h-dvh pb-8">
      <Water className="rounded-b-sheet px-gutter pb-20 pt-5">
        <p className="inline-flex min-h-11 items-center text-sm font-heading uppercase tracking-[0.14em]">{words.store.brand}</p>
        <div className="animate-rise">
          <h1 className="mt-10 text-2xl leading-tight">{t.title}</h1>
          <p className="mt-3 max-w-[34ch] text-sm text-on-primary/80">{t.intro}</p>
        </div>
      </Water>

      <div className="relative -mt-10 px-gutter">
        <Card className="animate-rise shadow-float">
          {session.status === "signed-out" ? (
            <SignInForm role="vendor" onSignedIn={() => router.replace(next)} />
          ) : (
            <p className="text-sm text-text-secondary" aria-live="polite">
              {session.status === "loading" ? words.signIn.checking : words.signIn.signedIn}
            </p>
          )}
        </Card>
        <p className="mt-6 text-center text-sm">
          <Link href="/" className="font-heading text-primary">
            {t.customers}
          </Link>
        </p>
      </div>
    </main>
  );
}

export { StoreLoginScreen };
