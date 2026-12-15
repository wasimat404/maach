import type { Metadata } from "next";

import { FishCatalogue } from "./fish-catalogue";

export const metadata: Metadata = { title: "Fish catalogue" };

export default function AdminFishPage() {
  return (
    <main>
      <FishCatalogue />
    </main>
  );
}
