import type { Metadata } from "next";

import { NotificationList } from "@/components/notification-list";
import { requestMessages } from "@/lib/i18n/server";

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await requestMessages()).pages.notifications };
}

// The shop's notifications are the same inbox, opened from the shop's Home:
// new orders, cancellations, problems customers have reported.
export default async function StoreNotificationsPage() {
  const words = await requestMessages();
  return <NotificationList back={{ href: "/vendor", label: words.store.tabs.home }} />;
}
