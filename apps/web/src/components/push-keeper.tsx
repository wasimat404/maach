"use client";

import * as React from "react";

import { confirmPush } from "@/lib/push";
import { useSession } from "@/lib/use-session";

/**
 * Renders nothing. When a signed-in session starts in a browser that has
 * notifications switched on, it tells the API the browser is still there.
 */
function PushKeeper() {
  const session = useSession();
  const signedIn = session.status === "signed-in";
  React.useEffect(() => {
    if (signedIn) {
      void confirmPush().catch(() => undefined);
    }
  }, [signedIn]);
  return null;
}

export { PushKeeper };
