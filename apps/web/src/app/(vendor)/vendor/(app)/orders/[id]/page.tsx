import type { Metadata } from "next";

import { requestMessages } from "@/lib/i18n/server";

import { StoreOrderScreen } from "./order-screen";

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await requestMessages()).store.orders.title };
}

export default async function StoreOrderPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  return <StoreOrderScreen id={id} />;
}
