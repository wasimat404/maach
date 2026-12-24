import type { Metadata } from "next";

import { requestMessages } from "@/lib/i18n/server";

import { StoreHomeScreen } from "./home-screen";

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await requestMessages()).store.brand };
}

export default function StoreHomePage() {
  return <StoreHomeScreen />;
}
