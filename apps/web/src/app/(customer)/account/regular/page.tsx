import type { Metadata } from "next";

import { requestMessages } from "@/lib/i18n/server";

import { RegularScreen } from "./regular-screen";

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await requestMessages()).pages.regular };
}

export default function RegularPage() {
  return <RegularScreen />;
}
