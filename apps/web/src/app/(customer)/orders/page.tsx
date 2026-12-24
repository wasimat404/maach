import type { Metadata } from "next";

import { requestMessages } from "@/lib/i18n/server";

import { OrderList } from "./order-list";

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await requestMessages()).pages.orders };
}

export default function OrdersPage() {
  return <OrderList />;
}
