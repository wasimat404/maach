import { Card } from "@/components/ui/card";

// The customer home (address picker and vendors near you) is built in M3.
export default function CustomerHomePage() {
  return (
    <main className="px-gutter pb-8 pt-12">
      <p className="text-sm font-heading text-primary">MAACH</p>
      <h1 className="mt-2 text-2xl text-text">Fresh fish from shops near you</h1>
      <Card className="mt-6">
        <p className="text-sm text-text-secondary">
          Ordering opens here once vendor onboarding and the catalogue are live (milestone M3).
        </p>
      </Card>
    </main>
  );
}
