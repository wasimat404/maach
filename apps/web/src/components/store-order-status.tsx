"use client";

import type { Schemas } from "@maach/api-client";

import { statusTone } from "@/components/order-status";
import { Badge } from "@/components/ui/badge";
import { useT } from "@/lib/i18n/provider";

/**
 * An order's status as the shop reads it. The colours are the customer's; the
 * words are the shop's own: what a customer sees as "Waiting for the shop" is,
 * behind the counter, simply "New".
 */
function StoreOrderStatus({ status }: { status: Schemas["OrderStatus"] }) {
  const t = useT().store.orders.status;
  return (
    <Badge tone={statusTone(status)} live={status === "placed"}>
      {t[status]}
    </Badge>
  );
}

export { StoreOrderStatus };
