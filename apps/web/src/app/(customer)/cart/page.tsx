import type { Metadata } from "next";

import { requestMessages } from "@/lib/i18n/server";

import { CartScreen } from "./cart-screen";

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await requestMessages()).pages.cart };
}

export default function CartPage() {
  return <CartScreen />;
}
