"use client";

import * as React from "react";
import { Wifi, WifiOff } from "lucide-react";

import { useOnline } from "@/lib/connection";
import { useT } from "@/lib/i18n/provider";

/** How long "Back online" stays up. Long enough to read, not long enough to be in the way. */
const BACK_FOR_MS = 2500;

/**
 * Says so when the phone has no connection, for as long as it has none, and
 * says "Back online" for a moment when it returns. Without it a screen that
 * stops changing looks like a broken app; with it, it looks like a tunnel.
 *
 * It sits over the top of every screen and takes no presses, so whatever is
 * under it can still be used: the cart, a list already loaded, an order.
 */
function ConnectionNotice() {
  const t = useT().chrome.connection;
  const online = useOnline();
  const [back, setBack] = React.useState(false);
  // Whether there has been a spell without a connection since the last
  // "Back online": nothing is said to someone who simply arrives online.
  const wasOffline = React.useRef(false);

  React.useEffect(() => {
    if (!online) {
      wasOffline.current = true;
      return;
    }
    if (!wasOffline.current) {
      return;
    }
    wasOffline.current = false;
    setBack(true);
    const timer = window.setTimeout(() => setBack(false), BACK_FOR_MS);
    return () => window.clearTimeout(timer);
  }, [online]);

  return (
    // Always on the page, so that a screen reader hears the words arrive.
    <div
      role="status"
      aria-live="polite"
      className="pointer-events-none fixed inset-x-0 top-0 z-50 flex justify-center px-4 pt-[max(0.5rem,env(safe-area-inset-top))] print:hidden"
    >
      {!online ? (
        <p className="inline-flex animate-rise items-center gap-2 rounded-chip bg-ink px-4 py-2 text-xs font-heading text-on-primary shadow-raised">
          <WifiOff className="size-4 shrink-0" aria-hidden="true" />
          {t.offline}
        </p>
      ) : back ? (
        <p className="inline-flex animate-rise items-center gap-2 rounded-chip bg-success px-4 py-2 text-xs font-heading text-on-primary shadow-raised">
          <Wifi className="size-4 shrink-0" aria-hidden="true" />
          {t.back}
        </p>
      ) : null}
    </div>
  );
}

export { ConnectionNotice };
