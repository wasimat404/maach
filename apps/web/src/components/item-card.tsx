import Image from "next/image";
import type { Schemas } from "@maach/api-client";

import { Badge } from "@/components/ui/badge";
import { Card } from "@/components/ui/card";
import { rupees, until, weight } from "@/lib/format";
import { dealOn, percentOff } from "@/lib/offer";
import { photoFor } from "@/photos";

type Item = Schemas["ShopItem"];

interface ItemCardProps {
  item: Item;
  /**
   * Shown in place of the list of cuts when the item can be bought: the shop
   * page passes the controls that add it to the cart.
   */
  controls?: React.ReactNode;
  footer?: React.ReactNode;
  /** The heart that puts the fish on the customer's wish list, where there is one. */
  save?: React.ReactNode;
}

/** One fish a store sells: its names, price per kilogram and the cuts on offer. */
function ItemCard({ item, controls, footer, save }: ItemCardProps) {
  const photo = photoFor(item.fish);
  const deal = dealOn(item);
  const off = percentOff(item);
  return (
    <Card elevation="raised">
      <div className="flex items-start gap-3">
        {/* The fish itself where we hold its picture, described for those who
            cannot see it; otherwise one of its kind, as decoration. */}
        <Image
          src={photo.image}
          alt={photo.exact ? photo.alt : ""}
          placeholder="blur"
          sizes="56px"
          className="size-14 shrink-0 rounded-card object-cover"
        />
        <div className="min-w-0 flex-1">
          <h3 className="font-heading text-text">{item.names.en}</h3>
          {item.names.bn ? (
            <p lang="bn" className="text-sm text-text-secondary">
              {item.names.bn}
            </p>
          ) : null}
        </div>
        <p className="tabular shrink-0 text-right">
          <span className="text-xl font-heading text-text">{rupees(deal?.price_per_kg_paise ?? item.price_per_kg_paise)}</span>
          <span className="text-sm text-text-secondary"> /kg</span>
          {deal ? (
            <s className="block text-sm text-text-muted">
              <span className="sr-only">usually </span>
              {rupees(item.price_per_kg_paise)}
            </s>
          ) : null}
        </p>
        {save}
      </div>

      {deal || (item.available && item.fresh_today) || item.new ? (
        <p className="mt-3 flex flex-wrap gap-2">
          {deal ? (
            <Badge tone="danger" className="tabular">
              {off !== null ? `${off}% off ` : "On offer "}
              {until(deal.ends_at)}
            </Badge>
          ) : null}
          {item.available && item.fresh_today ? <Badge tone="success">Fresh today</Badge> : null}
          {item.new ? <Badge tone="info">New</Badge> : null}
        </p>
      ) : null}

      {item.grade || item.tags.length > 0 ? (
        <p className="mt-2 text-sm text-text-secondary">{[item.grade, ...item.tags].filter(Boolean).join(" · ")}</p>
      ) : null}

      {item.available && controls ? (
        controls
      ) : item.available ? (
        <>
          {item.cuts.length > 0 ? (
            <ul aria-label="Cuts" className="mt-3 flex flex-wrap gap-2">
              {item.cuts.map((cut) => (
                <li key={cut.code} className="rounded-chip bg-primary-soft px-3 py-1 text-sm text-text">
                  {cut.names.en}
                  {cut.surcharge_per_kg_paise > 0 ? (
                    <span className="text-text-secondary"> +{rupees(cut.surcharge_per_kg_paise)}/kg</span>
                  ) : null}
                </li>
              ))}
            </ul>
          ) : null}
          <p className="mt-3 text-sm text-text-secondary">
            From {weight(item.min_order_grams)}, in steps of {weight(item.step_grams)}
          </p>
        </>
      ) : (
        <div className="mt-3">
          <Badge tone="neutral">Sold out today</Badge>
        </div>
      )}
      {footer}
    </Card>
  );
}

export { ItemCard };
