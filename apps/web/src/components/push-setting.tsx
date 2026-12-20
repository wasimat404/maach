"use client";

import * as React from "react";
import { BellRing } from "lucide-react";

import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { disablePush, enablePush, pushState, type PushState } from "@/lib/push";

const EXPLANATION: Record<Exclude<PushState, "unavailable">, string> = {
  on: "This device shows a notification at each step of your orders, even when MAACH is closed.",
  off: "Get a notification on this device at each step of your orders, even when MAACH is closed.",
  blocked: "Notifications are blocked for MAACH in this browser. Allow them in the browser's site settings, then come back here.",
  unsupported: "This browser cannot show notifications from websites.",
};

/**
 * Switches order notifications on or off for this browser. It shows nothing
 * until it knows where things stand, and nothing at all when the API sends no
 * push.
 */
function PushSetting() {
  const [state, setState] = React.useState<PushState | null>(null);
  const [busy, setBusy] = React.useState(false);
  const [failed, setFailed] = React.useState(false);

  React.useEffect(() => {
    let cancelled = false;
    pushState()
      .then((s) => {
        if (!cancelled) {
          setState(s);
        }
      })
      .catch(() => undefined);
    return () => {
      cancelled = true;
    };
  }, []);

  if (state === null || state === "unavailable") {
    return null;
  }

  const change = async () => {
    setBusy(true);
    setFailed(false);
    try {
      if (state === "on") {
        await disablePush();
        setState("off");
      } else {
        setState(await enablePush());
      }
    } catch {
      setFailed(true);
      setState(await pushState().catch(() => state));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Card elevation="raised" className="mt-card-gap">
      <div className="flex items-start gap-4">
        <span className="flex size-10 shrink-0 items-center justify-center rounded-chip bg-primary-soft text-primary">
          <BellRing className="size-5" aria-hidden="true" />
        </span>
        <div className="min-w-0 flex-1">
          <h2 className="font-heading text-text">Order alerts on this device</h2>
          <p className="mt-1 text-sm text-text-secondary">{EXPLANATION[state]}</p>
          {failed ? (
            <p role="alert" className="mt-2 text-sm text-danger">
              Could not change this just now. Try again.
            </p>
          ) : null}
          {state === "on" || state === "off" ? (
            <Button variant="secondary" size="sm" className="mt-3" disabled={busy} onClick={() => void change()}>
              {state === "on" ? "Turn off" : "Turn on"}
            </Button>
          ) : null}
        </div>
      </div>
    </Card>
  );
}

export { PushSetting };
