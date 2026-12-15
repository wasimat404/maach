// Vendor screens are designed for a phone held in one hand at the stall, so the
// whole group renders in a single phone-width column even on a wide display.
export default function VendorLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  return <div className="mx-auto min-h-dvh w-full max-w-md bg-bg">{children}</div>;
}
