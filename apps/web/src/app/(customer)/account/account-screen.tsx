"use client";

import * as React from "react";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { ArrowLeft, Bell, ChevronRight, MapPin, Receipt, type LucideIcon } from "lucide-react";

import { UnreadBadge, useUnreadCount } from "@/components/account-link";
import { PushSetting } from "@/components/push-setting";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { signOut } from "@/lib/sign-out";
import { useSession } from "@/lib/use-session";

interface Row {
  href: string;
  icon: LucideIcon;
  title: string;
  subtitle: string;
}

const ROWS: readonly Row[] = [
  { href: "/orders", icon: Receipt, title: "Orders", subtitle: "Track an order or look back at old ones" },
  { href: "/notifications", icon: Bell, title: "Notifications", subtitle: "News of your orders" },
  { href: "/account/addresses", icon: MapPin, title: "Addresses", subtitle: "Where your fish is delivered" },
];

/** The signed-in customer's own corner: what they keep here, and the way out. */
function AccountScreen() {
  const session = useSession();
  const router = useRouter();
  const pathname = usePathname();
  const unread = useUnreadCount();
  // Set when the person presses "Sign out", so that being signed out sends
  // them home and not to the sign-in screen with a way back here.
  const leaving = React.useRef(false);

  React.useEffect(() => {
    if (session.status === "signed-out") {
      router.replace(leaving.current ? "/" : `/login?next=${encodeURIComponent(pathname)}`);
    }
  }, [session.status, router, pathname]);

  const leave = () => {
    leaving.current = true;
    void signOut();
  };

  return (
    <main className="px-gutter pb-10 pt-6">
      <Link href="/" className="inline-flex items-center gap-2 text-sm font-heading text-primary">
        <ArrowLeft className="size-4" aria-hidden="true" />
        All shops
      </Link>
      <h1 className="mt-6 text-2xl text-text">Your account</h1>

      {session.status === "signed-in" ? (
        <>
          <p className="mt-1 text-sm text-text-secondary">Signed in as {session.user.phone ?? session.user.email}</p>
          <ul className="mt-6 grid gap-card-gap">
            {ROWS.map((row) => (
              <li key={row.href}>
                <Link
                  href={row.href}
                  className="block rounded-card focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                >
                  <Card className="flex items-center gap-4 transition-colors hover:border-primary">
                    <span className="flex size-10 shrink-0 items-center justify-center rounded-chip bg-primary-soft text-primary">
                      <row.icon className="size-5" aria-hidden="true" />
                    </span>
                    <span className="min-w-0 flex-1">
                      <span className="flex items-center gap-2 font-heading text-text">
                        {row.title}
                        {row.href === "/notifications" ? <UnreadBadge count={unread} /> : null}
                      </span>
                      <span className="block text-sm text-text-secondary">{row.subtitle}</span>
                    </span>
                    <ChevronRight className="size-5 shrink-0 text-text-muted" aria-hidden="true" />
                  </Card>
                </Link>
              </li>
            ))}
          </ul>
          <PushSetting />
          <Button variant="secondary" fullWidth className="mt-6" onClick={leave}>
            Sign out
          </Button>
        </>
      ) : (
        <p className="mt-6 text-sm text-text-secondary" aria-live="polite">
          Loading…
        </p>
      )}
    </main>
  );
}

export { AccountScreen };
