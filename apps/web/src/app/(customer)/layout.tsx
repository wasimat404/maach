import { CartBar } from "@/components/cart-bar";

export default function CustomerLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  return (
    <div className="mx-auto min-h-dvh w-full max-w-md bg-bg">
      {children}
      <CartBar />
    </div>
  );
}
