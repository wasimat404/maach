import type { Metadata } from "next";

import { requestMessages } from "@/lib/i18n/server";

import { AddressBook } from "./address-book";

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await requestMessages()).pages.addresses };
}

export default function AddressesPage() {
  return <AddressBook />;
}
