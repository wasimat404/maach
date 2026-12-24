"use client";

import * as React from "react";
import Image from "next/image";
import Link from "next/link";
import { Pencil, Search } from "lucide-react";

import { ListSkeleton } from "@/components/list-skeleton";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { api, describeError } from "@/lib/api";
import { useAgainWhenOnline } from "@/lib/connection";
import { rupees } from "@/lib/format";
import { useFormat, useNames, useT } from "@/lib/i18n/provider";
import { arrange, countByShelf, markedDown, namesOf, shelfOf, type Listing, type ListingSort, type Shelf } from "@/lib/listings";
import { stagger } from "@/lib/motion";
import { usePicture } from "@/lib/use-picture";
import { cn } from "@/lib/utils";
import type { Messages } from "@/messages";

type Loaded = { status: "loading" } | { status: "failed"; message: string } | { status: "ready"; items: Listing[] };

const SORTS: readonly ListingSort[] = ["recent", "name", "price", "stock"];

// The API gives a shop's listings a hundred at a time. A fish shop has a few
// dozen; five pages is far more than any has, and a bound on what is asked.
const PAGE = 100;
const MOST_PAGES = 5;

/** Every listing the shop has, or the words for why they could not be had. */
async function everyListing(errors: Messages["errors"]): Promise<{ items: Listing[] } | { refused: string }> {
  const items: Listing[] = [];
  let cursor: string | undefined;
  for (let page = 0; page < MOST_PAGES; page++) {
    const { data, error, response } = await api.GET("/v1/vendor/items", { params: { query: { limit: PAGE, cursor } } });
    if (!data) {
      return { refused: describeError(error, response, errors) };
    }
    items.push(...data.items);
    if (!data.next_cursor) {
      break;
    }
    cursor = data.next_cursor;
  }
  return { items };
}

/**
 * The shop's listings, to the approved "My Products" frame: a search box, a
 * chip for each state with its count, and a card per listing with its
 * photograph, price and stock. The pencil opens the listing to change it.
 */
function ProductsScreen() {
  const words = useT();
  const t = words.store.products;
  const errors = words.errors;
  const named = useNames();
  const [loaded, setLoaded] = React.useState<Loaded>({ status: "loading" });
  const [shelf, setShelf] = React.useState<Shelf>("all");
  const [typed, setTyped] = React.useState("");
  const [sort, setSort] = React.useState<ListingSort>("recent");

  const load = React.useCallback(async () => {
    try {
      const answer = await everyListing(errors);
      setLoaded("items" in answer ? { status: "ready", items: answer.items } : { status: "failed", message: answer.refused });
    } catch {
      setLoaded({ status: "failed", message: errors.network });
    }
  }, [errors]);
  React.useEffect(() => {
    void load();
  }, [load]);
  useAgainWhenOnline(loaded.status === "failed", () => void load());

  const items = loaded.status === "ready" ? loaded.items : [];
  const counts = countByShelf(items);
  const shown = arrange(items, { shelf, typed, sort }, (item) => named(namesOf(item)).name);
  // "Hidden" is offered only when something is: most shops never hide a fish.
  const shelves: Shelf[] = counts.hidden > 0 ? ["all", "active", "out", "hidden"] : ["all", "active", "out"];

  return (
    <main className="px-gutter pb-6 pt-8">
      <header className="flex items-start justify-between gap-4">
        <div>
          <h1 className="text-[1.75rem] leading-tight text-text">{t.title}</h1>
          <p className="mt-2 text-sm text-text-secondary">{t.lead}</p>
        </div>
        <Button asChild size="sm" className="shrink-0">
          <Link href="/vendor/products/new" aria-label={t.addLabel}>
            {t.add}
          </Link>
        </Button>
      </header>

      <label htmlFor="listing-search" className="sr-only">
        {t.searchLabel}
      </label>
      <div className="relative mt-6">
        <Search className="pointer-events-none absolute left-4 top-1/2 size-5 -translate-y-1/2 text-text-secondary" aria-hidden="true" />
        <input
          id="listing-search"
          type="search"
          value={typed}
          maxLength={40}
          onChange={(event) => setTyped(event.target.value)}
          placeholder={t.search}
          className="h-[3.25rem] w-full rounded-field border border-border bg-surface pl-12 pr-4 text-base text-text transition-shadow duration-200 ease-soft placeholder:text-text-muted focus-visible:border-primary focus-visible:outline-none focus-visible:ring-4 focus-visible:ring-ring/15"
        />
      </div>

      <div role="radiogroup" aria-label={t.filters.label} className="-mx-gutter mt-4 flex gap-2 overflow-x-auto px-gutter pb-1">
        {shelves.map((option) => (
          <button
            key={option}
            type="button"
            role="radio"
            aria-checked={shelf === option}
            onClick={() => setShelf(option)}
            className={cn(
              "h-10 shrink-0 rounded-button border px-4 text-sm font-medium transition-colors duration-200 ease-soft focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
              shelf === option ? "border-primary bg-primary font-heading text-primary-foreground" : "border-border bg-surface text-text",
            )}
          >
            <span className="tabular">{t.filters[option](counts[option])}</span>
          </button>
        ))}
      </div>

      <div className="mt-6 flex items-center justify-between gap-3">
        <h2 className="text-xs font-heading uppercase tracking-wide text-text-secondary">{t.heading}</h2>
        <label className="flex items-center gap-1 text-sm font-heading text-primary">
          {t.sortLabel}:
          <select
            value={sort}
            onChange={(event) => setSort(event.target.value as ListingSort)}
            className="rounded-button bg-transparent py-1 font-heading text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          >
            {SORTS.map((option) => (
              <option key={option} value={option}>
                {t.sorts[option]}
              </option>
            ))}
          </select>
        </label>
      </div>

      <div className="mt-3" aria-live="polite">
        {loaded.status === "loading" ? <ListSkeleton label={words.chrome.loading} /> : null}
        {loaded.status === "failed" ? (
          <div>
            <p role="alert" className="rounded-card bg-danger-soft p-4 text-sm text-danger">
              {t.failed} {loaded.message}
            </p>
            <Button variant="secondary" className="mt-4" onClick={() => void load()}>
              {words.chrome.tryAgain}
            </Button>
          </div>
        ) : null}
        {loaded.status === "ready" && shown.length === 0 ? (
          <p className="rounded-card border border-dashed border-border p-6 text-center text-sm text-text-secondary">
            {items.length === 0 ? t.none : t.noMatch}
          </p>
        ) : null}
        <ul className="grid gap-card-gap">
          {shown.map((item, index) => (
            <li key={item.id} className="animate-rise" style={stagger(index)}>
              <ListingCard item={item} />
            </li>
          ))}
        </ul>
      </div>
    </main>
  );
}

function ListingCard({ item }: { item: Listing }) {
  const words = useT();
  const t = words.store.products;
  const f = useFormat();
  const named = useNames();
  const photo = usePicture()(item.fish);
  const name = named(namesOf(item)).name;
  const firstCut = item.cuts[0];
  const cut = item.cuts.length === 1 && firstCut ? words.store.cuts[firstCut.code] : t.cuts(item.cuts.length);
  // Read when the card is drawn: a deal that ends while the list is open is right again on the next visit.
  const off = markedDown(item, Date.now());
  const shelf = shelfOf(item);

  return (
    <article className="relative flex gap-4 rounded-tile border border-border bg-card p-3 shadow-card">
      <Image src={photo.image} alt={photo.alt} placeholder="blur" sizes="112px" className="h-32 w-28 shrink-0 rounded-[14px] object-cover" />
      <div className="min-w-0 flex-1 py-1 pr-9">
        <h3 className="truncate text-lg font-heading text-text">{name}</h3>
        <p className="mt-0.5 truncate text-sm text-text-secondary">
          {cut} • {t.perKg}
        </p>
        <p className="tabular mt-2 text-xl font-heading text-text">{rupees(item.price_per_kg_paise)}</p>
        <div className="mt-2 flex flex-wrap gap-2">
          {shelf === "active" ? (
            <Badge tone="success">{t.stock(f.weight(item.stock_grams))}</Badge>
          ) : shelf === "out" ? (
            <Badge tone="warning">{t.outOfStock}</Badge>
          ) : (
            <Badge tone="neutral">{t.hidden}</Badge>
          )}
          {off !== null ? <Badge tone="danger">{t.deal(off)}</Badge> : null}
        </div>
      </div>
      <Link
        href={`/vendor/products/${item.id}`}
        aria-label={t.edit(name)}
        data-ripple=""
        className="absolute bottom-3 right-3 flex size-11 items-center justify-center rounded-chip text-primary transition-transform duration-200 ease-soft active:scale-90 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
      >
        <Pencil className="size-5" aria-hidden="true" />
      </Link>
    </article>
  );
}

export { ProductsScreen };
