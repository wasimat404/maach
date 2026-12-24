import type { Metadata } from "next";

import { requestMessages } from "@/lib/i18n/server";

import { AccountScreen } from "./account-screen";

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await requestMessages()).pages.account };
}

export default function AccountPage() {
  return <AccountScreen />;
}
