import type { Metadata } from "next";

import { requestMessages } from "@/lib/i18n/server";

import { ReceiptScreen } from "./receipt-screen";

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await requestMessages()).receipt.title };
}

export default async function ReceiptPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  return <ReceiptScreen id={id} />;
}
