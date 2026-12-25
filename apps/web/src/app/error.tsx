"use client";

import * as React from "react";
import Link from "next/link";

import { Button } from "@/components/ui/button";
import { useT } from "@/lib/i18n/provider";

/**
 * What is shown in place of a screen that threw while it was being drawn.
 *
 * Without this file Next.js shows its own page for the purpose: white, in
 * English, with no way back but the browser's. The usual cause is not a bug
 * so much as a gap in time: the API has learned an order status or a kind of
 * fish that the copy of the app on this phone, installed weeks ago, has no
 * word for. The person has lost nothing, and is told so in their language,
 * with the two things worth trying.
 */
export default function ScreenError({ error, reset }: { error: Error & { digest?: string }; reset: () => void }) {
  const t = useT().chrome;
  React.useEffect(() => {
    // For whoever is debugging on the phone; nothing is sent anywhere.
    console.error(error);
  }, [error]);
  return (
    <main className="flex min-h-dvh flex-col items-center justify-center px-gutter text-center">
      <h1 className="font-heading text-xl text-text">{t.broken.title}</h1>
      <p className="mt-3 max-w-sm text-sm text-text-secondary">{t.broken.body}</p>
      <Button className="mt-6" onClick={reset}>
        {t.tryAgain}
      </Button>
      <Button asChild variant="ghost" className="mt-2">
        <Link href="/">{t.broken.home}</Link>
      </Button>
    </main>
  );
}
