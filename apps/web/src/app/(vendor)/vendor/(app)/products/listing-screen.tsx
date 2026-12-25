"use client";

import * as React from "react";
import Image from "next/image";
import { useRouter } from "next/navigation";
import { Search } from "lucide-react";
import type { Schemas } from "@maach/api-client";

import { ListSkeleton } from "@/components/list-skeleton";
import { TopBar } from "@/components/top-bar";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Select } from "@/components/ui/select";
import { api, describeError } from "@/lib/api";
import { useFormat, useNames, useT } from "@/lib/i18n/provider";
import {
  bodyOf,
  CUTS,
  dealEnd,
  draftOf,
  emptyDraft,
  MINIMUMS,
  problemsOf,
  STEPS,
  type CutCode,
  type CutDraft,
  type DealUntil,
  type ListingDraft,
  type ListingStatus,
} from "@/lib/listing-draft";
import { namesOf, type Listing } from "@/lib/listings";
import { useStore } from "@/lib/store";
import { usePicture } from "@/lib/use-picture";
import { cn } from "@/lib/utils";

type Fish = Schemas["Fish"];

type Subject =
  | { status: "loading" }
  | { status: "missing" }
  | { status: "failed"; message: string }
  // A new listing, before and after its fish is chosen.
  | { status: "choosing" }
  | { status: "new"; fish: Fish }
  | { status: "listed"; item: Listing };

const STATUSES: readonly ListingStatus[] = ["in_stock", "out_of_stock", "hidden"];

/**
 * The form a shopkeeper fills to put a fish on their list, and the same form
 * to change one that is there: its price, what is in stock, how it is cut and
 * what each cut leaves, whether it is marked down. Without an id it is a new
 * listing and begins by asking which fish.
 */
function ListingScreen({ id }: { id?: string }) {
  const router = useRouter();
  const words = useT();
  const t = words.store.listing;
  const errors = words.errors;
  const named = useNames();
  const { shop } = useStore();
  const [subject, setSubject] = React.useState<Subject>(id ? { status: "loading" } : { status: "choosing" });
  const [draft, setDraft] = React.useState<ListingDraft>(emptyDraft);
  // The form's problems are shown once it has been sent the first time, and from then on as they are put right.
  const [checked, setChecked] = React.useState(false);
  const [saving, setSaving] = React.useState(false);
  const [error, setError] = React.useState<string | null>(null);
  const [removing, setRemoving] = React.useState(false);

  React.useEffect(() => {
    if (!id) {
      return;
    }
    let cancelled = false;
    void (async () => {
      try {
        const { data, error: failure, response } = await api.GET("/v1/vendor/items/{id}", { params: { path: { id } } });
        if (cancelled) {
          return;
        }
        if (data) {
          setDraft(draftOf(data, Date.now()));
          setSubject({ status: "listed", item: data });
        } else {
          setSubject(response.status === 404 ? { status: "missing" } : { status: "failed", message: describeError(failure, response, errors) });
        }
      } catch {
        if (!cancelled) {
          setSubject({ status: "failed", message: errors.network });
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [id, errors]);

  const title =
    subject.status === "listed" ? named(namesOf(subject.item)).name : subject.status === "new" ? named(subject.fish.names).name : t.newTitle;
  const problems = problemsOf(draft);

  const save = async () => {
    setChecked(true);
    if (problems.length > 0 || (subject.status !== "new" && subject.status !== "listed")) {
      return;
    }
    setSaving(true);
    setError(null);
    try {
      const until = draft.deal.until === "keep" ? "today" : draft.deal.until;
      const { deal, ...details } = bodyOf(draft, dealEnd(until, shop.hours, Date.now()));
      const { data, error: failure, response } =
        subject.status === "new"
          ? // A new listing has no deal to end, so a deal that is off is simply not sent.
            await api.POST("/v1/vendor/items", { body: { fish_id: subject.fish.id, ...details, ...(deal ? { deal } : {}) } })
          : await api.PATCH("/v1/vendor/items/{id}", {
              params: { path: { id: subject.item.id } },
              // The stock this form was showing goes with the stock it sends.
              // Customers order while a shopkeeper types; the API uses the
              // pair to tell a figure the shop changed from one it only
              // carried along, and neither is written over orders it has not seen.
              body: { ...details, stock_seen_grams: subject.item.stock_grams, ...(deal === undefined ? {} : { deal }) },
            });
      if (data) {
        router.push("/vendor/products");
      } else if (failure?.error.code === "stock_changed" && subject.status === "listed") {
        // Fish was ordered, or given back, since this form was opened, and
        // nothing was saved. Show what there is now, leave the shopkeeper's
        // other changes as typed, and let them decide the stock again.
        setError(describeError(failure, response, errors));
        const fresh = await api.GET("/v1/vendor/items/{id}", { params: { path: { id: subject.item.id } } });
        if (fresh.data) {
          const now = fresh.data;
          setSubject({ status: "listed", item: now });
          setDraft((typed) => ({ ...typed, stock: draftOf(now, Date.now()).stock }));
        }
      } else {
        setError(describeError(failure, response, errors));
      }
    } catch {
      setError(errors.network);
    } finally {
      setSaving(false);
    }
  };

  const remove = async () => {
    if (subject.status !== "listed") {
      return;
    }
    setSaving(true);
    setError(null);
    try {
      const { error: failure, response } = await api.DELETE("/v1/vendor/items/{id}", { params: { path: { id: subject.item.id } } });
      if (response.ok) {
        router.push("/vendor/products");
      } else {
        setError(describeError(failure, response, errors));
        setRemoving(false);
      }
    } catch {
      setError(errors.network);
      setRemoving(false);
    } finally {
      setSaving(false);
    }
  };

  return (
    <main className="pb-10">
      <TopBar title={title} back={{ href: "/vendor/products", label: t.back }} />
      <div className="px-gutter pt-5">
        {subject.status === "loading" ? <ListSkeleton label={words.chrome.loading} /> : null}
        {subject.status === "missing" || subject.status === "failed" ? (
          <p role="alert" className="rounded-card bg-danger-soft p-4 text-sm text-danger">
            {subject.status === "missing" ? t.missing : `${t.failed} ${subject.message}`}
          </p>
        ) : null}
        {subject.status === "choosing" ? <FishPicker onChosen={(fish) => setSubject({ status: "new", fish })} /> : null}

        {subject.status === "new" || subject.status === "listed" ? (
          <form
            noValidate
            onSubmit={(event) => {
              event.preventDefault();
              if (!saving) {
                void save();
              }
            }}
          >
            <Chosen fish={subject.status === "new" ? subject.fish : subject.item.fish} onChange={subject.status === "new" ? () => setSubject({ status: "choosing" }) : undefined} />
            <Details draft={draft} onChange={setDraft} disabled={saving} keepingDeal={subject.status === "listed" && subject.item.deal !== null} />

            {checked && problems.length > 0 ? (
              <ul role="alert" className="mt-5 grid gap-1 rounded-card bg-danger-soft p-4 text-sm text-danger">
                {problems.map((problem) => (
                  <li key={problem}>{t.problems[problem]}</li>
                ))}
              </ul>
            ) : null}
            {error ? (
              <p role="alert" className="mt-5 rounded-card bg-danger-soft p-4 text-sm text-danger">
                {error}
              </p>
            ) : null}

            <Button type="submit" fullWidth className="mt-6" disabled={saving}>
              {saving ? t.saving : subject.status === "new" ? t.add : t.save}
            </Button>
            {subject.status === "listed" ? (
              <Button type="button" variant="ghost" fullWidth className="mt-2 text-danger hover:bg-danger-soft" disabled={saving} onClick={() => setRemoving(true)}>
                {t.remove}
              </Button>
            ) : null}
          </form>
        ) : null}
      </div>

      <Dialog open={removing} onOpenChange={(next) => (next || saving ? undefined : setRemoving(false))}>
        <DialogContent>
          <DialogTitle>{t.removeTitle(title)}</DialogTitle>
          <DialogDescription>{t.removeBody}</DialogDescription>
          <DialogFooter>
            <Button variant="secondary" disabled={saving} onClick={() => setRemoving(false)}>
              {t.keep}
            </Button>
            <Button variant="destructive" disabled={saving} onClick={() => void remove()}>
              {t.removeConfirm}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </main>
  );
}

/** The fish the listing is of, at the head of the form. A new listing can still change its mind. */
function Chosen({ fish, onChange }: { fish: Fish; onChange?: () => void }) {
  const t = useT().store.listing.fish;
  const named = useNames();
  const photo = usePicture()(fish);
  const { name, other } = named(fish.names);
  return (
    <div className="flex items-center gap-3">
      <Image src={photo.image} alt={photo.alt} placeholder="blur" sizes="64px" className="size-16 shrink-0 rounded-[14px] object-cover" />
      <div className="min-w-0 flex-1">
        <p className="truncate text-lg font-heading text-text">{name}</p>
        {other ? (
          <p lang={other.lang} className="truncate text-sm text-text-secondary">
            {other.name}
          </p>
        ) : null}
      </div>
      {onChange ? (
        <button type="button" onClick={onChange} className="shrink-0 rounded-button px-2 py-2 text-sm font-heading text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring">
          {t.change}
        </button>
      ) : null}
    </div>
  );
}

/**
 * Which fish a new listing is of: the catalogue, searched as it is typed in.
 * A fish the shop already lists is shown and cannot be chosen, since a shop
 * lists a fish once.
 */
function FishPicker({ onChosen }: { onChosen: (fish: Fish) => void }) {
  const words = useT();
  const t = words.store.listing.fish;
  const errors = words.errors;
  const named = useNames();
  const picture = usePicture();
  const [typed, setTyped] = React.useState("");
  const [catalogue, setCatalogue] = React.useState<Fish[] | null>(null);
  const [listed, setListed] = React.useState<ReadonlySet<string>>(new Set());
  const [error, setError] = React.useState<string | null>(null);

  // What the shop lists already, once.
  React.useEffect(() => {
    void api
      .GET("/v1/vendor/items", { params: { query: { limit: 100 } } })
      .then(({ data }) => setListed(new Set((data?.items ?? []).map((item) => item.fish.id))))
      .catch(() => undefined);
  }, []);

  const wanted = [...typed.trim()].length >= 2 ? typed.trim() : undefined;
  React.useEffect(() => {
    let cancelled = false;
    // Typing is not sent letter by letter.
    const timer = window.setTimeout(
      () => {
        void api
          .GET("/v1/fish", { params: { query: wanted ? { q: wanted, limit: 20 } : { limit: 100 } } })
          .then(({ data, error: failure, response }) => {
            if (cancelled) {
              return;
            }
            if (data) {
              setCatalogue(data.items);
              setError(null);
            } else {
              setError(describeError(failure, response, errors));
            }
          })
          .catch(() => {
            if (!cancelled) {
              setError(errors.network);
            }
          });
      },
      wanted ? 250 : 0,
    );
    return () => {
      cancelled = true;
      window.clearTimeout(timer);
    };
  }, [wanted, errors]);

  return (
    <section aria-labelledby="fish-heading">
      <h2 id="fish-heading" className="text-lg font-heading text-text">
        {t.heading}
      </h2>
      <label htmlFor="fish-search" className="sr-only">
        {t.searchLabel}
      </label>
      <div className="relative mt-3">
        <Search className="pointer-events-none absolute left-4 top-1/2 size-5 -translate-y-1/2 text-text-secondary" aria-hidden="true" />
        <input
          id="fish-search"
          type="search"
          value={typed}
          maxLength={40}
          onChange={(event) => setTyped(event.target.value)}
          placeholder={t.search}
          className="h-[3.25rem] w-full rounded-field border border-border bg-surface pl-12 pr-4 text-base text-text placeholder:text-text-muted focus-visible:border-primary focus-visible:outline-none focus-visible:ring-4 focus-visible:ring-ring/15"
        />
      </div>
      <div className="mt-4" aria-live="polite">
        {error ? (
          <p role="alert" className="rounded-card bg-danger-soft p-4 text-sm text-danger">
            {t.failed} {error}
          </p>
        ) : catalogue === null ? (
          <ListSkeleton label={words.chrome.loading} />
        ) : catalogue.length === 0 ? (
          <p className="rounded-card border border-dashed border-border p-6 text-center text-sm text-text-secondary">{t.none}</p>
        ) : (
          <ul className="grid gap-2">
            {catalogue.map((fish) => {
              const { name, other } = named(fish.names);
              const taken = listed.has(fish.id);
              const photo = picture(fish);
              return (
                <li key={fish.id}>
                  <button
                    type="button"
                    disabled={taken}
                    onClick={() => onChosen(fish)}
                    className="flex w-full items-center gap-3 rounded-tile border border-border bg-card p-2 text-left transition-colors duration-200 ease-soft hover:border-primary/40 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-55"
                  >
                    <Image src={photo.image} alt="" placeholder="blur" sizes="48px" className="size-12 shrink-0 rounded-[12px] object-cover" />
                    <span className="min-w-0 flex-1">
                      <span className="block truncate font-heading text-text">{name}</span>
                      <span className="block truncate text-sm text-text-secondary">
                        {taken ? t.listed : other ? <span lang={other.lang}>{other.name}</span> : null}
                      </span>
                    </span>
                  </button>
                </li>
              );
            })}
          </ul>
        )}
      </div>
    </section>
  );
}

interface DetailsProps {
  draft: ListingDraft;
  onChange: (draft: ListingDraft) => void;
  disabled: boolean;
  /** Whether the listing has a deal already, which a change may leave as it is. */
  keepingDeal: boolean;
}

/** Everything about a listing but its fish. */
function Details({ draft, onChange, disabled, keepingDeal }: DetailsProps) {
  const words = useT();
  const t = words.store.listing;
  const f = useFormat();
  const { shop } = useStore();
  const id = React.useId();
  const set = (change: Partial<ListingDraft>) => onChange({ ...draft, ...change });
  const setCut = (code: CutCode, change: Partial<CutDraft>) => set({ cuts: { ...draft.cuts, [code]: { ...draft.cuts[code], ...change } } });
  const untils: DealUntil[] = keepingDeal ? ["keep", "today", "three", "week"] : ["today", "three", "week"];
  // Only digits in a box for whole numbers; a weight may have its point.
  const digits = (text: string) => text.replace(/[^0-9]/g, "");

  return (
    <fieldset disabled={disabled} className="mt-6 grid gap-6">
      <div className="grid grid-cols-2 gap-3">
        <div>
          <label htmlFor={`${id}-price`} className="text-sm font-heading text-text">
            {t.price}
          </label>
          <div className="relative mt-2">
            <span className="pointer-events-none absolute left-4 top-1/2 -translate-y-1/2 text-text-secondary" aria-hidden="true">
              ₹
            </span>
            <Input id={`${id}-price`} className="tabular pl-9" inputMode="numeric" maxLength={5} value={draft.price} onChange={(e) => set({ price: digits(e.target.value) })} />
          </div>
        </div>
        <div>
          <label htmlFor={`${id}-stock`} className="text-sm font-heading text-text">
            {t.stock}
          </label>
          <div className="relative mt-2">
            <Input id={`${id}-stock`} className="tabular pr-12" inputMode="decimal" maxLength={8} value={draft.stock} onChange={(e) => set({ stock: e.target.value.replace(/[^0-9.]/g, "") })} />
            <span className="pointer-events-none absolute right-4 top-1/2 -translate-y-1/2 text-text-secondary" aria-hidden="true">
              {t.kg}
            </span>
          </div>
        </div>
        <p className="col-span-2 -mt-1 text-xs text-text-secondary">{t.stockHint}</p>
      </div>

      <div className="grid grid-cols-2 gap-3">
        <div>
          <label htmlFor={`${id}-least`} className="text-sm font-heading text-text">
            {t.least}
          </label>
          <Select id={`${id}-least`} className="mt-2" value={draft.minGrams} onChange={(e) => set({ minGrams: Number(e.target.value) })}>
            {[...new Set([...MINIMUMS, draft.minGrams])].sort((a, b) => a - b).map((grams) => (
              <option key={grams} value={grams}>
                {f.weight(grams)}
              </option>
            ))}
          </Select>
        </div>
        <div>
          <label htmlFor={`${id}-step`} className="text-sm font-heading text-text">
            {t.step}
          </label>
          <Select id={`${id}-step`} className="mt-2" value={draft.stepGrams} onChange={(e) => set({ stepGrams: Number(e.target.value) })}>
            {[...new Set([...STEPS, draft.stepGrams])].sort((a, b) => a - b).map((grams) => (
              <option key={grams} value={grams}>
                {f.weight(grams)}
              </option>
            ))}
          </Select>
        </div>
      </div>

      <section aria-labelledby={`${id}-cuts`}>
        <h2 id={`${id}-cuts`} className="font-heading text-text">
          {t.cuts.heading}
        </h2>
        <p className="mt-1 text-xs text-text-secondary">{t.cuts.hint}</p>
        <ul className="mt-3 grid gap-2">
          {CUTS.map((code) => {
            const cut = draft.cuts[code];
            const name = words.store.cuts[code];
            return (
              <li key={code} className={cn("rounded-tile border p-3 transition-colors duration-200 ease-soft", cut.offered ? "border-primary/50 bg-primary-soft/40" : "border-border bg-card")}>
                <label className="flex min-h-11 items-center gap-3 font-heading text-text">
                  <input type="checkbox" className="size-5 accent-[var(--color-primary)]" checked={cut.offered} onChange={(e) => setCut(code, { offered: e.target.checked })} />
                  {name}
                </label>
                {cut.offered ? (
                  <div className="mt-2 grid animate-fade gap-3">
                    <label className="flex items-center justify-between gap-3 text-sm text-text-secondary">
                      {t.cuts.charge}
                      <span className="relative w-28">
                        <span className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2" aria-hidden="true">
                          ₹
                        </span>
                        <Input aria-label={t.cuts.of(name, t.cuts.charge)} className="tabular h-10 pl-7" inputMode="numeric" maxLength={4} value={cut.surcharge} onChange={(e) => setCut(code, { surcharge: digits(e.target.value) })} />
                      </span>
                    </label>
                    {/* Whole fish leaves all of itself; there is nothing to say of it. */}
                    {code === "whole" ? null : (
                      <>
                        <Range
                          label={t.cuts.leaves}
                          named={(what) => t.cuts.of(name, `${t.cuts.leaves}, ${what}`)}
                          from={cut.leavesFrom}
                          to={cut.leavesTo}
                          onFrom={(text) => setCut(code, { leavesFrom: digits(text) })}
                          onTo={(text) => setCut(code, { leavesTo: digits(text) })}
                        />
                        <Range
                          label={t.cuts.pieces}
                          named={(what) => t.cuts.of(name, `${t.cuts.pieces}, ${what}`)}
                          from={cut.piecesFrom}
                          to={cut.piecesTo}
                          onFrom={(text) => setCut(code, { piecesFrom: digits(text) })}
                          onTo={(text) => setCut(code, { piecesTo: digits(text) })}
                        />
                      </>
                    )}
                  </div>
                ) : null}
              </li>
            );
          })}
        </ul>
        <p className="mt-2 text-xs text-text-secondary">{t.cuts.optional}</p>
      </section>

      <section aria-labelledby={`${id}-status`}>
        <h2 id={`${id}-status`} className="font-heading text-text">
          {t.status.heading}
        </h2>
        <div role="radiogroup" aria-labelledby={`${id}-status`} className="mt-3 flex flex-wrap gap-2">
          {STATUSES.map((status) => (
            <button
              key={status}
              type="button"
              role="radio"
              aria-checked={draft.status === status}
              onClick={() => set({ status })}
              className={cn(
                "min-h-11 rounded-chip border px-4 py-2 text-sm transition-colors duration-200 ease-soft focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
                draft.status === status ? "border-primary bg-primary font-heading text-primary-foreground" : "border-border bg-surface text-text",
              )}
            >
              {t.status[status]}
            </button>
          ))}
        </div>
      </section>

      <Card>
        <label className="flex min-h-11 items-center justify-between gap-3">
          <span>
            <span className="block font-heading text-text">{t.deal.heading}</span>
            <span className="block text-sm text-text-secondary">{t.deal.on}</span>
          </span>
          <input type="checkbox" className="size-5 accent-[var(--color-primary)]" checked={draft.deal.on} onChange={(e) => set({ deal: { ...draft.deal, on: e.target.checked } })} />
        </label>
        {draft.deal.on ? (
          <div className="mt-3 grid animate-fade gap-3">
            <div>
              <label htmlFor={`${id}-deal`} className="text-sm font-heading text-text">
                {t.deal.price}
              </label>
              <div className="relative mt-2">
                <span className="pointer-events-none absolute left-4 top-1/2 -translate-y-1/2 text-text-secondary" aria-hidden="true">
                  ₹
                </span>
                <Input
                  id={`${id}-deal`}
                  className="tabular pl-9"
                  inputMode="numeric"
                  maxLength={5}
                  value={draft.deal.price}
                  // Changing the price of a deal is setting it afresh, so it needs an end of its own.
                  onChange={(e) => set({ deal: { ...draft.deal, price: digits(e.target.value), until: draft.deal.until === "keep" ? "today" : draft.deal.until } })}
                />
              </div>
            </div>
            <div>
              <label htmlFor={`${id}-until`} className="text-sm font-heading text-text">
                {t.deal.until}
              </label>
              <Select id={`${id}-until`} className="mt-2" value={draft.deal.until} onChange={(e) => set({ deal: { ...draft.deal, until: e.target.value as DealUntil } })}>
                {untils.map((until) => (
                  <option key={until} value={until}>
                    {t.deal.options[until]}
                  </option>
                ))}
              </Select>
              {draft.deal.until === "keep" ? null : (
                <p className="tabular mt-1 text-xs text-text-secondary">{t.deal.ends(f.dateTime(dealEnd(draft.deal.until, shop.hours, Date.now())))}</p>
              )}
            </div>
          </div>
        ) : null}
      </Card>

      <div>
        <label htmlFor={`${id}-sku`} className="text-sm font-heading text-text">
          {t.sku}
        </label>
        <Input id={`${id}-sku`} className="mt-2" maxLength={32} autoCapitalize="characters" value={draft.sku} onChange={(e) => set({ sku: e.target.value })} />
      </div>
    </fieldset>
  );
}

interface RangeProps {
  label: string;
  /** What each of the two boxes is called for a screen reader, given "from" or "to". */
  named: (what: string) => string;
  from: string;
  to: string;
  onFrom: (text: string) => void;
  onTo: (text: string) => void;
}

/** Two small boxes for a figure a shop gives as a range: "75 to 80". */
function Range({ label, named, from, to, onFrom, onTo }: RangeProps) {
  const t = useT().store.listing.cuts;
  return (
    <div className="flex items-center justify-between gap-3 text-sm text-text-secondary">
      <span>{label}</span>
      <span className="flex shrink-0 items-center gap-2">
        <Input aria-label={named(t.from)} className="tabular h-10 w-16 px-2 text-center" inputMode="numeric" maxLength={3} value={from} onChange={(e) => onFrom(e.target.value)} />
        <span aria-hidden="true">{t.to}</span>
        <Input aria-label={named(t.to)} className="tabular h-10 w-16 px-2 text-center" inputMode="numeric" maxLength={3} value={to} onChange={(e) => onTo(e.target.value)} />
      </span>
    </div>
  );
}

export { ListingScreen };
