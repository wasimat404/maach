import type { Schemas } from "@maach/api-client";

import { Badge } from "@/components/ui/badge";
import { isFinal } from "@/lib/order-stream";

type Status = Schemas["OrderStatus"];

type Tone = "success" | "info" | "warning" | "danger" | "neutral";

// What each status is called on screen and how it is coloured. `label` is the
// full wording, for a heading; `short` is for a chip. The colours follow the
// approved order list: amber while someone has work to do on it (the shop to
// answer, the fish to be prepared), blue while it is simply moving along,
// green once it has arrived, red if it fell through.
const STATUS: Record<Status, { label: string; short: string; tone: Tone }> = {
  created: { label: "Awaiting payment", short: "Awaiting payment", tone: "warning" },
  placed: { label: "Waiting for the shop", short: "Waiting", tone: "warning" },
  accepted: { label: "Accepted", short: "Accepted", tone: "info" },
  preparing: { label: "Being prepared", short: "Preparing", tone: "warning" },
  ready_for_pickup: { label: "Ready", short: "Ready", tone: "info" },
  out_for_delivery: { label: "On its way", short: "Out for delivery", tone: "info" },
  delivered: { label: "Delivered", short: "Delivered", tone: "success" },
  payment_failed: { label: "Payment failed", short: "Payment failed", tone: "danger" },
  declined: { label: "Declined", short: "Declined", tone: "danger" },
  cancelled: { label: "Cancelled", short: "Cancelled", tone: "danger" },
};

function statusLabel(status: Status): string {
  return STATUS[status].label;
}

/** The colour family a status is shown in, wherever it is shown. */
function statusTone(status: Status): Tone {
  return STATUS[status].tone;
}

/** The small capital-letter chip of the approved order list: "OUT FOR DELIVERY". */
function OrderStatusChip({ status }: { status: Status }) {
  return (
    <Badge tone={STATUS[status].tone} className="px-3 py-1.5 text-2xs uppercase tracking-wide">
      {STATUS[status].short}
    </Badge>
  );
}

// An order that can still change carries the live dot.
function OrderStatusBadge({ status }: { status: Status }) {
  return (
    <Badge tone={STATUS[status].tone} live={!isFinal(status)}>
      {STATUS[status].label}
    </Badge>
  );
}

export { OrderStatusBadge, OrderStatusChip, statusLabel, statusTone };
