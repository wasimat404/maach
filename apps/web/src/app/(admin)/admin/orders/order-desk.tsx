"use client";

import * as React from "react";
import type { Schemas } from "@maach/api-client";

import { AfterCut } from "@/components/after-cut";
import { OrderStatusBadge, statusLabel } from "@/components/order-status";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { api, describeError, NETWORK_ERROR } from "@/lib/api";
import { dateTime, rupees, weight } from "@/lib/format";
import { isFinal } from "@/lib/order-stream";
import { cn } from "@/lib/utils";

import { IssueDesk } from "./issue-desk";
import { ReviewModeration } from "./review-moderation";

type Order = Schemas["Order"];
type Status = Schemas["OrderStatus"];

// The statuses an order can be in today, in the order they happen. `created`
// and `payment_failed` belong to online payment and are not offered as filters
// until orders can reach them.
const FILTERS: readonly Status[] = [
  "placed",
  "accepted",
  "preparing",
  "ready_for_pickup",
  "out_for_delivery",
  "delivered",
  "declined",
  "cancelled",
];

/**
 * What the list is narrowed to: nothing, one status, or the orders with a
 * problem reported that nobody has answered yet.
 */
type Narrowing = Status | "all" | "problems";

const MAX_REASON_LENGTH = 200;

/** The platform's view of orders: every store's, filterable, cancellable. */
function OrderDesk() {
  const [filter, setFilter] = React.useState<Narrowing>("all");
  const [orders, setOrders] = React.useState<Order[]>([]);
  const [nextCursor, setNextCursor] = React.useState<string | null>(null);
  const [loading, setLoading] = React.useState(true);
  const [error, setError] = React.useState<string | null>(null);
  const [openId, setOpenId] = React.useState<string | null>(null);
  const latestRequest = React.useRef(0);

  const load = React.useCallback(
    async (cursor: string | null, shown: Order[]) => {
      const request = ++latestRequest.current;
      setLoading(true);
      setError(null);
      try {
        const { data, error: failure, response } = await api.GET("/v1/admin/orders", {
          params: {
            query: {
              status: filter === "all" || filter === "problems" ? undefined : [filter],
              issue: filter === "problems" ? "open" : undefined,
              cursor: cursor ?? undefined,
            },
          },
        });
        if (request !== latestRequest.current) {
          return;
        }
        if (data) {
          setOrders([...shown, ...data.items]);
          setNextCursor(data.next_cursor);
        } else {
          setError(describeError(failure, response));
        }
      } catch {
        if (request === latestRequest.current) {
          setError(NETWORK_ERROR);
        }
      } finally {
        if (request === latestRequest.current) {
          setLoading(false);
        }
      }
    },
    [filter],
  );

  React.useEffect(() => {
    void load(null, []);
  }, [load]);

  return (
    <>
      <h1 className="text-2xl text-text">Orders</h1>
      <p className="mt-1 text-sm text-text-secondary">Every store&apos;s orders, newest first.</p>

      <div role="group" aria-label="Filter by status" className="mt-6 flex flex-wrap gap-2">
        {(["all", "problems", ...FILTERS] as const).map((option) => (
          <button
            key={option}
            type="button"
            aria-pressed={filter === option}
            onClick={() => setFilter(option)}
            className={cn(
              "h-10 rounded-chip border px-4 text-sm font-heading transition-colors",
              filter === option
                ? "border-primary bg-primary text-primary-foreground"
                : "border-border bg-surface text-text-secondary hover:bg-primary-soft",
            )}
          >
            {option === "all" ? "All" : option === "problems" ? "Problems waiting" : statusLabel(option)}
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
              <TableHead>Order</TableHead>
              <TableHead>Store</TableHead>
              <TableHead>Placed</TableHead>
              <TableHead className="text-right">Total</TableHead>
              <TableHead>Status</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {orders.map((order) => (
              <TableRow key={order.id}>
                <TableCell>
                  <button type="button" className="font-heading text-primary" onClick={() => setOpenId(order.id)}>
                    {order.number}
                  </button>
                </TableCell>
                <TableCell>{order.store.name}</TableCell>
                <TableCell className="whitespace-nowrap text-text-secondary">{dateTime(order.created_at)}</TableCell>
                <TableCell className="text-right">{rupees(order.total_paise)}</TableCell>
                <TableCell>
                  <OrderStatusBadge status={order.status} />
                  {order.issue?.status === "open" ? (
                    <span className="ml-2 inline-flex h-6 items-center rounded-chip bg-warning-soft px-2 text-xs font-heading text-warning">
                      Problem reported
                    </span>
                  ) : null}
                </TableCell>
              </TableRow>
            ))}
            {orders.length === 0 ? (
              <TableRow>
                <TableCell colSpan={5} className="py-10 text-center text-text-secondary">
                  {loading
                    ? "Loading…"
                    : filter === "all"
                      ? "No orders yet."
                      : filter === "problems"
                        ? "No reported problem is waiting for an answer."
                        : `No orders are ${statusLabel(filter).toLowerCase()}.`}
                </TableCell>
              </TableRow>
            ) : null}
          </TableBody>
        </Table>
      </Card>

      {nextCursor ? (
        <Button variant="secondary" className="mt-4" disabled={loading} onClick={() => void load(nextCursor, orders)}>
          {loading ? "Loading…" : "Load more"}
        </Button>
      ) : null}

      <Dialog open={openId !== null} onOpenChange={(next) => (next ? undefined : setOpenId(null))}>
        {openId ? (
          <OrderDetail
            key={openId}
            id={openId}
            onChanged={(changed) => setOrders((list) => list.map((o) => (o.id === changed.id ? changed : o)))}
            onClose={() => setOpenId(null)}
          />
        ) : null}
      </Dialog>
    </>
  );
}

interface OrderDetailProps {
  id: string;
  onChanged: (order: Order) => void;
  onClose: () => void;
}

/** One order in full, with its history and what an admin can do to it: cancel it, answer a reported problem. */
function OrderDetail({ id, onChanged, onClose }: OrderDetailProps) {
  const [order, setOrder] = React.useState<Order | null>(null);
  const [error, setError] = React.useState<string | null>(null);
  const [reason, setReason] = React.useState("");
  const [cancelling, setCancelling] = React.useState(false);

  React.useEffect(() => {
    let cancelled = false;
    api
      .GET("/v1/admin/orders/{id}", { params: { path: { id } } })
      .then(({ data, error: failure, response }) => {
        if (cancelled) {
          return;
        }
        if (data) {
          setOrder(data);
        } else {
          setError(describeError(failure, response));
        }
      })
      .catch(() => {
        if (!cancelled) {
          setError(NETWORK_ERROR);
        }
      });
    return () => {
      cancelled = true;
    };
  }, [id]);

  const cancel = async () => {
    setCancelling(true);
    setError(null);
    try {
      const { data, error: failure, response } = await api.POST("/v1/admin/orders/{id}/cancel", {
        params: { path: { id } },
        body: { reason: reason.trim() },
      });
      if (data) {
        setOrder(data);
        setReason("");
        onChanged(data);
      } else {
        setError(describeError(failure, response));
      }
    } catch {
      setError(NETWORK_ERROR);
    } finally {
      setCancelling(false);
    }
  };

  return (
    <DialogContent className="max-h-[90dvh] max-w-lg overflow-y-auto">
      <DialogTitle>{order ? `Order ${order.number}` : "Order"}</DialogTitle>
      <DialogDescription>
        {order ? `${order.store.name} · ${statusLabel(order.status)}` : error ? "" : "Loading…"}
      </DialogDescription>

      {order ? (
        <div className="mt-4 grid gap-4 text-sm">
          <section>
            <h3 className="font-heading text-text">Items</h3>
            <ul className="mt-2 grid gap-1">
              {order.items.map((item) => (
                <li key={`${item.vendor_item_id}:${item.cut_code}`}>
                  <div className="flex justify-between gap-3">
                    <span>
                      {item.names.en}, {weight(item.quantity_grams)}
                      <span className="text-text-secondary"> · {item.cut_names.en}</span>
                    </span>
                    <span>{rupees(item.line_total_paise)}</span>
                  </div>
                  {/* What the customer was told the cut would leave: the first thing to look at in a complaint about weight. */}
                  <AfterCut
                    grams={item.quantity_grams}
                    afterCutPercent={item.after_cut_percent}
                    piecesPerKg={item.pieces_per_kg}
                  />
                </li>
              ))}
            </ul>
            <p className="mt-2 flex justify-between border-t border-border pt-2 font-heading">
              <span>
                Total <span className="font-body text-text-secondary">(delivery {rupees(order.delivery_fee_paise)})</span>
              </span>
              <span>{rupees(order.total_paise)}</span>
            </p>
            <p className="mt-1 text-text-secondary">
              {order.payment_method === "cod" ? "Cash on delivery" : "Paid online"} · {order.payment_status.replaceAll("_", " ")}
            </p>
            {/* What the shop says it took, which need not be the bill. */}
            {order.cash ? (
              <p className="tabular mt-1 text-text-secondary">
                Shop recorded {rupees(order.cash.collected_paise)} of {rupees(order.cash.due_paise)} on {dateTime(order.cash.collected_at)}
                {order.cash.note ? `: ${order.cash.note}` : ""}
              </p>
            ) : order.status === "delivered" && order.payment_method === "cod" ? (
              <p className="mt-1 text-warning">Delivered; the shop has not recorded the cash.</p>
            ) : null}
          </section>

          <section>
            <h3 className="font-heading text-text">Delivery</h3>
            <p className="mt-2 text-text-secondary">
              {[order.address.line1, order.address.line2, order.address.landmark, order.address.city, order.address.pincode]
                .filter(Boolean)
                .join(", ")}
            </p>
            <p className="mt-1 text-text-secondary">
              Customer {order.customer_phone ?? "has no phone on file"} · Store {order.store.phone}
            </p>
            {order.customer_note ? <p className="mt-1 text-text-secondary">Note: {order.customer_note}</p> : null}
          </section>

          <section>
            <h3 className="font-heading text-text">History</h3>
            <ol className="mt-2 grid gap-1">
              {(order.events ?? []).map((event) => (
                <li key={event.id} className="flex justify-between gap-3">
                  <span>
                    {statusLabel(event.to_status)}
                    <span className="text-text-secondary">
                      {" "}
                      · by {event.actor_role}
                      {event.note ? ` · ${event.note}` : ""}
                    </span>
                  </span>
                  <span className="shrink-0 whitespace-nowrap text-text-secondary">{dateTime(event.created_at)}</span>
                </li>
              ))}
            </ol>
          </section>

          <IssueDesk
            order={order}
            onChanged={(changed) => {
              setOrder(changed);
              onChanged(changed);
            }}
          />

          {order.review ? (
            <ReviewModeration review={order.review} onChanged={(review) => setOrder({ ...order, review })} />
          ) : null}

          {isFinal(order.status) ? null : (
            <form
              className="border-t border-border pt-4"
              onSubmit={(event) => {
                event.preventDefault();
                if (reason.trim() && !cancelling) {
                  void cancel();
                }
              }}
            >
              <label htmlFor="cancel-reason" className="font-heading text-text">
                Cancel this order
              </label>
              <p className="mt-1 text-text-secondary">The reason goes into the order&apos;s history. The fish goes back on sale.</p>
              <Input
                id="cancel-reason"
                className="mt-2"
                value={reason}
                maxLength={MAX_REASON_LENGTH}
                onChange={(event) => setReason(event.target.value)}
                placeholder="Why is it being cancelled?"
              />
              <Button type="submit" variant="destructive" className="mt-3" disabled={!reason.trim() || cancelling}>
                {cancelling ? "Cancelling…" : "Cancel order"}
              </Button>
            </form>
          )}
        </div>
      ) : null}

      {error ? (
        <p role="alert" className="mt-4 rounded-card bg-danger-soft p-4 text-sm text-danger">
          {error}
        </p>
      ) : null}

      <DialogFooter>
        <Button variant="secondary" onClick={onClose}>
          Close
        </Button>
      </DialogFooter>
    </DialogContent>
  );
}

export { OrderDesk };
