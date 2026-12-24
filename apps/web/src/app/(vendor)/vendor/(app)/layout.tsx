import { StoreGate } from "@/components/store-gate";

// Every screen of the shop's app but the sign-in sits behind the gate, which
// loads the shop once and hands it to all of them.
export default function StoreAppLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  return <StoreGate>{children}</StoreGate>;
}
