"use client";

import type { Schemas } from "@maach/api-client";

import { Clock, Star } from "lucide-react";

import { Badge } from "@/components/ui/badge";
import { hoursAndMinutes } from "@/lib/delivery-time";
import { rupees } from "@/lib/format";
import { useFormat, useT } from "@/lib/i18n/provider";
import { cn } from "@/lib/utils";
import type { Messages } from "@/messages";

type Shop = Schemas["Shop"];

/** Open, or closed with whatever can be said about when it reopens. */
function ShopStatus({ shop }: { shop: Pick<Shop, "open_now" | "next_open_at"> }) {
  const t = useT().shopStatus;
  const f = useFormat();
  if (shop.open_now) {
    return (
      <Badge tone="success" live>
        {t.open}
      </Badge>
    );
  }
  return (
    <span className="flex flex-wrap items-center gap-2">
      <Badge tone="neutral">{t.closed}</Badge>
      <span className="text-sm text-text-secondary">
        {shop.next_open_at ? f.opensAt(shop.next_open_at) : t.notTakingOrders}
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
  const t = useT().shopStatus;
  if (shop.rating_avg === null || shop.rating_count === 0) {
    return null;
  }
  return (
    <span className="inline-flex items-center gap-1 text-sm text-text-secondary">
      <Star className="size-4 fill-current text-warning" aria-hidden="true" />
      <span className="tabular font-heading text-text">{shop.rating_avg.toFixed(1)}</span>
      <span aria-hidden="true">({shop.rating_count})</span>
      <span className="sr-only">{t.ratingFrom(shop.rating_count)}</span>
    </span>
  );
}

/**
 * How long the shop usually takes to deliver: "about 45 min" beside a clock
 * in a list, or with `full` the whole sentence, "Gariahat Fish Centre usually
 * delivers in about 45 minutes." The figure is the API's, measured from the
 * shop's own recent deliveries; a shop without enough of them shows nothing.
 */
function UsualDelivery({
  shop,
  full = false,
  className,
}: {
  shop: { name: string; usual_delivery_minutes: number | null };
  full?: boolean;
  className?: string;
}) {
  const t = useT().shopStatus;
  if (shop.usual_delivery_minutes === null) {
    return null;
  }
  const { hours, minutes } = hoursAndMinutes(shop.usual_delivery_minutes);
  const sentence = t.usuallyDelivers(shop.name, hours, minutes);
  return (
    <span className={cn("inline-flex items-center gap-1 text-sm text-text-secondary", full && "items-start gap-2", className)}>
      <Clock className={cn("size-4 shrink-0 text-primary", full && "mt-0.5")} aria-hidden="true" />
      {full ? (
        sentence
      ) : (
        <>
          <span aria-hidden="true" className="tabular">
            {t.usually(hours, minutes)}
          </span>
          <span className="sr-only">{sentence}</span>
        </>
      )}
    </span>
  );
}

/**
 * "₹30 delivery · free above ₹500 · min order ₹200", leaving out what does not
 * apply, in the words given (`useT().shopStatus`).
 */
function deliveryTerms(
  shop: Pick<Shop, "delivery_fee_paise" | "free_delivery_above_paise" | "min_order_paise">,
  words: Messages["shopStatus"],
): string {
  const terms: string[] = [];
  if (shop.delivery_fee_paise === 0) {
    terms.push(words.freeDelivery);
  } else {
    terms.push(words.delivery(rupees(shop.delivery_fee_paise)));
    if (shop.free_delivery_above_paise !== null) {
      terms.push(words.freeAbove(rupees(shop.free_delivery_above_paise)));
    }
  }
  if (shop.min_order_paise > 0) {
    terms.push(words.minOrder(rupees(shop.min_order_paise)));
  }
  return terms.join(" · ");
}

export { deliveryTerms, ShopRating, ShopStatus, UsualDelivery };
