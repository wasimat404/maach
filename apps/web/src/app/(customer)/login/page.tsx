import type { Metadata } from "next";
import { Suspense } from "react";

import { requestMessages } from "@/lib/i18n/server";

import { LoginScreen } from "./login-screen";

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await requestMessages()).pages.signIn };
}

export default function LoginPage() {
  // LoginScreen reads ?next= from the URL, which is only known in the browser.
  return (
    <Suspense>
      <LoginScreen />
    </Suspense>
  );
}
