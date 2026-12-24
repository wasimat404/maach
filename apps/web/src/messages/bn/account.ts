import type { account as source } from "../en/account.ts";

export const account: typeof source = {
  title: "আপনার অ্যাকাউন্ট",
  signedInAs: (who) => `${who} দিয়ে সাইন ইন করা আছে`,
  back: "সব দোকান",
  rows: {
    orders: { title: "অর্ডার", subtitle: "অর্ডার কোথায় আছে দেখুন, বা পুরনো অর্ডার দেখুন" },
    saved: { title: "সেভ করা", subtitle: "আপনার পছন্দের মাছ ও প্রিয় দোকান" },
    regular: { title: "নিয়মিত অর্ডার", subtitle: "আপনার বেছে নেওয়া দিনে আপনার হয়ে মাছের অর্ডার" },
    notifications: { title: "নোটিফিকেশন", subtitle: "আপনার অর্ডারের খবর" },
    addresses: { title: "ঠিকানা", subtitle: "যেখানে আপনার মাছ পৌঁছে দেওয়া হয়" },
  },
  signOut: "সাইন আউট",
  signingOut: "সাইন আউট হচ্ছে…",
  install: {
    heading: "হোম স্ক্রিনে MAACH",
    line: "অ্যাপের মতো খোলে, সরাসরি আজকের মাছে, ব্রাউজারের বার ছাড়াই।",
    action: "হোম স্ক্রিনে যোগ করুন",
  },
  language: {
    heading: "ভাষা",
    line: "MAACH বাংলায় দেখানো হচ্ছে।",
  },
  theme: {
    heading: "চেহারা",
    following: "এই ডিভাইসের লাইট বা ডার্ক সেটিং অনুযায়ী চলছে।",
    always: { light: "সবসময় লাইট।", dark: "সবসময় ডার্ক।" },
    choices: { system: "সিস্টেম", light: "লাইট", dark: "ডার্ক" },
  },
  push: {
    heading: "এই ডিভাইসে অর্ডারের খবর",
    explanation: {
      on: "MAACH বন্ধ থাকলেও এই ডিভাইসে আপনার অর্ডারের প্রতিটি ধাপে নোটিফিকেশন আসে।",
      off: "MAACH বন্ধ থাকলেও এই ডিভাইসে আপনার অর্ডারের প্রতিটি ধাপে নোটিফিকেশন পান।",
      blocked: "এই ব্রাউজারে MAACH-এর নোটিফিকেশন বন্ধ করা আছে। ব্রাউজারের সাইট সেটিংস থেকে চালু করে এখানে ফিরে আসুন।",
      unsupported: "এই ব্রাউজার ওয়েবসাইটের নোটিফিকেশন দেখাতে পারে না।",
    },
    failed: "এই মুহূর্তে এটি বদলানো গেল না। আবার চেষ্টা করুন।",
    turnOn: "চালু করুন",
    turnOff: "বন্ধ করুন",
  },
};
