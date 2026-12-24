"use client";

import * as React from "react";
import { usePathname, useRouter } from "next/navigation";
import { Bell, CalendarClock, ChevronRight, Heart, MapPin, ReceiptIndianRupee, type LucideIcon } from "lucide-react";

import { UnreadBadge, useUnreadCount } from "@/components/account-link";
import { InstallSetting } from "@/components/install-setting";
import { LanguageSetting } from "@/components/language-setting";
import { ListSkeleton } from "@/components/list-skeleton";
import { PushSetting } from "@/components/push-setting";
import { ThemeSetting } from "@/components/theme-setting";
import { TopBar } from "@/components/top-bar";
import { Button } from "@/components/ui/button";
import { CardLink } from "@/components/ui/card";
import { useT } from "@/lib/i18n/provider";
import { stagger } from "@/lib/motion";
import { signOut } from "@/lib/sign-out";
import { useSession } from "@/lib/use-session";

interface Row {
  href: string;
  icon: LucideIcon;
  /** Which of the rows in the dictionary this one is. */
  name: "orders" | "regular" | "saved" | "notifications" | "addresses";
}

const ROWS: readonly Row[] = [
  { href: "/orders", icon: ReceiptIndianRupee, name: "orders" },
  { href: "/account/regular", icon: CalendarClock, name: "regular" },
  { href: "/account/saved", icon: Heart, name: "saved" },
  { href: "/notifications", icon: Bell, name: "notifications" },
  { href: "/account/addresses", icon: MapPin, name: "addresses" },
];

/** The signed-in customer's own corner: what they keep here, and the way out. */
function AccountScreen() {
  const session = useSession();
  const router = useRouter();
  const pathname = usePathname();
  const unread = useUnreadCount();
  const words = useT();
  const t = words.account;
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
      setSignOutError(words.errors.signOutFailed);
    } finally {
      setSigningOut(false);
    }
  };

  return (
    <main className="pb-10">
      <TopBar
        title={t.title}
        subtitle={
          session.status === "signed-in" ? t.signedInAs(session.user.phone ?? session.user.email ?? "") : undefined
        }
        back={{ href: "/", label: t.back }}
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
                        {t.rows[row.name].title}
                        {row.href === "/notifications" ? <UnreadBadge count={unread} /> : null}
                      </span>
                      <span className="block text-sm text-text-secondary">{t.rows[row.name].subtitle}</span>
                    </span>
                    <ChevronRight className="size-5 shrink-0 text-text-muted" aria-hidden="true" />
                  </CardLink>
                </li>
              ))}
            </ul>
            <PushSetting />
            <InstallSetting />
            <LanguageSetting />
            <ThemeSetting />
            <Button variant="secondary" fullWidth className="mt-6" disabled={signingOut} onClick={() => void leave()}>
              {signingOut ? t.signingOut : t.signOut}
            </Button>
            {signOutError ? (
              <p role="alert" className="mt-3 text-center text-sm text-danger">
                {signOutError}
              </p>
            ) : null}
          </>
        ) : (
          <ListSkeleton label={words.chrome.loading} />
        )}
      </div>
    </main>
  );
}

export { AccountScreen };
