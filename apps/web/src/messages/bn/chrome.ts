import type { chrome as source } from "../en/chrome.ts";

export const chrome: typeof source = {
  tabs: { label: "প্রধান", home: "হোম", explore: "খুঁজুন", orders: "অর্ডার", profile: "প্রোফাইল" },
  cartBar: {
    summary: (count, shop) => `${shop} থেকে ${count}টি জিনিস`,
    view: "কার্ট দেখুন",
    nudge: {
      minimum: (more) => `দোকানের ন্যূনতম অর্ডারের জন্য আরও ${more}`,
      "free-delivery": (more) => `ফ্রি ডেলিভারির জন্য আরও ${more}`,
      "free-delivery-reached": "এই অর্ডারে ডেলিভারি ফ্রি",
    },
  },
  loading: "লোড হচ্ছে…",
  connection: {
    offline: "ইন্টারনেট সংযোগ নেই। যা দেখছেন তা পুরোনো হতে পারে।",
    back: "সংযোগ ফিরে এসেছে",
  },
  tryAgain: "আবার চেষ্টা করুন",
  broken: {
    title: "এই পাতাটি দেখানো গেল না",
    body: "আমাদের দিকে কিছু গোলমাল হয়েছে। আপনার কার্ট আর অর্ডার যেমন ছিল তেমনই আছে।",
    home: "শুরুতে যান",
  },
  notFound: {
    title: "এই ঠিকানায় কিছু নেই",
    body: "লিংকটি পুরোনো হতে পারে, বা ভুল লেখা হয়েছে।",
  },
  signIn: "সাইন ইন",
  account: "অ্যাকাউন্ট",
  unread: "অপঠিত",
};
