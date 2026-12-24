"use client";

import * as React from "react";
import type { Schemas } from "@maach/api-client";

import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogTitle } from "@/components/ui/dialog";
import { Textarea } from "@/components/ui/textarea";
import { useT } from "@/lib/i18n/provider";
import { decline, type Outcome } from "@/lib/store-order-actions";

type Order = Schemas["Order"];

/** The longest reason the API takes. */
const MAX_REASON_LENGTH = 200;

interface StoreDeclineProps {
  /** The order being declined, or null while nothing is. */
  order: Order | null;
  onClose: () => void;
  /** What came of it, for the screen that asked: the declined order, or an order that had moved on. */
  onDone: (outcome: Outcome) => void;
}

/**
 * Asks a shop why it cannot take an order, and declines it. A reason is
 * required because the customer is told it: "sold out of rohu this morning"
 * sends them to another shop; silence sends them away from the app.
 */
function StoreDecline({ order, onClose, onDone }: StoreDeclineProps) {
  const words = useT();
  const t = words.store.orders;
  const [reason, setReason] = React.useState("");
  const [busy, setBusy] = React.useState(false);
  const [error, setError] = React.useState<string | null>(null);

  const send = async () => {
    if (!order) {
      return;
    }
    setBusy(true);
    setError(null);
    const outcome = await decline(order.id, reason.trim(), words.errors);
    setBusy(false);
    if ("order" in outcome || outcome.moved) {
      setReason("");
      onDone(outcome);
    } else {
      setError(outcome.refused);
    }
  };

  return (
    <Dialog open={order !== null} onOpenChange={(next) => (next || busy ? undefined : onClose())}>
      <DialogContent>
        <form
          onSubmit={(event) => {
            event.preventDefault();
            if (reason.trim() && !busy) {
              void send();
            }
          }}
        >
          <DialogTitle>{order ? t.declineTitle(order.number) : ""}</DialogTitle>
          <DialogDescription>{t.declineBody}</DialogDescription>
          <label htmlFor="decline-reason" className="mt-4 block text-sm font-heading text-text">
            {t.declineReason}
          </label>
          <Textarea id="decline-reason" className="mt-2" rows={2} maxLength={MAX_REASON_LENGTH} value={reason} onChange={(event) => setReason(event.target.value)} />
          {error ? (
            <p role="alert" className="mt-3 rounded-card bg-danger-soft p-3 text-sm text-danger">
              {error}
            </p>
          ) : null}
          <DialogFooter>
            <Button type="button" variant="secondary" disabled={busy} onClick={onClose}>
              {t.keep}
            </Button>
            <Button type="submit" variant="destructive" disabled={!reason.trim() || busy}>
              {t.declineConfirm}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

export { StoreDecline };
