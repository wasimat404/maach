import type { Metadata } from "next";

import { requestMessages } from "@/lib/i18n/server";

import { StoreOrdersScreen } from "./orders-screen";

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await requestMessages()).store.orders.title };
}

export default function StoreOrdersPage() {
  return <StoreOrdersScreen />;
}
