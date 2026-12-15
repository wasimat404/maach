"use client";

import * as React from "react";
import { useRouter } from "next/navigation";

import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { signOut } from "@/lib/api";
import { useSession } from "@/lib/use-session";

// Keeps the admin screens to signed-in admins. This is a convenience for the
// person at the keyboard, not the security boundary: every /v1/admin endpoint
// checks the role itself.
function AdminGate({ children }: Readonly<{ children: React.ReactNode }>) {
  const router = useRouter();
  const session = useSession();

  React.useEffect(() => {
    if (session.status === "signed-out") {
      router.replace("/login?next=/admin");
    }
  }, [session.status, router]);

  if (session.status !== "signed-in") {
    return (
      <p className="text-sm text-text-secondary" aria-live="polite">
        {session.status === "loading" ? "Checking your session…" : "Taking you to sign in…"}
      </p>
    );
  }

  const header = (
    <header className="mb-8 flex items-center justify-between gap-4">
      <p className="text-sm font-heading text-primary">MAACH Admin</p>
      <div className="flex items-center gap-4">
        <span className="text-sm text-text-secondary">{session.user.phone ?? session.user.email}</span>
        <Button variant="secondary" size="sm" onClick={() => void signOut()}>
          Sign out
        </Button>
      </div>
    </header>
  );

  if (session.user.role !== "admin") {
    return (
      <>
        {header}
        <Card>
          <h1 className="text-xl text-text">No admin access</h1>
          <p className="mt-2 text-sm text-text-secondary">
            This account is not an administrator. Sign out and sign in with an admin number.
          </p>
        </Card>
      </>
    );
  }

  return (
    <>
      {header}
      {children}
    </>
  );
}

export { AdminGate };
