import type { Metadata } from "next";

import { NotificationList } from "@/components/notification-list";
import { requestMessages } from "@/lib/i18n/server";

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await requestMessages()).pages.notifications };
}

export default async function NotificationsPage() {
  const words = await requestMessages();
  return <NotificationList back={{ href: "/account", label: words.notifications.back }} signInAt="/login" />;
}
