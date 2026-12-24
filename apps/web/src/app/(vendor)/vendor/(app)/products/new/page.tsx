import type { Metadata } from "next";

import { requestMessages } from "@/lib/i18n/server";

import { ListingScreen } from "../listing-screen";

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await requestMessages()).store.listing.newTitle };
}

export default function NewListingPage() {
  return <ListingScreen />;
}
