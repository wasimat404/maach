"use client";

import * as React from "react";

import { watchForInstallOffer } from "@/lib/install";

/**
 * Renders nothing. As the app starts it registers the service worker, which
 * is what shows a page of our own when there is no connection (and, for those
 * who switch them on, the notifications of their orders), and starts keeping
 * the browser's offer to install the app.
 */
function AppKeeper() {
  React.useEffect(() => {
    watchForInstallOffer();
    if ("serviceWorker" in navigator) {
      // A failure costs the offline page and nothing else; there is nobody to tell.
      void navigator.serviceWorker.register("/sw.js").catch(() => undefined);
    }
  }, []);
  return null;
}

export { AppKeeper };
