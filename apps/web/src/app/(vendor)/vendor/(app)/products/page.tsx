import type { Metadata } from "next";

import { requestMessages } from "@/lib/i18n/server";

import { ProductsScreen } from "./products-screen";

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await requestMessages()).store.products.title };
}

export default function ProductsPage() {
  return <ProductsScreen />;
}
