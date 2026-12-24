"use client";

import type { Schemas } from "@maach/api-client";

import { Badge } from "@/components/ui/badge";
import { useT } from "@/lib/i18n/provider";
import { isFinal } from "@/lib/order-stream";
import { orders as english } from "@/messages/en/orders";

type Status = Schemas["OrderStatus"];

type Tone = "success" | "info" | "warning" | "danger" | "neutral";

// How each status is coloured. What it is called on screen is in the
// dictionary (`orders.status`): `label` is the full wording, for a heading;
// `short` is for a chip. The colours follow the approved order list: amber
// while someone has work to do on it (the shop to answer, the fish to be
// prepared), blue while it is simply moving along, green once it has arrived,
// red if it fell through.
const STATUS: Record<Status, { tone: Tone }> = {
  created: { tone: "warning" },
  placed: { tone: "warning" },
  accepted: { tone: "info" },
  preparing: { tone: "warning" },
  ready_for_pickup: { tone: "info" },
  out_for_delivery: { tone: "info" },
  delivered: { tone: "success" },
  payment_failed: { tone: "danger" },
  declined: { tone: "danger" },
  cancelled: { tone: "danger" },
};

/**
 * What a status is called in English, for the staff screens. A customer's
 * screen takes it from its own language: `useT().orders.status`.
 */
function statusLabel(status: Status): string {
  return english.status[status].label;
}

/** The colour family a status is shown in, wherever it is shown. */
function statusTone(status: Status): Tone {
  return STATUS[status].tone;
}

/** The small capital-letter chip of the approved order list: "OUT FOR DELIVERY". */
function OrderStatusChip({ status }: { status: Status }) {
  const t = useT().orders.status;
  return (
    <Badge tone={STATUS[status].tone} className="px-3 py-1.5 text-2xs uppercase tracking-wide">
      {t[status].short}
    </Badge>
  );
}

// An order that can still change carries the live dot. Only the staff's order
// desk shows this badge, so it is in English like the rest of that screen.
function OrderStatusBadge({ status }: { status: Status }) {
  return (
    <Badge tone={STATUS[status].tone} live={!isFinal(status)}>
      {statusLabel(status)}
    </Badge>
  );
}

export { OrderStatusBadge, OrderStatusChip, statusLabel, statusTone };
