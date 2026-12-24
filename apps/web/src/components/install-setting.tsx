"use client";

import * as React from "react";
import { Download } from "lucide-react";

import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { haptic } from "@/lib/haptics";
import { useT } from "@/lib/i18n/provider";
import { canInstall, cannotInstall, install, subscribeToInstallOffer } from "@/lib/install";

/**
 * "Put MAACH on your home screen", on the account screen. It is there only
 * while the browser is offering to install the app: not on a browser that
 * cannot, and not once it has been installed.
 */
function InstallSetting() {
  const offered = React.useSyncExternalStore(subscribeToInstallOffer, canInstall, cannotInstall);
  const t = useT().account.install;
  if (!offered) {
    return null;
  }
  return (
    <Card elevation="raised" className="mt-card-gap animate-rise">
      <div className="flex items-start gap-4">
        <span className="flex size-10 shrink-0 items-center justify-center rounded-chip bg-primary-soft text-primary">
          <Download className="size-5" aria-hidden="true" />
        </span>
        <div className="min-w-0 flex-1">
          <h2 className="font-heading text-text">{t.heading}</h2>
          <p className="mt-1 text-sm text-text-secondary">{t.line}</p>
          <Button
            variant="secondary"
            size="sm"
            className="mt-3"
            onClick={() => {
              haptic("tap");
              void install();
            }}
          >
            {t.action}
          </Button>
        </div>
      </div>
    </Card>
  );
}

export { InstallSetting };
