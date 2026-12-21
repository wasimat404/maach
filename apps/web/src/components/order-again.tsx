"use client";

import * as React from "react";
import { useRouter } from "next/navigation";
import { Repeat } from "lucide-react";
import type { Schemas } from "@maach/api-client";

import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogTitle } from "@/components/ui/dialog";
import { api, describeError, NETWORK_ERROR } from "@/lib/api";
import { getCart, replaceCart } from "@/lib/cart";
import { planReorder, type Reorder } from "@/lib/reorder";

type Order = Schemas["Order"];
type Item = Schemas["ShopItem"];

// A shop's page comes fifty listings at a time. Ten pages is more fish than
// any counter holds; past that the search for an old line stops.
const PAGE_SIZE = 50;
const MAX_PAGES = 10;

/** Every listing the shop has today, read page by page. */
async function listingsOf(slug: string): Promise<Item[]> {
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
      throw new Error(describeError(error, response));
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
  const [busy, setBusy] = React.useState(false);
  const [error, setError] = React.useState<string | null>(null);
  // Set while the customer is being asked or told something about the plan.
  const [plan, setPlan] = React.useState<Reorder | null>(null);

  const store = { id: order.store.id, slug: order.store.slug, name: order.store.name };

  const start = async () => {
    setBusy(true);
    setError(null);
    try {
      const next = planReorder(order, await listingsOf(order.store.slug));
      // Straight to the cart when there is nothing to ask and nothing to tell.
      if (next.lines.length > 0 && next.missing.length === 0 && getCart() === null) {
        replaceCart(store, next.lines);
        router.push("/cart");
        return;
      }
      setPlan(next);
    } catch (reason) {
      setError(reason instanceof Error && reason.message ? reason.message : NETWORK_ERROR);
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

  const replacing = getCart() !== null;

  return (
    <>
      <Button variant="secondary" fullWidth className="mt-6" disabled={busy} onClick={() => void start()}>
        <Repeat aria-hidden="true" />
        {busy ? "Checking what is on sale…" : "Order again"}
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
                <DialogTitle>Not on sale today</DialogTitle>
                <DialogDescription>
                  {order.store.name} does not have {plan.missing.join(", ")} right now. Nothing was added to your cart.
                </DialogDescription>
                <DialogFooter>
                  <Button onClick={() => setPlan(null)}>Close</Button>
                </DialogFooter>
              </>
            ) : (
              <>
                <DialogTitle>{replacing ? "Replace your cart?" : "Some of it is not on sale today"}</DialogTitle>
                <DialogDescription>
                  {replacing ? `Your cart has fish from ${getCart()?.store.name}; ordering again will empty it first. ` : ""}
                  {plan.missing.length > 0
                    ? `${order.store.name} does not have ${plan.missing.join(", ")} right now, so ${plan.lines.length === 1 ? "only one thing" : `only ${plan.lines.length} things`} will go in.`
                    : ""}
                </DialogDescription>
                <DialogFooter>
                  <Button variant="secondary" onClick={() => setPlan(null)}>
                    {replacing ? "Keep my cart" : "Cancel"}
                  </Button>
                  <Button onClick={confirm}>{replacing ? "Replace it" : "Add what there is"}</Button>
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
