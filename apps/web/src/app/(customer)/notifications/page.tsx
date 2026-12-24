import type { Metadata } from "next";

import { requestMessages } from "@/lib/i18n/server";

import { NotificationList } from "./notification-list";

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await requestMessages()).pages.notifications };
}

export default function NotificationsPage() {
  return <NotificationList />;
}
