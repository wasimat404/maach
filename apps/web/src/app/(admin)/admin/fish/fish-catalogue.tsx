"use client";

import * as React from "react";
import type { Schemas } from "@maach/api-client";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { api, describeError, NETWORK_ERROR } from "@/lib/api";
import { cn } from "@/lib/utils";

import { CATEGORIES, CATEGORY_LABEL, HABITAT_LABEL, type Category } from "./categories";
import { FishForm } from "./fish-form";

type Fish = Schemas["AdminFish"];
type CategoryFilter = Category | "all";

// The API refuses searches shorter than this (catalog.MinQueryLength).
const MIN_QUERY_LENGTH = 2;
// Long enough that typing "ilish" is one request, short enough to feel live.
const SEARCH_DELAY_MS = 250;
const PAGE_SIZE = 50;

function FishCatalogue() {
  const [typed, setTyped] = React.useState("");
  const [query, setQuery] = React.useState("");
  const [category, setCategory] = React.useState<CategoryFilter>("all");
  const [fish, setFish] = React.useState<Fish[]>([]);
  const [nextCursor, setNextCursor] = React.useState<string | null>(null);
  const [loading, setLoading] = React.useState(true);
  const [error, setError] = React.useState<string | null>(null);
  const [busyId, setBusyId] = React.useState<string | null>(null);
  // "new" opens the form empty; a fish opens it for editing.
  const [editing, setEditing] = React.useState<Fish | "new" | null>(null);
  const [retiring, setRetiring] = React.useState<Fish | null>(null);
  // Only the latest list request may write to state; a slow earlier one is dropped.
  const latestRequest = React.useRef(0);

  // The search box drives `query` after a pause in typing. A single character
  // is not searched for; the list stays as it was until there are two.
  React.useEffect(() => {
    const text = typed.trim();
    if (text.length > 0 && [...text].length < MIN_QUERY_LENGTH) {
      return;
    }
    const timer = window.setTimeout(() => setQuery(text), SEARCH_DELAY_MS);
    return () => window.clearTimeout(timer);
  }, [typed]);

  const load = React.useCallback(async (q: string, filter: CategoryFilter, cursor: string | null) => {
    const request = ++latestRequest.current;
    setLoading(true);
    setError(null);
    try {
      const {
        data,
        error: apiError,
        response,
      } = await api.GET("/v1/admin/fish", {
        params: {
          query: {
            q: q || undefined,
            category: filter === "all" ? undefined : filter,
            limit: PAGE_SIZE,
            cursor: cursor ?? undefined,
          },
        },
      });
      if (request !== latestRequest.current) {
        return;
      }
      if (!data) {
        setError(describeError(apiError, response));
        return;
      }
      setFish((current) => (cursor ? [...current, ...data.items] : data.items));
      setNextCursor(data.next_cursor);
    } catch {
      if (request === latestRequest.current) {
        setError(NETWORK_ERROR);
      }
    } finally {
      if (request === latestRequest.current) {
        setLoading(false);
      }
    }
  }, []);

  React.useEffect(() => {
    void load(query, category, null);
  }, [query, category, load]);

  const setActive = async (target: Fish, active: boolean) => {
    setBusyId(target.id);
    setError(null);
    try {
      const { data, error: apiError, response } = await api.PATCH("/v1/admin/fish/{id}", {
        params: { path: { id: target.id } },
        body: { is_active: active },
      });
      if (!data) {
        setError(`${target.names.en}: ${describeError(apiError, response)}`);
        return;
      }
      setFish((current) => current.map((f) => (f.id === data.id ? data : f)));
      setRetiring(null);
    } catch {
      setError(NETWORK_ERROR);
    } finally {
      setBusyId(null);
    }
  };

  const saved = (updated: Fish) => {
    if (editing === "new") {
      // A new fish belongs somewhere in the alphabetical list; reloading puts it there.
      void load(query, category, null);
    } else {
      setFish((current) => current.map((f) => (f.id === updated.id ? updated : f)));
    }
    setEditing(null);
  };

  const searching = query !== "";
  const tooShort = typed.trim().length > 0 && [...typed.trim()].length < MIN_QUERY_LENGTH;

  return (
    <section aria-label="Fish catalogue">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <h1 className="text-2xl text-text">Fish catalogue</h1>
          <p className="mt-1 text-sm text-text-secondary">
            The fish every store chooses from. Stores set their own price and stock.
          </p>
        </div>
        <Button size="sm" onClick={() => setEditing("new")}>
          Add fish
        </Button>
      </div>

      <div className="mt-6 max-w-md">
        <label htmlFor="fish-search" className="sr-only">
          Search the catalogue
        </label>
        <Input
          id="fish-search"
          type="search"
          value={typed}
          onChange={(event) => setTyped(event.target.value)}
          placeholder="Search by name, in English or Bengali"
          aria-describedby={tooShort ? "fish-search-hint" : undefined}
        />
        {tooShort ? (
          <p id="fish-search-hint" className="mt-2 text-sm text-text-secondary">
            Type at least {MIN_QUERY_LENGTH} characters to search.
          </p>
        ) : null}
      </div>

      <div role="group" aria-label="Filter by category" className="mt-4 flex flex-wrap gap-2">
        {[{ value: "all" as const, label: "All" }, ...CATEGORIES].map((option) => (
          <button
            key={option.value}
            type="button"
            aria-pressed={category === option.value}
            onClick={() => setCategory(option.value)}
            className={cn(
              "h-10 rounded-chip border px-4 text-sm font-heading transition-colors",
              category === option.value
                ? "border-primary bg-primary text-primary-foreground"
                : "border-border bg-surface text-text-secondary hover:bg-primary-soft",
            )}
          >
            {option.label}
          </button>
        ))}
      </div>

      {error ? (
        <p role="alert" className="mt-4 rounded-card bg-danger-soft p-4 text-sm text-danger">
          {error}
        </p>
      ) : null}

      <Card className="mt-4 p-0">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Fish</TableHead>
              <TableHead>Category</TableHead>
              <TableHead>Also known as</TableHead>
              <TableHead>Status</TableHead>
              <TableHead className="text-right">Actions</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {fish.map((f) => (
              <TableRow key={f.id}>
                <TableCell>
                  {/* On a block inside the cell: a table cell ignores min-width. */}
                  <div className="min-w-44">
                    <p className="font-heading">{f.names.en}</p>
                    {f.names.bn ? (
                      <p lang="bn" className="text-text-secondary">
                        {f.names.bn}
                      </p>
                    ) : null}
                  </div>
                </TableCell>
                <TableCell>
                  {CATEGORY_LABEL[f.category]}
                  <span className="block text-sm text-text-secondary">{HABITAT_LABEL[f.habitat]}</span>
                </TableCell>
                <TableCell className="max-w-72 text-text-secondary">
                  {f.aliases.length > 0 ? f.aliases.join(", ") : "—"}
                </TableCell>
                <TableCell>
                  <Badge tone={f.is_active ? "success" : "neutral"}>{f.is_active ? "Active" : "Retired"}</Badge>
                </TableCell>
                <TableCell>
                  <div className="flex justify-end gap-2">
                    <Button variant="ghost" size="sm" onClick={() => setEditing(f)}>
                      Edit
                    </Button>
                    {f.is_active ? (
                      <Button variant="secondary" size="sm" disabled={busyId === f.id} onClick={() => setRetiring(f)}>
                        Retire
                      </Button>
                    ) : (
                      <Button size="sm" disabled={busyId === f.id} onClick={() => void setActive(f, true)}>
                        Restore
                      </Button>
                    )}
                  </div>
                </TableCell>
              </TableRow>
            ))}
            {fish.length === 0 ? (
              <TableRow>
                <TableCell colSpan={5} className="py-10 text-center text-text-secondary">
                  {loading
                    ? "Loading the catalogue…"
                    : error
                      ? "The catalogue could not be loaded."
                      : searching
                        ? `No fish match “${query}”.`
                        : "No fish in this category."}
                </TableCell>
              </TableRow>
            ) : null}
          </TableBody>
        </Table>
      </Card>

      {error && fish.length === 0 && !loading ? (
        <Button variant="secondary" className="mt-4" onClick={() => void load(query, category, null)}>
          Try again
        </Button>
      ) : null}
      {nextCursor ? (
        <Button
          variant="secondary"
          className="mt-4"
          disabled={loading}
          onClick={() => void load(query, category, nextCursor)}
        >
          {loading ? "Loading…" : "Load more"}
        </Button>
      ) : null}

      <Dialog open={editing !== null} onOpenChange={(open) => (open ? undefined : setEditing(null))}>
        {editing !== null ? (
          <FishForm
            // A fresh form per fish, so one fish's unsaved edits never show on another.
            key={editing === "new" ? "new" : editing.id}
            fish={editing === "new" ? null : editing}
            onSaved={saved}
            onCancel={() => setEditing(null)}
          />
        ) : null}
      </Dialog>

      <Dialog
        open={retiring !== null}
        onOpenChange={(open) => {
          if (!open && busyId === null) {
            setRetiring(null);
          }
        }}
      >
        {retiring ? (
          <DialogContent>
            <DialogTitle>Retire {retiring.names.en}?</DialogTitle>
            <DialogDescription>
              It leaves the public catalogue and stores can no longer add it. Listings and orders that already use it
              are kept, and you can restore it at any time.
            </DialogDescription>
            <DialogFooter>
              <Button variant="secondary" size="sm" disabled={busyId !== null} onClick={() => setRetiring(null)}>
                Cancel
              </Button>
              <Button
                variant="destructive"
                size="sm"
                disabled={busyId !== null}
                onClick={() => void setActive(retiring, false)}
              >
                Retire fish
              </Button>
            </DialogFooter>
          </DialogContent>
        ) : null}
      </Dialog>
    </section>
  );
}

export { FishCatalogue };
