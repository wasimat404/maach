import type { Metadata } from "next";

import { requestMessages } from "@/lib/i18n/server";

import { ListingScreen } from "../listing-screen";

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await requestMessages()).store.products.title };
}

export default async function ListingPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  return <ListingScreen id={id} />;
}
