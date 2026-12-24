"use client";

import * as React from "react";
import Link from "next/link";
import { ExternalLink } from "lucide-react";

import { LanguageSetting } from "@/components/language-setting";
import { PushSetting } from "@/components/push-setting";
import { ThemeSetting } from "@/components/theme-setting";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Select } from "@/components/ui/select";
import { Switch } from "@/components/ui/switch";
import { useFormat, useT } from "@/lib/i18n/provider";
import { signOut } from "@/lib/sign-out";
import { useStore } from "@/lib/store";
import { changeSettings } from "@/lib/store-profile";
import {
  backwardsDays,
  deliveryBody,
  deliveryDraftOf,
  deliveryProblems,
  HALF_HOURS,
  hoursBody,
  RADII_M,
  weekOf,
  type DayDraft,
  type DeliveryDraft,
} from "@/lib/store-settings";

/**
 * The shop's settings: whether it is on holiday, how far and on what terms it
 * delivers, and its hours. Its name, address and number are shown and not
 * changed here; those were checked when the shop was approved.
 */
function StoreAccountScreen() {
  const words = useT();
  const t = words.store.account;
  const { shop, setShop } = useStore();
  const [busy, setBusy] = React.useState(false);
  const [error, setError] = React.useState<string | null>(null);
  const [leaving, setLeaving] = React.useState(false);

  const holiday = async (on: boolean) => {
    setBusy(true);
    setError(null);
    const outcome = await changeSettings({ vacation_mode: on }, words.errors);
    if ("shop" in outcome) {
      setShop(outcome.shop);
    } else {
      setError(outcome.refused);
    }
    setBusy(false);
  };

  const leave = async () => {
    setLeaving(true);
    setError(null);
    try {
      await signOut();
    } catch {
      // The session must not be shown as ended when the API never heard.
      setError(words.errors.signOutFailed);
      setLeaving(false);
    }
  };

  return (
    <main className="px-gutter pb-6 pt-8">
      <h1 className="text-[1.75rem] leading-tight text-text">{t.title}</h1>

      <Card elevation="raised" className="mt-5">
        <h2 className="text-xs font-heading uppercase tracking-wide text-text-secondary">{t.shop.heading}</h2>
        <p className="mt-2 text-lg font-heading text-text">{shop.name}</p>
        <p className="text-sm text-text-secondary">{[shop.line1, shop.line2, shop.city, shop.pincode].filter(Boolean).join(", ")}</p>
        <p className="tabular text-sm text-text-secondary">{shop.phone}</p>
        <p className="mt-3 text-xs text-text-muted">{t.shop.change}</p>
        <Link
          href={`/v/${shop.slug}`}
          className="mt-3 inline-flex min-h-11 items-center gap-2 rounded-button text-sm font-heading text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        >
          <ExternalLink className="size-4" aria-hidden="true" />
          {t.shop.front}
        </Link>
      </Card>

      <Card elevation="raised" className="mt-card-gap">
        <div className="flex items-center justify-between gap-4">
          <div>
            <p id="on-holiday" className="font-heading text-text">
              {t.holiday.label}
            </p>
            <p className="mt-0.5 text-sm text-text-secondary">{t.holiday.hint}</p>
          </div>
          <Switch aria-labelledby="on-holiday" checked={shop.vacation_mode} disabled={busy} onChange={(on) => void holiday(on)} />
        </div>
      </Card>

      {error ? (
        <p role="alert" className="mt-4 rounded-card bg-danger-soft p-4 text-sm text-danger">
          {error}
        </p>
      ) : null}

      {/* Each form starts from the shop as it was last saved, so saving one does not undo what is half-typed in the other. */}
      <DeliveryTerms />
      <OpeningHours />

      <div className="mt-card-gap grid gap-card-gap">
        {/* New orders reach the phone even when this app is shut. Shown only where the browser can do it. */}
        <PushSetting />
        <LanguageSetting />
        <ThemeSetting />
      </div>

      <Button variant="secondary" fullWidth className="mt-6" disabled={leaving} onClick={() => void leave()}>
        {leaving ? t.signingOut : t.signOut}
      </Button>
    </main>
  );
}

/** What a form says after it is sent: nothing yet, that it was saved, or why it was not. */
type Said = null | { saved: true } | { refused: string };

function Verdict({ said, saved }: { said: Said; saved: string }) {
  if (!said) {
    return null;
  }
  return "saved" in said ? (
    <p role="status" className="mt-3 text-sm text-success">
      {saved}
    </p>
  ) : (
    <p role="alert" className="mt-3 rounded-card bg-danger-soft p-3 text-sm text-danger">
      {said.refused}
    </p>
  );
}

function DeliveryTerms() {
  const words = useT();
  const t = words.store.account.delivery;
  const { shop, setShop } = useStore();
  const id = React.useId();
  const [draft, setDraft] = React.useState<DeliveryDraft>(() => deliveryDraftOf(shop));
  const [checked, setChecked] = React.useState(false);
  const [busy, setBusy] = React.useState(false);
  const [said, setSaid] = React.useState<Said>(null);
  const problems = deliveryProblems(draft);
  const set = (change: Partial<DeliveryDraft>) => {
    setDraft({ ...draft, ...change });
    setSaid(null);
  };
  const digits = (text: string) => text.replace(/[^0-9]/g, "");
  // The radius the shop has, even if it is not one of the usual choices.
  const radii = [...new Set([...RADII_M, draft.radiusM])].sort((a, b) => a - b);

  const save = async () => {
    setChecked(true);
    if (problems.length > 0) {
      return;
    }
    setBusy(true);
    const outcome = await changeSettings(deliveryBody(draft), words.errors);
    if ("shop" in outcome) {
      setShop(outcome.shop);
      setDraft(deliveryDraftOf(outcome.shop));
      setSaid({ saved: true });
    } else {
      setSaid(outcome);
    }
    setBusy(false);
  };

  const money = (name: "fee" | "freeAbove" | "minimum", label: string, hint: string) => (
    <div>
      <label htmlFor={`${id}-${name}`} className="text-sm font-heading text-text">
        {label}
      </label>
      <div className="relative mt-2">
        <span className="pointer-events-none absolute left-4 top-1/2 -translate-y-1/2 text-text-secondary" aria-hidden="true">
          ₹
        </span>
        <Input id={`${id}-${name}`} className="tabular pl-9" inputMode="numeric" maxLength={6} aria-describedby={`${id}-${name}-hint`} value={draft[name]} onChange={(e) => set({ [name]: digits(e.target.value) })} />
      </div>
      <p id={`${id}-${name}-hint`} className="mt-1 text-xs text-text-secondary">
        {hint}
      </p>
    </div>
  );

  return (
    <Card elevation="raised" className="mt-card-gap">
      <form
        noValidate
        onSubmit={(event) => {
          event.preventDefault();
          if (!busy) {
            void save();
          }
        }}
      >
        <h2 className="font-heading text-text">{t.heading}</h2>
        <fieldset disabled={busy} className="mt-4 grid gap-4">
          <div>
            <label htmlFor={`${id}-radius`} className="text-sm font-heading text-text">
              {t.radius}
            </label>
            <Select id={`${id}-radius`} className="mt-2" value={draft.radiusM} onChange={(e) => set({ radiusM: Number(e.target.value) })}>
              {radii.map((metres) => (
                <option key={metres} value={metres}>
                  {t.km(metres / 1000)}
                </option>
              ))}
            </Select>
          </div>
          {money("fee", t.fee, t.feeHint)}
          {money("freeAbove", t.freeAbove, t.freeAboveHint)}
          {money("minimum", t.minimum, t.minimumHint)}
        </fieldset>
        {checked && problems.length > 0 ? (
          <ul role="alert" className="mt-4 grid gap-1 rounded-card bg-danger-soft p-3 text-sm text-danger">
            {problems.map((problem) => (
              <li key={problem}>{t.problems[problem]}</li>
            ))}
          </ul>
        ) : null}
        <Verdict said={said} saved={words.store.account.saved} />
        <Button type="submit" variant="secondary" className="mt-4" disabled={busy}>
          {busy ? words.store.account.saving : t.save}
        </Button>
      </form>
    </Card>
  );
}

function OpeningHours() {
  const words = useT();
  const t = words.store.account.hours;
  const f = useFormat();
  const { shop, setShop } = useStore();
  const [week, setWeek] = React.useState<DayDraft[]>(() => weekOf(shop.hours));
  const [busy, setBusy] = React.useState(false);
  const [said, setSaid] = React.useState<Said>(null);
  const backwards = backwardsDays(week);
  const set = (weekday: number, change: Partial<DayDraft>) => {
    setWeek(week.map((day) => (day.weekday === weekday ? { ...day, ...change } : day)));
    setSaid(null);
  };

  const save = async () => {
    if (backwards.length > 0) {
      return;
    }
    setBusy(true);
    const outcome = await changeSettings({ hours: hoursBody(week) }, words.errors);
    if ("shop" in outcome) {
      setShop(outcome.shop);
      setWeek(weekOf(outcome.shop.hours));
      setSaid({ saved: true });
    } else {
      setSaid(outcome);
    }
    setBusy(false);
  };

  return (
    <Card elevation="raised" className="mt-card-gap">
      <form
        noValidate
        onSubmit={(event) => {
          event.preventDefault();
          if (!busy) {
            void save();
          }
        }}
      >
        <h2 className="font-heading text-text">{t.heading}</h2>
        <fieldset disabled={busy} className="mt-3">
          <ul className="grid gap-3">
            {week.map((day) => {
              const name = f.weekday(day.weekday);
              return (
                <li key={day.weekday} className="grid gap-2">
                  <label className="flex min-h-11 items-center gap-3 text-sm font-heading text-text">
                    <input
                      type="checkbox"
                      className="size-5 accent-[var(--color-primary)]"
                      aria-label={t.open(name)}
                      checked={!day.closed}
                      onChange={(e) => set(day.weekday, { closed: !e.target.checked })}
                    />
                    <span className="flex-1">{name}</span>
                    {day.closed ? <span className="font-body text-text-secondary">{t.closed}</span> : null}
                  </label>
                  {day.closed ? null : (
                    <div className="flex items-center gap-2 pl-8">
                      <Select aria-label={t.opens(name)} className="flex-1" value={day.opens} onChange={(e) => set(day.weekday, { opens: e.target.value })}>
                        {HALF_HOURS.map((time) => (
                          <option key={time} value={time}>
                            {f.clockTime(time)}
                          </option>
                        ))}
                      </Select>
                      <span className="text-sm text-text-secondary">{t.to}</span>
                      <Select aria-label={t.closes(name)} className="flex-1" value={day.closes} onChange={(e) => set(day.weekday, { closes: e.target.value })}>
                        {HALF_HOURS.map((time) => (
                          <option key={time} value={time}>
                            {f.clockTime(time)}
                          </option>
                        ))}
                      </Select>
                    </div>
                  )}
                </li>
              );
            })}
          </ul>
        </fieldset>
        {backwards.length > 0 ? (
          <ul role="alert" className="mt-4 grid gap-1 rounded-card bg-danger-soft p-3 text-sm text-danger">
            {backwards.map((weekday) => (
              <li key={weekday}>{t.backwards(f.weekday(weekday))}</li>
            ))}
          </ul>
        ) : null}
        <Verdict said={said} saved={words.store.account.saved} />
        <Button type="submit" variant="secondary" className="mt-4" disabled={busy || backwards.length > 0}>
          {busy ? words.store.account.saving : t.save}
        </Button>
      </form>
    </Card>
  );
}

export { StoreAccountScreen };
