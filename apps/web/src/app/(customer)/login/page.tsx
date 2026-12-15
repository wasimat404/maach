import type { Metadata } from "next";
import { Suspense } from "react";

import { LoginScreen } from "./login-screen";

export const metadata: Metadata = { title: "Sign in" };

export default function LoginPage() {
  // LoginScreen reads ?next= from the URL, which is only known in the browser.
  return (
    <Suspense>
      <LoginScreen />
    </Suspense>
  );
}
