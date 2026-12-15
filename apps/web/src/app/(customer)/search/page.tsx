import type { Metadata } from "next";

import { SearchScreen } from "./search-screen";

export const metadata: Metadata = { title: "Search" };

export default function SearchPage() {
  return <SearchScreen />;
}
