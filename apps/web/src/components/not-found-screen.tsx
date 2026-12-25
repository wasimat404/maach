"use client";

import Link from "next/link";

import { Button } from "@/components/ui/button";
import { useT } from "@/lib/i18n/provider";

/** The words of the "nothing here" page, in the reader's language. */
function NotFoundScreen() {
  const t = useT().chrome;
  return (
    <main className="flex min-h-dvh flex-col items-center justify-center px-gutter text-center">
      <h1 className="font-heading text-xl text-text">{t.notFound.title}</h1>
      <p className="mt-3 max-w-sm text-sm text-text-secondary">{t.notFound.body}</p>
      <Button asChild className="mt-6">
        <Link href="/">{t.broken.home}</Link>
      </Button>
    </main>
  );
}

export { NotFoundScreen };
