import type { notifications as source } from "../en/notifications.ts";

export const notifications: typeof source = {
  title: "নোটিফিকেশন",
  back: "আপনার অ্যাকাউন্ট",
  empty: "এখনও কিছু নেই। আপনার অর্ডারের খবর এখানে দেখা যাবে।",
  isNew: "(নতুন)",
  showOlder: "পুরনোগুলি দেখুন",
  notices: {
    customer: {
      order_accepted: {
        title: () => "অর্ডার গ্রহণ করা হয়েছে",
        body: (number) => `দোকান অর্ডার ${number} গ্রহণ করেছে।`,
      },
      order_preparing: {
        title: () => "আপনার মাছ তৈরি হচ্ছে",
        body: (number) => `দোকান অর্ডার ${number} তৈরি করছে।`,
      },
      order_ready: {
        title: () => "অর্ডার প্যাক হয়ে গেছে",
        body: (number) => `অর্ডার ${number} প্যাক হয়ে গেছে, এখনই দোকান থেকে বেরোবে।`,
      },
      order_out_for_delivery: {
        title: () => "রাস্তায় আছে",
        body: (number) => `অর্ডার ${number} আপনার কাছে আসছে।`,
      },
      order_delivered: {
        title: () => "ডেলিভারি হয়েছে",
        body: (number) => `অর্ডার ${number} ডেলিভারি হয়েছে। কেমন লাগল আমাদের জানান।`,
      },
      order_declined: {
        title: () => "অর্ডার নেওয়া যায়নি",
        body: (number) => `দোকান অর্ডার ${number} নিতে পারেনি। আপনার কাছ থেকে কোনো টাকা নেওয়া হয়নি।`,
      },
      order_cancelled: {
        title: () => "অর্ডার বাতিল",
        body: (number) => `MAACH সহায়তা দল অর্ডার ${number} বাতিল করেছে।`,
      },
      issue_resolved: {
        title: (number) => `অর্ডার ${number} নিয়ে আপনার অভিযোগের উত্তর`,
        body: null,
      },
      cash_recorded: {
        title: () => "টাকা পাওয়ার কথা রেকর্ড হয়েছে",
        body: (number) => `অর্ডার ${number}-এর জন্য দোকান কত নগদ পেয়েছে তা রেকর্ড করেছে। অঙ্কটা দেখতে অর্ডারটি খুলুন।`,
      },
    },
    store: {
      order_placed: {
        title: (number) => `নতুন অর্ডার ${number}`,
        body: () => "সময়ের মধ্যে গ্রহণ বা প্রত্যাখ্যান করুন।",
      },
      order_declined: {
        title: (number) => `অর্ডার ${number}-এর সময় পেরিয়ে গেছে`,
        body: () => "সময়ের মধ্যে গ্রহণ না করায় এটি প্রত্যাখ্যাত হয়েছে।",
      },
      order_cancelled: {
        title: (number) => `অর্ডার ${number} বাতিল`,
        body: () => "এই অর্ডারটি বাতিল করা হয়েছে।",
      },
      issue_reported: {
        title: (number) => `অর্ডার ${number} নিয়ে সমস্যা জানানো হয়েছে`,
        body: () => "ক্রেতা একটি সমস্যা জানিয়েছেন। MAACH সহায়তা দল বিষয়টি দেখবে এবং আপনাকে ফোন করতে পারে।",
      },
    },
  },
};
