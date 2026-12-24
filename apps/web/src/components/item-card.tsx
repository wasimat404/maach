"use client";

import Image from "next/image";
import type { Schemas } from "@maach/api-client";

import { Badge } from "@/components/ui/badge";
import { Card } from "@/components/ui/card";
import { rupees } from "@/lib/format";
import { useFormat, useNames, useT } from "@/lib/i18n/provider";
import { dealOn, percentOff } from "@/lib/offer";
import { usePicture } from "@/lib/use-picture";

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
  const photo = usePicture()(item.fish);
  const deal = dealOn(item);
  const off = percentOff(item);
  const words = useT();
  const t = words.shop.item;
  const f = useFormat();
  const named = useNames();
  const { name, other } = named(item.names);
  return (
    <Card elevation="raised">
      <div className="flex items-start gap-3">
        {/* The fish itself where we hold its picture, described for those who
            cannot see it; otherwise one of its kind, as decoration. */}
        <Image
          src={photo.image}
          alt={photo.alt}
          placeholder="blur"
          sizes="56px"
          className="size-14 shrink-0 rounded-card object-cover"
        />
        <div className="min-w-0 flex-1">
          <h3 className="font-heading text-text">{name}</h3>
          {other ? (
            <p lang={other.lang} className="text-sm text-text-secondary">
              {other.name}
            </p>
          ) : null}
        </div>
        <p className="tabular shrink-0 text-right">
          <span className="text-xl font-heading text-text">{rupees(deal?.price_per_kg_paise ?? item.price_per_kg_paise)}</span>
          <span className="text-sm text-text-secondary"> {words.units.perKg}</span>
          {deal ? (
            <s className="block text-sm text-text-muted">
              <span className="sr-only">{t.usually} </span>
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
              {off !== null ? t.dealOff(off, f.until(deal.ends_at)) : t.dealOn(f.until(deal.ends_at))}
            </Badge>
          ) : null}
          {item.available && item.fresh_today ? <Badge tone="success">{t.freshToday}</Badge> : null}
          {item.new ? <Badge tone="info">{t.isNew}</Badge> : null}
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
            <ul aria-label={t.cuts} className="mt-3 flex flex-wrap gap-2">
              {item.cuts.map((cut) => (
                <li key={cut.code} className="rounded-chip bg-primary-soft px-3 py-1 text-sm text-text">
                  {named(cut.names).name}
                  {cut.surcharge_per_kg_paise > 0 ? (
                    <span className="text-text-secondary">{` +${rupees(cut.surcharge_per_kg_paise)}${words.units.perKg}`}</span>
                  ) : null}
                </li>
              ))}
            </ul>
          ) : null}
          <p className="mt-3 text-sm text-text-secondary">
            {t.fromInSteps(f.weight(item.min_order_grams), f.weight(item.step_grams))}
          </p>
        </>
      ) : (
        <div className="mt-3">
          <Badge tone="neutral">{t.soldOut}</Badge>
        </div>
      )}
      {footer}
    </Card>
  );
}

export { ItemCard };
