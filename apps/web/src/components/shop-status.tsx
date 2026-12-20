import type { Schemas } from "@maach/api-client";

import { Star } from "lucide-react";

import { Badge } from "@/components/ui/badge";
import { opensAt, rupees } from "@/lib/format";

type Shop = Schemas["Shop"];

/** Open, or closed with whatever can be said about when it reopens. */
function ShopStatus({ shop }: { shop: Pick<Shop, "open_now" | "next_open_at"> }) {
  if (shop.open_now) {
    return (
      <Badge tone="success" live>
        Open
      </Badge>
    );
  }
  return (
    <span className="flex flex-wrap items-center gap-2">
      <Badge tone="neutral">Closed</Badge>
      <span className="text-sm text-text-secondary">
        {shop.next_open_at ? opensAt(shop.next_open_at) : "Not taking orders at the moment"}
      </span>
    </span>
  );
}

/**
 * A shop's rating from its customers' reviews: "4.3 (27)" beside a star. A
 * shop nobody has reviewed yet shows nothing, which says as much as "no
 * reviews" would and does not read as a mark against a new shop.
 */
function ShopRating({ shop }: { shop: Pick<Shop, "rating_avg" | "rating_count"> }) {
  if (shop.rating_avg === null || shop.rating_count === 0) {
    return null;
  }
  const reviews = shop.rating_count === 1 ? "1 review" : `${shop.rating_count} reviews`;
  return (
    <span className="inline-flex items-center gap-1 text-sm text-text-secondary">
      <Star className="size-4 fill-current text-warning" aria-hidden="true" />
      <span className="tabular font-heading text-text">{shop.rating_avg.toFixed(1)}</span>
      <span aria-hidden="true">({shop.rating_count})</span>
      <span className="sr-only">
        out of 5, from {reviews}
      </span>
    </span>
  );
}

/** "₹30 delivery · free above ₹500 · min order ₹200", leaving out what does not apply. */
function deliveryTerms(shop: Pick<Shop, "delivery_fee_paise" | "free_delivery_above_paise" | "min_order_paise">): string {
  const terms: string[] = [];
  if (shop.delivery_fee_paise === 0) {
    terms.push("Free delivery");
  } else {
    terms.push(`${rupees(shop.delivery_fee_paise)} delivery`);
    if (shop.free_delivery_above_paise !== null) {
      terms.push(`free above ${rupees(shop.free_delivery_above_paise)}`);
    }
  }
  if (shop.min_order_paise > 0) {
    terms.push(`min order ${rupees(shop.min_order_paise)}`);
  }
  return terms.join(" · ");
}

export { deliveryTerms, ShopRating, ShopStatus };
