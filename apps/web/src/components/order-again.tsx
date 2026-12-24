"use client";

import * as React from "react";
import { useRouter } from "next/navigation";
import { Repeat } from "lucide-react";
import type { Schemas } from "@maach/api-client";

import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogTitle } from "@/components/ui/dialog";
import { api, describeError } from "@/lib/api";
import { getCart, replaceCart } from "@/lib/cart";
import { useNames, useT } from "@/lib/i18n/provider";
import { planReorder, type Reorder } from "@/lib/reorder";
import type { Messages } from "@/messages";

type Order = Schemas["Order"];
type Item = Schemas["ShopItem"];

// A shop's page comes fifty listings at a time. Ten pages is more fish than
// any counter holds; past that the search for an old line stops.
const PAGE_SIZE = 50;
const MAX_PAGES = 10;

/**
 * Every listing the shop has today, read page by page. A failure is thrown as
 * a sentence from `errors`, the customer's language.
 */
async function listingsOf(slug: string, errors: Messages["errors"]): Promise<Item[]> {
  const items: Item[] = [];
  let cursor: string | undefined;
  for (let page = 0; page < MAX_PAGES; page++) {
    const { data, error, response } = await api.GET("/v1/vendors/{slug}", {
      params: { path: { slug }, query: { limit: PAGE_SIZE, cursor } },
      // The shop's page may be kept by the browser for half a minute. Someone
      // browsing can live with that; a cart built from it should not start
      // out stale, so this asks the server.
      cache: "no-store",
    });
    if (!data) {
      throw new Error(describeError(error, response, errors));
    }
    items.push(...data.items);
    if (!data.next_cursor) {
      break;
    }
    cursor = data.next_cursor;
  }
  return items;
}

/**
 * "Order again" on a finished order: puts the same fish, cuts and weights in
 * the cart from the shop's listings as they are today. It asks before
 * replacing a cart that already holds something, and says which fish could
 * not come along.
 */
function OrderAgain({ order }: { order: Order }) {
  const router = useRouter();
  const words = useT();
  const t = words.orders.again;
  const named = useNames();
  const [busy, setBusy] = React.useState(false);
  const [error, setError] = React.useState<string | null>(null);
  // Set while the customer is being asked or told something about the plan.
  const [plan, setPlan] = React.useState<Reorder | null>(null);

  const store = { id: order.store.id, slug: order.store.slug, name: order.store.name };

  const start = async () => {
    setBusy(true);
    setError(null);
    try {
      const next = planReorder(order, await listingsOf(order.store.slug, words.errors));
      // Straight to the cart when there is nothing to ask and nothing to tell.
      if (next.lines.length > 0 && next.missing.length === 0 && getCart() === null) {
        replaceCart(store, next.lines);
        router.push("/cart");
        return;
      }
      setPlan(next);
    } catch (reason) {
      setError(reason instanceof Error && reason.message ? reason.message : words.errors.network);
    } finally {
      setBusy(false);
    }
  };

  const confirm = () => {
    if (plan) {
      replaceCart(store, plan.lines);
      router.push("/cart");
    }
  };

  const held = getCart();
  const missing = plan ? plan.missing.map((names) => named(names).name) : [];

  return (
    <>
      <Button variant="secondary" fullWidth className="mt-6" disabled={busy} onClick={() => void start()}>
        <Repeat aria-hidden="true" />
        {busy ? t.checking : t.button}
      </Button>
      {error ? (
        <p role="alert" className="mt-3 rounded-card bg-danger-soft p-4 text-sm text-danger">
          {error}
        </p>
      ) : null}

      <Dialog open={plan !== null} onOpenChange={(open) => (open ? undefined : setPlan(null))}>
        {plan ? (
          <DialogContent>
            {plan.lines.length === 0 ? (
              <>
                <DialogTitle>{t.nothing.title}</DialogTitle>
                <DialogDescription>{t.nothing.line(order.store.name, missing)}</DialogDescription>
                <DialogFooter>
                  <Button onClick={() => setPlan(null)}>{t.nothing.close}</Button>
                </DialogFooter>
              </>
            ) : (
              <>
                <DialogTitle>{held ? t.replace.title : t.partly.title}</DialogTitle>
                <DialogDescription>
                  {held ? `${t.replace.line(held.store.name)} ` : ""}
                  {missing.length > 0 ? t.partly.line(order.store.name, missing, plan.lines.length) : ""}
                </DialogDescription>
                <DialogFooter>
                  <Button variant="secondary" onClick={() => setPlan(null)}>
                    {held ? t.replace.keep : t.partly.keep}
                  </Button>
                  <Button onClick={confirm}>{held ? t.replace.confirm : t.partly.confirm}</Button>
                </DialogFooter>
              </>
            )}
          </DialogContent>
        ) : null}
      </Dialog>
    </>
  );
}

export { OrderAgain };
