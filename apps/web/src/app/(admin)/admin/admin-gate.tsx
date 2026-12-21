"use client";

import * as React from "react";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";

import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { SIGN_OUT_FAILED } from "@/lib/api";
import { signOut } from "@/lib/sign-out";
import { useSession } from "@/lib/use-session";
import { cn } from "@/lib/utils";

const SECTIONS = [
  { href: "/admin", label: "Stores" },
  { href: "/admin/orders", label: "Orders" },
  { href: "/admin/fish", label: "Catalogue" },
];

// Keeps the admin screens to signed-in admins. This is a convenience for the
// person at the keyboard, not the security boundary: every /v1/admin endpoint
// checks the role itself.
function AdminGate({ children }: Readonly<{ children: React.ReactNode }>) {
  const router = useRouter();
  const pathname = usePathname();
  const session = useSession();

  // Sign-in returns the admin to the screen they asked for, not always the first one.
  React.useEffect(() => {
    if (session.status === "signed-out") {
      router.replace(`/login?next=${encodeURIComponent(pathname)}`);
    }
  }, [session.status, router, pathname]);

  // An admin's session must not be shown as ended when the API never heard.
  const [signOutError, setSignOutError] = React.useState<string | null>(null);
  const leave = async () => {
    setSignOutError(null);
    try {
      await signOut();
    } catch {
      setSignOutError(SIGN_OUT_FAILED);
    }
  };

  if (session.status !== "signed-in") {
    return (
      <p className="text-sm text-text-secondary" aria-live="polite">
        {session.status === "loading" ? "Checking your session…" : "Taking you to sign in…"}
      </p>
    );
  }

  const header = (
    <header className="mb-8 flex flex-wrap items-center justify-between gap-4">
      <div className="flex flex-wrap items-center gap-x-6 gap-y-2">
        <p className="text-sm font-heading text-primary">MAACH Admin</p>
        {session.user.role === "admin" ? (
          <nav aria-label="Admin sections" className="flex gap-1">
            {SECTIONS.map((section) => {
              const current = pathname === section.href;
              return (
                <Link
                  key={section.href}
                  href={section.href}
                  aria-current={current ? "page" : undefined}
                  className={cn(
                    "rounded-chip px-4 py-2 text-sm font-heading transition-colors",
                    current ? "bg-primary-soft text-primary" : "text-text-secondary hover:bg-primary-soft",
                  )}
                >
                  {section.label}
                </Link>
              );
            })}
          </nav>
        ) : null}
      </div>
      <div className="flex items-center gap-4">
        <span className="text-sm text-text-secondary">{session.user.phone ?? session.user.email}</span>
        {signOutError ? (
          <span role="alert" className="text-sm text-danger">
            {signOutError}
          </span>
        ) : null}
        <Button variant="secondary" size="sm" onClick={() => void leave()}>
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
