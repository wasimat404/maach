import type { Metadata } from "next";

import { VendorReview } from "./vendor-review";

export const metadata: Metadata = { title: "Store registrations" };

export default function AdminHomePage() {
  return (
    <main>
      <h1 className="text-2xl text-text">Store registrations</h1>
      <p className="mt-1 text-sm text-text-secondary">
        Review a store&apos;s details and documents, then approve or reject it.
      </p>
      <VendorReview />
    </main>
  );
}
