import type { Metadata } from "next";

import { Card } from "@/components/ui/card";

export const metadata: Metadata = { title: "Admin" };

// Vendor approvals are the first admin feature and arrive with M1.
export default function AdminHomePage() {
  return (
    <main>
      <h1 className="text-2xl text-text">Admin</h1>
      <Card className="mt-6">
        <p className="text-sm text-text-secondary">
          Store registrations appear here for review once vendor onboarding is live (milestone M1).
        </p>
      </Card>
    </main>
  );
}
