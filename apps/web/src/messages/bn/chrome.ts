import type { chrome as source } from "../en/chrome.ts";

export const chrome: typeof source = {
  tabs: { label: "প্রধান", home: "হোম", explore: "খুঁজুন", orders: "অর্ডার", profile: "প্রোফাইল" },
  cartBar: {
    summary: (count, shop) => `${shop} থেকে ${count}টি জিনিস`,
    view: "কার্ট দেখুন",
  },
  loading: "লোড হচ্ছে…",
  tryAgain: "আবার চেষ্টা করুন",
  signIn: "সাইন ইন",
  account: "অ্যাকাউন্ট",
  unread: "অপঠিত",
};
