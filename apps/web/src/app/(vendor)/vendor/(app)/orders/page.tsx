import type { Metadata } from "next";

import { requestMessages } from "@/lib/i18n/server";

import { pileNamed } from "@/lib/store-orders";

import { StoreOrdersScreen } from "./orders-screen";

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await requestMessages()).store.orders.title };
}

/** `?pile=cash` opens on that pile: the shop's home links to the cash still to be recorded. */
export default async function StoreOrdersPage({ searchParams }: { searchParams: Promise<{ pile?: string | string[] }> }) {
  const { pile } = await searchParams;
  return <StoreOrdersScreen start={pileNamed(typeof pile === "string" ? pile : undefined)} />;
}
