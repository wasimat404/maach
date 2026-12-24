import type { Metadata } from "next";
import { Suspense } from "react";

import { requestMessages } from "@/lib/i18n/server";

import { StoreLoginScreen } from "./login-screen";

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await requestMessages()).store.signIn.title };
}

export default function StoreLoginPage() {
  // The screen reads ?next= from the URL, which is only known in the browser.
  return (
    <Suspense>
      <StoreLoginScreen />
    </Suspense>
  );
}
