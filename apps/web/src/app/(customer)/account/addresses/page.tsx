import type { Metadata } from "next";

import { AddressBook } from "./address-book";

export const metadata: Metadata = { title: "Your addresses" };

export default function AddressesPage() {
  return <AddressBook />;
}
