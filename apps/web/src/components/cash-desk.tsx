"use client";

import * as React from "react";
import type { Schemas } from "@maach/api-client";

import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { cashEntry } from "@/lib/cash";
import { rupees } from "@/lib/format";
import { useFormat, useT } from "@/lib/i18n/provider";
import { recordCash, type Outcome } from "@/lib/store-order-actions";

type Order = Schemas["Order"];

/** The longest note the API keeps. */
const MAX_NOTE_LENGTH = 300;

interface CashDeskProps {
  order: Order;
  /** What came of recording it, for the screen that shows the order. */
  onDone: (outcome: Outcome) => void;
}

/**
 * Where a shop says how much cash it took for a delivered order.
 *
 * Delivered and paid are two things: the customer may have paid less, or
 * nothing. So the shop is asked, and answers by pressing a button that names
 * the amount, never by leaving a switch as it was. The usual answer, the whole
 * bill, is one press. Anything less needs the reason, which the customer and
 * MAACH support both see.
 *
 * The API keeps the first answer, so pressing again after a dropped
 * connection cannot record the cash twice; the screen says so when a press
 * fails, because a shopkeeper who is not sure will otherwise not press again.
 */
function CashDesk({ order, onDone }: CashDeskProps) {
  const words = useT();
  const t = words.store.orders.cashDesk;
  const f = useFormat();
  const [other, setOther] = React.useState(false);
  const [amount, setAmount] = React.useState("");
  const [note, setNote] = React.useState("");
  const [busy, setBusy] = React.useState(false);
  const [problem, setProblem] = React.useState<string | null>(null);
  const total = rupees(order.total_paise);

  if (order.cash) {
    const { collected_paise: collected, due_paise: due, note: reason, collected_at: at } = order.cash;
    return (
      <Card elevation="raised" className="mt-card-gap">
        <h2 className="font-heading text-text">{t.heading}</h2>
        <p className="tabular mt-2 text-sm text-text">
          {collected === due ? t.recorded(rupees(collected), f.dateTime(at)) : t.short(rupees(collected), rupees(due))}
        </p>
        {reason ? <p className="mt-1 text-sm text-text-secondary">{t.reason(reason)}</p> : null}
      </Card>
    );
  }
  if (order.status !== "delivered" || order.payment_method !== "cod" || order.payment_status !== "cod_due") {
    return null;
  }

  const send = async (collectedPaise: number, why: string | undefined) => {
    setBusy(true);
    setProblem(null);
    const outcome = await recordCash(order.id, collectedPaise, why, words.errors);
    setBusy(false);
    if ("order" in outcome || outcome.moved) {
      onDone(outcome);
    } else {
      // The API's reason, and that pressing again is safe.
      setProblem(`${outcome.refused} ${t.failed}`);
    }
  };

  const sendOther = () => {
    const entry = cashEntry(amount, note, order.total_paise);
    if ("problem" in entry) {
      setProblem(entry.problem === "tooMuch" ? t.problems.tooMuch(total) : t.problems[entry.problem]);
      return;
    }
    void send(entry.collectedPaise, entry.note);
  };

  return (
    <Card elevation="raised" id="cash" className="mt-card-gap border-warning/40">
      <h2 className="font-heading text-text">{t.heading}</h2>
      <p className="tabular mt-2 text-sm text-text">{t.ask(total)}</p>

      {other ? (
        <form
          className="mt-4"
          noValidate
          onSubmit={(event) => {
            event.preventDefault();
            if (!busy) {
              sendOther();
            }
          }}
        >
          <label htmlFor="cash-amount" className="block text-sm font-heading text-text">
            {t.amountLabel}
          </label>
          <Input
            id="cash-amount"
            className="tabular mt-2"
            inputMode="decimal"
            autoComplete="off"
            value={amount}
            onChange={(event) => setAmount(event.target.value)}
          />
          <label htmlFor="cash-note" className="mt-4 block text-sm font-heading text-text">
            {t.noteLabel}
          </label>
          <Textarea
            id="cash-note"
            className="mt-2"
            rows={2}
            maxLength={MAX_NOTE_LENGTH}
            aria-describedby="cash-note-help"
            value={note}
            onChange={(event) => setNote(event.target.value)}
          />
          <p id="cash-note-help" className="mt-1 text-xs text-text-secondary">
            {t.noteHelp}
          </p>
          {problem ? (
            <p role="alert" className="mt-3 rounded-card bg-danger-soft p-3 text-sm text-danger">
              {problem}
            </p>
          ) : null}
          <div className="mt-4 flex gap-2">
            <Button
              type="button"
              variant="secondary"
              className="flex-1"
              disabled={busy}
              onClick={() => {
                setOther(false);
                setProblem(null);
              }}
            >
              {t.back}
            </Button>
            <Button type="submit" className="flex-[2]" disabled={busy}>
              {busy ? words.chrome.loading : t.record}
            </Button>
          </div>
        </form>
      ) : (
        <>
          {problem ? (
            <p role="alert" className="mt-3 rounded-card bg-danger-soft p-3 text-sm text-danger">
              {problem}
            </p>
          ) : null}
          <div className="mt-4 grid gap-2">
            <Button fullWidth disabled={busy} onClick={() => void send(order.total_paise, undefined)}>
              {busy ? words.chrome.loading : t.full(total)}
            </Button>
            <Button
              variant="secondary"
              fullWidth
              disabled={busy}
              onClick={() => {
                setOther(true);
                setProblem(null);
              }}
            >
              {t.other}
            </Button>
          </div>
        </>
      )}
    </Card>
  );
}

export { CashDesk };
