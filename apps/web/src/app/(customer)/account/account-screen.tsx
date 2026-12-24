"use client";

import * as React from "react";
import { usePathname, useRouter } from "next/navigation";
import { Bell, ChevronRight, Heart, MapPin, ReceiptIndianRupee, type LucideIcon } from "lucide-react";

import { UnreadBadge, useUnreadCount } from "@/components/account-link";
import { ListSkeleton } from "@/components/list-skeleton";
import { PushSetting } from "@/components/push-setting";
import { ThemeSetting } from "@/components/theme-setting";
import { TopBar } from "@/components/top-bar";
import { Button } from "@/components/ui/button";
import { CardLink } from "@/components/ui/card";
import { stagger } from "@/lib/motion";
import { SIGN_OUT_FAILED } from "@/lib/api";
import { signOut } from "@/lib/sign-out";
import { useSession } from "@/lib/use-session";

interface Row {
  href: string;
  icon: LucideIcon;
  title: string;
  subtitle: string;
}

const ROWS: readonly Row[] = [
  { href: "/orders", icon: ReceiptIndianRupee, title: "Orders", subtitle: "Track an order or look back at old ones" },
  { href: "/account/saved", icon: Heart, title: "Saved", subtitle: "Your wish list and favourite shops" },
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

  const [signingOut, setSigningOut] = React.useState(false);
  const [signOutError, setSignOutError] = React.useState<string | null>(null);

  const leave = async () => {
    leaving.current = true;
    setSigningOut(true);
    setSignOutError(null);
    try {
      await signOut();
    } catch {
      // The API was not told, so the session is still alive. Saying otherwise
      // would leave it open for whoever picks this phone up next.
      leaving.current = false;
      setSignOutError(SIGN_OUT_FAILED);
    } finally {
      setSigningOut(false);
    }
  };

  return (
    <main className="pb-10">
      <TopBar
        title="Your account"
        subtitle={
          session.status === "signed-in" ? `Signed in as ${session.user.phone ?? session.user.email}` : undefined
        }
        back={{ href: "/", label: "All shops" }}
      />

      <div className="px-gutter pt-5">
        {session.status === "signed-in" ? (
          <>
            <ul className="grid gap-card-gap">
              {ROWS.map((row, index) => (
                <li key={row.href} className="animate-rise" style={stagger(index)}>
                  <CardLink href={row.href} className="flex items-center gap-4">
                    <span className="flex size-11 shrink-0 items-center justify-center rounded-chip bg-primary-soft text-primary">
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
                  </CardLink>
                </li>
              ))}
            </ul>
            <PushSetting />
            <ThemeSetting />
            <Button variant="secondary" fullWidth className="mt-6" disabled={signingOut} onClick={() => void leave()}>
              {signingOut ? "Signing out…" : "Sign out"}
            </Button>
            {signOutError ? (
              <p role="alert" className="mt-3 text-center text-sm text-danger">
                {signOutError}
              </p>
            ) : null}
          </>
        ) : (
          <ListSkeleton label="Loading…" />
        )}
      </div>
    </main>
  );
}

export { AccountScreen };
