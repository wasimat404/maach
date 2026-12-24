import type { Metadata } from "next";

import { requestMessages } from "@/lib/i18n/server";

import { StoreAccountScreen } from "./account-screen";

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await requestMessages()).store.account.title };
}

export default function StoreAccountPage() {
  return <StoreAccountScreen />;
}
