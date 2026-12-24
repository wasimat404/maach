import { FishPair } from "@/components/art/fish-motif";
import { CartBar } from "@/components/cart-bar";
import { TabBar } from "@/components/tab-bar";

export default function CustomerLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  return (
    <div className="mx-auto min-h-dvh w-full max-w-md bg-bg">
      {children}
      {/* What is round a page on a screen has no place on paper: a receipt prints as the receipt alone. */}
      <div className="print:hidden">
        <FishPair className="pb-10 pt-2" />
        <CartBar />
        <TabBar />
      </div>
    </div>
  );
}
