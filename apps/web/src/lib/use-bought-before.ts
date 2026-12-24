"use client";

import * as React from "react";
import type { Schemas } from "@maach/api-client";

import { api } from "@/lib/api";
import { useSession } from "@/lib/use-session";

type BoughtBefore = Schemas["BoughtBefore"];

/**
 * What the signed-in customer has had delivered before, one entry per fish,
 * most recent first. Empty for a visitor, for someone who has bought nothing,
 * and until the answer is in: "buy again" is a row that appears when there is
 * something to put in it, never a space held open for it.
 */
export function useBoughtBefore(): BoughtBefore[] {
  const session = useSession();
  const who = session.status === "signed-in" ? session.user.id : null;
  const [bought, setBought] = React.useState<{ who: string; items: BoughtBefore[] } | null>(null);

  React.useEffect(() => {
    if (!who) {
      return;
    }
    let cancelled = false;
    api
      .GET("/v1/orders/bought-before")
      .then(({ data }) => {
        if (data && !cancelled) {
          setBought({ who, items: data.items });
        }
      })
      // A row that does not appear is the whole cost of this failing.
      .catch(() => undefined);
    return () => {
      cancelled = true;
    };
  }, [who]);

  // What one person bought is not shown to the next to sign in on this phone.
  return bought && bought.who === who ? bought.items : [];
}
