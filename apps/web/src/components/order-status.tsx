import type { Schemas } from "@maach/api-client";

import { Badge } from "@/components/ui/badge";
import { isFinal } from "@/lib/order-stream";

type Status = Schemas["OrderStatus"];

// What each status is called on screen, and how it is coloured.
const STATUS: Record<Status, { label: string; tone: "success" | "warning" | "danger" | "neutral" }> = {
  created: { label: "Awaiting payment", tone: "warning" },
  placed: { label: "Waiting for the shop", tone: "warning" },
  accepted: { label: "Accepted", tone: "success" },
  preparing: { label: "Being prepared", tone: "success" },
  ready_for_pickup: { label: "Ready", tone: "success" },
  out_for_delivery: { label: "On its way", tone: "success" },
  delivered: { label: "Delivered", tone: "neutral" },
  payment_failed: { label: "Payment failed", tone: "danger" },
  declined: { label: "Declined", tone: "danger" },
  cancelled: { label: "Cancelled", tone: "danger" },
};

function statusLabel(status: Status): string {
  return STATUS[status].label;
}

/** The colour family a status is shown in, wherever it is shown. */
function statusTone(status: Status): "success" | "warning" | "danger" | "neutral" {
  return STATUS[status].tone;
}

// An order that can still change carries the live dot.
function OrderStatusBadge({ status }: { status: Status }) {
  return (
    <Badge tone={STATUS[status].tone} live={!isFinal(status)}>
      {STATUS[status].label}
    </Badge>
  );
}

export { OrderStatusBadge, statusLabel, statusTone };
