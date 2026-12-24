import type { Metadata } from "next";
import { Suspense } from "react";

import { requestMessages } from "@/lib/i18n/server";

import { ExploreScreen } from "./explore-screen";

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await requestMessages()).pages.explore };
}

export default function ExplorePage() {
  // ExploreScreen reads ?category= and ?q= from the URL, which is only known in the browser.
  return (
    <Suspense>
      <ExploreScreen />
    </Suspense>
  );
}
