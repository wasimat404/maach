import { FishPair } from "@/components/art/fish-motif";
import { CartBar } from "@/components/cart-bar";
import { TabBar } from "@/components/tab-bar";

export default function CustomerLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  return (
    <div className="mx-auto min-h-dvh w-full max-w-md bg-bg">
      {children}
      <FishPair className="pb-10 pt-2" />
      <CartBar />
      <TabBar />
    </div>
  );
}
