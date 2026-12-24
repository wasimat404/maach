import type { reviews as source } from "../en/reviews.ts";

export const reviews: typeof source = {
  parts: { fish: "মাছ", delivery: "ডেলিভারি" },
  partsHint: "চাইলে প্রতিটির আলাদা রেটিং দিন",
  ratePart: (part, stars) => `${part}: 5-এর মধ্যে ${stars}`,
  partRating: (part, stars) => `${part} ${stars}/5`,
  photos: {
    heading: "ছবি যোগ করুন (ঐচ্ছিক)",
    hint: "সর্বোচ্চ 3টি। পাঠানোর আগে প্রতিটি ছবি ছোট করা হয়, আর ছবিটি কোথায় তোলা তা রাখা হয় না।",
    add: "ছবি যোগ করুন",
    remove: (position) => `${position} নম্বর ছবি সরান`,
    yours: (position) => `আপনার রিভিউয়ের ${position} নম্বর ছবি`,
    preparing: "ছবি তৈরি করা হচ্ছে…",
    problems: {
      "not-a-picture": "এই ফাইলটি এমন ছবি নয় যা আমরা ব্যবহার করতে পারি।",
      "too-large": "ছবিটি পাঠানোর মতো ছোট করা গেল না।",
    },
    sending: (position, of) => `${of}টির মধ্যে ${position} নম্বর ছবি পাঠানো হচ্ছে…`,
    notSent: "একটি ছবি পাঠানো গেল না। ইন্টারনেট সংযোগ দেখে আবার চেষ্টা করুন।",
    open: (position, of) => `${of}টির মধ্যে ${position} নম্বর ছবি খুলুন`,
    large: (position, of) => `${of}টির মধ্যে ${position} নম্বর ছবি`,
    close: "বন্ধ করুন",
  },
  hidden: "MAACH এই রিভিউটি সরিয়ে দিয়েছে। শুধু আপনিই এটি দেখতে পাচ্ছেন।",
  shop: {
    heading: "ক্রেতারা যা বলছেন",
    count: (reviews) => `${reviews}টি রিভিউ`,
    none: "এই দোকানের এখনও কোনও রিভিউ নেই।",
    more: "আরও রিভিউ দেখুন",
    failed: "রিভিউগুলি লোড করা গেল না।",
  },
};
