"use client";

import * as React from "react";
import type { Schemas } from "@maach/api-client";

import { Button } from "@/components/ui/button";
import { DialogContent, DialogDescription, DialogFooter, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Select } from "@/components/ui/select";
import { api, describeError, NETWORK_ERROR } from "@/lib/api";

import { CATEGORIES, HABITATS, type Category, type Habitat } from "./categories";

type Fish = Schemas["AdminFish"];

// The API's own limits (services/api/internal/catalog and internal/i18n),
// repeated here so the form can say what is wrong before a round trip.
const MAX_NAME_LENGTH = 60;
const MAX_ALIASES = 20;
const MAX_ALIAS_LENGTH = 40;

/** Splits "hilsa, Elish , hilsa" into ["hilsa", "elish"]. */
function parseAliases(text: string): string[] {
  const seen = new Set<string>();
  for (const part of text.split(",")) {
    const alias = part.trim().replace(/\s+/g, " ").toLowerCase();
    if (alias) {
      seen.add(alias);
    }
  }
  return [...seen];
}

interface FishFormProps {
  /** The fish being edited, or null to add a new one. */
  fish: Fish | null;
  onSaved: (fish: Fish) => void;
  onCancel: () => void;
}

/** The body of the add/edit dialog. Rendered inside a <Dialog>. */
function FishForm({ fish, onSaved, onCancel }: FishFormProps) {
  const [english, setEnglish] = React.useState(fish?.names.en ?? "");
  const [bengali, setBengali] = React.useState(fish?.names.bn ?? "");
  const [category, setCategory] = React.useState<Category>(fish?.category ?? "freshwater");
  const [habitat, setHabitat] = React.useState<Habitat>(fish?.habitat ?? "pond");
  const [aliasText, setAliasText] = React.useState(fish?.aliases.join(", ") ?? "");
  const [slug, setSlug] = React.useState("");
  const [busy, setBusy] = React.useState(false);
  const [error, setError] = React.useState<string | null>(null);
  const [fieldErrors, setFieldErrors] = React.useState<Record<string, string>>({});

  const aliases = parseAliases(aliasText);

  // Wraps a field's setter so that editing the field also clears the messages
  // about the previous attempt; they no longer describe what is on screen.
  const editing =
    <T,>(set: (value: T) => void) =>
    (value: T) => {
      set(value);
      setError(null);
      setFieldErrors({});
    };
  const changeEnglish = editing(setEnglish);
  const changeBengali = editing(setBengali);
  const changeCategory = editing(setCategory);
  const changeHabitat = editing(setHabitat);
  const changeAliases = editing(setAliasText);
  const changeSlug = editing(setSlug);

  const validate = (): Record<string, string> => {
    const problems: Record<string, string> = {};
    if (!english.trim()) {
      problems.names = "An English name is required.";
    } else if ([...english.trim()].length > MAX_NAME_LENGTH || [...bengali.trim()].length > MAX_NAME_LENGTH) {
      problems.names = `Names can be at most ${MAX_NAME_LENGTH} characters.`;
    }
    if (aliases.length > MAX_ALIASES) {
      problems.aliases = `At most ${MAX_ALIASES} aliases.`;
    } else if (aliases.some((alias) => [...alias].length > MAX_ALIAS_LENGTH)) {
      problems.aliases = `An alias can be at most ${MAX_ALIAS_LENGTH} characters.`;
    }
    if (slug && !/^[a-z0-9]+(-[a-z0-9]+)*$/.test(slug)) {
      problems.slug = "Lower-case letters and digits, separated by single hyphens.";
    }
    return problems;
  };

  const submit = async () => {
    const problems = validate();
    setFieldErrors(problems);
    setError(null);
    if (Object.keys(problems).length > 0) {
      return;
    }

    const names = { en: english.trim(), ...(bengali.trim() ? { bn: bengali.trim() } : {}) };
    setBusy(true);
    try {
      const result = fish
        ? await api.PATCH("/v1/admin/fish/{id}", {
            params: { path: { id: fish.id } },
            body: { names, aliases, category, habitat },
          })
        : await api.POST("/v1/admin/fish", {
            body: { names, aliases, category, habitat, ...(slug ? { slug } : {}) },
          });
      if (!result.data) {
        const fields = result.error?.error.fields;
        if (fields && Object.keys(fields).length > 0) {
          // The API phrases these as "<field> <problem>"; show the problem by the field.
          setFieldErrors(Object.fromEntries(Object.entries(fields).map(([field, problem]) => [field, `This ${problem}.`])));
        } else {
          setError(describeError(result.error, result.response));
        }
        return;
      }
      onSaved(result.data);
    } catch {
      setError(NETWORK_ERROR);
    } finally {
      setBusy(false);
    }
  };

  return (
    <DialogContent className="max-w-lg">
      <DialogTitle>{fish ? `Edit ${fish.names.en}` : "Add a fish"}</DialogTitle>
      <DialogDescription>
        {fish
          ? "Changes show up in the catalogue and in search within a minute."
          : "Stores can list it as soon as it is added."}
      </DialogDescription>

      <form
        noValidate
        className="mt-4 grid gap-4"
        onSubmit={(event) => {
          event.preventDefault();
          if (!busy) {
            void submit();
          }
        }}
      >
        <div className="grid gap-4 sm:grid-cols-2">
          <div>
            <label htmlFor="fish-en" className="text-sm font-heading text-text">
              English name
            </label>
            <Input
              id="fish-en"
              className="mt-2"
              value={english}
              onChange={(event) => changeEnglish(event.target.value)}
              placeholder="Rohu"
              aria-invalid={Boolean(fieldErrors.names)}
              aria-describedby={fieldErrors.names ? "fish-names-error" : undefined}
              autoFocus
            />
          </div>
          <div>
            <label htmlFor="fish-bn" className="text-sm font-heading text-text">
              Bengali name
            </label>
            <Input
              id="fish-bn"
              lang="bn"
              className="mt-2"
              value={bengali}
              onChange={(event) => changeBengali(event.target.value)}
              placeholder="রুই"
              aria-invalid={Boolean(fieldErrors.names)}
              aria-describedby={fieldErrors.names ? "fish-names-error" : undefined}
            />
          </div>
          {fieldErrors.names ? (
            <p id="fish-names-error" role="alert" className="text-sm text-danger sm:col-span-2">
              {fieldErrors.names}
            </p>
          ) : null}
        </div>

        <div>
          <label htmlFor="fish-category" className="text-sm font-heading text-text">
            Category
          </label>
          <Select
            id="fish-category"
            className="mt-2"
            value={category}
            onChange={(event) => changeCategory(event.target.value as Category)}
          >
            {CATEGORIES.map((option) => (
              <option key={option.value} value={option.value}>
                {option.label}
              </option>
            ))}
          </Select>
          {fieldErrors.category ? (
            <p role="alert" className="mt-2 text-sm text-danger">
              {fieldErrors.category}
            </p>
          ) : null}
        </div>

        <div>
          <label htmlFor="fish-habitat" className="text-sm font-heading text-text">
            Where it comes from
          </label>
          <Select
            id="fish-habitat"
            className="mt-2"
            value={habitat}
            onChange={(event) => changeHabitat(event.target.value as Habitat)}
            aria-describedby="fish-habitat-hint"
          >
            {HABITATS.map((option) => (
              <option key={option.value} value={option.value}>
                {option.label}
              </option>
            ))}
          </Select>
          <p id="fish-habitat-hint" className="mt-2 text-sm text-text-secondary">
            Customers browse by this: pond fish, river fish, estuary, sea fish.
          </p>
          {fieldErrors.habitat ? (
            <p role="alert" className="mt-2 text-sm text-danger">
              {fieldErrors.habitat}
            </p>
          ) : null}
        </div>

        <div>
          <label htmlFor="fish-aliases" className="text-sm font-heading text-text">
            Also known as
          </label>
          <Input
            id="fish-aliases"
            className="mt-2"
            value={aliasText}
            onChange={(event) => changeAliases(event.target.value)}
            placeholder="rui, ruhi, rohit"
            aria-describedby="fish-aliases-hint"
            aria-invalid={Boolean(fieldErrors.aliases)}
          />
          <p id="fish-aliases-hint" className="mt-2 text-sm text-text-secondary">
            Other spellings and trade names, separated by commas. Search matches these too.
          </p>
          {fieldErrors.aliases ? (
            <p role="alert" className="mt-1 text-sm text-danger">
              {fieldErrors.aliases}
            </p>
          ) : null}
        </div>

        {fish ? null : (
          <div>
            <label htmlFor="fish-slug" className="text-sm font-heading text-text">
              Link name <span className="font-body text-text-secondary">(optional)</span>
            </label>
            <Input
              id="fish-slug"
              className="mt-2"
              value={slug}
              onChange={(event) => changeSlug(event.target.value.trim().toLowerCase())}
              placeholder="Made from the English name if left blank"
              aria-describedby="fish-slug-hint"
              aria-invalid={Boolean(fieldErrors.slug)}
            />
            <p id="fish-slug-hint" className="mt-2 text-sm text-text-secondary">
              Used in links. It cannot be changed later.
            </p>
            {fieldErrors.slug ? (
              <p role="alert" className="mt-1 text-sm text-danger">
                {fieldErrors.slug}
              </p>
            ) : null}
          </div>
        )}

        {error ? (
          <p role="alert" className="rounded-card bg-danger-soft p-4 text-sm text-danger">
            {error}
          </p>
        ) : null}

        <DialogFooter className="mt-2">
          <Button type="button" variant="secondary" size="sm" disabled={busy} onClick={onCancel}>
            Cancel
          </Button>
          <Button type="submit" size="sm" disabled={busy}>
            {busy ? "Saving…" : fish ? "Save changes" : "Add fish"}
          </Button>
        </DialogFooter>
      </form>
    </DialogContent>
  );
}

export { FishForm };
