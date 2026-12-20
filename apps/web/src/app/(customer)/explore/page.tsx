import type { Metadata } from "next";
import { Suspense } from "react";

import { ExploreScreen } from "./explore-screen";

export const metadata: Metadata = { title: "Explore" };

export default function ExplorePage() {
  // ExploreScreen reads ?category= and ?q= from the URL, which is only known in the browser.
  return (
    <Suspense>
      <ExploreScreen />
    </Suspense>
  );
}
