import { AdminGate } from "./admin/admin-gate";

export default function AdminLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  return (
    <div className="mx-auto min-h-dvh w-full max-w-7xl bg-bg px-6 py-8">
      <AdminGate>{children}</AdminGate>
    </div>
  );
}
