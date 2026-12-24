import type { Metadata } from "next";

import { requestMessages } from "@/lib/i18n/server";

import { SavedScreen } from "./saved-screen";

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await requestMessages()).pages.saved };
}

export default function SavedPage() {
  return <SavedScreen />;
}
