"use client";

import * as React from "react";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { Store } from "lucide-react";

import { StoreTabBar } from "@/components/store-tab-bar";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { api, describeError } from "@/lib/api";
import { useAgainWhenOnline } from "@/lib/connection";
import { useT } from "@/lib/i18n/provider";
import { signOut } from "@/lib/sign-out";
import { StoreContext, type StoreProfile } from "@/lib/store";
import { useSession } from "@/lib/use-session";

type Loaded =
  | { status: "loading" }
  | { status: "failed"; message: string }
  | { status: "none" }
  | { status: "ready"; shop: StoreProfile };

/**
 * Keeps the shop's screens to a shopkeeper whose shop is approved, and gives
 * those screens the shop. Anyone else is told where they stand: signed out
 * (sent to sign in), a customer's account, no shop on the number, a shop still
 * being checked, one that was turned down, one that is suspended.
 *
 * This is for the person holding the phone, not the security boundary: every
 * /v1/vendor endpoint checks the role and the shop's standing itself.
 */
function StoreGate({ children }: Readonly<{ children: React.ReactNode }>) {
  const router = useRouter();
  const pathname = usePathname();
  const session = useSession();
  const words = useT();
  const t = words.store.gate;
  const errors = words.errors;
  const [loaded, setLoaded] = React.useState<Loaded>({ status: "loading" });
  const [leaving, setLeaving] = React.useState(false);
  const [leaveError, setLeaveError] = React.useState<string | null>(null);

  React.useEffect(() => {
    if (session.status === "signed-out") {
      router.replace(`/vendor/login?next=${encodeURIComponent(pathname)}`);
    }
  }, [session.status, router, pathname]);

  const isShopkeeper = session.status === "signed-in" && session.user.role === "vendor";
  const load = React.useCallback(async () => {
    try {
      const { data, error, response } = await api.GET("/v1/vendor/profile");
      if (data) {
        setLoaded({ status: "ready", shop: data });
      } else if (response.status === 404) {
        setLoaded({ status: "none" });
      } else {
        setLoaded({ status: "failed", message: describeError(error, response, errors) });
      }
    } catch {
      setLoaded({ status: "failed", message: errors.network });
    }
  }, [errors]);
  React.useEffect(() => {
    if (isShopkeeper) {
      void load();
    }
  }, [isShopkeeper, load]);
  useAgainWhenOnline(isShopkeeper && loaded.status === "failed", () => void load());

  const store = React.useMemo(
    () => (loaded.status === "ready" ? { shop: loaded.shop, setShop: (shop: StoreProfile) => setLoaded({ status: "ready", shop }) } : null),
    [loaded],
  );

  const leave = async () => {
    setLeaving(true);
    setLeaveError(null);
    try {
      await signOut();
    } catch {
      // The session must not be shown as ended when the API never heard.
      setLeaveError(errors.network);
    } finally {
      setLeaving(false);
    }
  };

  if (session.status !== "signed-in" || (isShopkeeper && loaded.status === "loading")) {
    return (
      <p className="px-gutter pt-12 text-sm text-text-secondary" aria-live="polite">
        {t.checking}
      </p>
    );
  }

  if (store && store.shop.status === "approved") {
    return (
      <StoreContext.Provider value={store}>
        {children}
        <StoreTabBar />
      </StoreContext.Provider>
    );
  }

  // Everything else is one card saying why the shop's screens are not here.
  let title: string;
  let body: string;
  let more: string | null = null;
  let retry = false;
  // What leads on to the registration screen, for those it can do something for.
  let onward: string | null = null;
  if (!isShopkeeper) {
    ({ title, body } = t.notAShop);
  } else if (loaded.status === "failed") {
    title = t.failed;
    body = loaded.message;
    retry = true;
  } else if (loaded.status === "ready" && loaded.shop.status !== "approved") {
    const standing = loaded.shop.status;
    ({ title, body } = t[standing]);
    if (standing === "rejected") {
      onward = t.correct;
      if (loaded.shop.rejected_reason) {
        more = t.rejected.reason(loaded.shop.rejected_reason);
      }
    } else if (standing !== "suspended") {
      onward = t.documents;
    }
  } else {
    ({ title, body } = t.notRegistered);
    onward = t.register;
  }

  return (
    <main className="px-gutter pb-10 pt-12">
      <p className="text-sm font-heading text-primary">{words.store.brand}</p>
      <Card elevation="raised" className="mt-6">
        <span className="flex size-14 items-center justify-center rounded-chip bg-primary-soft text-primary">
          <Store className="size-7" aria-hidden="true" />
        </span>
        <h1 className="mt-4 text-xl text-text">{title}</h1>
        <p className="mt-2 text-sm text-text-secondary">{body}</p>
        {more ? <p className="mt-3 rounded-card bg-warning-soft p-3 text-sm text-warning">{more}</p> : null}
        {leaveError ? (
          <p role="alert" className="mt-3 text-sm text-danger">
            {leaveError}
          </p>
        ) : null}
        <div className="mt-5 flex flex-wrap gap-3">
          {retry ? <Button onClick={() => void load()}>{words.chrome.tryAgain}</Button> : null}
          {onward ? (
            <Button asChild>
              <Link href="/vendor/register">{onward}</Link>
            </Button>
          ) : null}
          <Button variant="secondary" disabled={leaving} onClick={() => void leave()}>
            {t.signOut}
          </Button>
        </div>
      </Card>
    </main>
  );
}

export { StoreGate };
