import type { Metadata } from "next";

import { OrderDesk } from "./order-desk";

export const metadata: Metadata = { title: "Orders" };

export default function AdminOrdersPage() {
  return (
    <main>
      <OrderDesk />
    </main>
  );
}
