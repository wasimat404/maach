import type { cart as source } from "../en/cart.ts";

export const cart: typeof source = {
  title: "আপনার কার্ট",
  back: "সব দোকান",
  from: (shop) => `${shop} থেকে`,
  empty: {
    title: "এখনও কিছু নেই",
    body: "একটি দোকান বেছে নিয়ে কিছু মাছ যোগ করুন।",
    find: "মাছের দোকান খুঁজুন",
  },
  remove: "সরান",
  // The API's own words are English; in Bengali the sentence is chosen by what
  // was recognised in them, and one general sentence covers the rest.
  lineProblem: (fish, said, problem) => {
    switch (problem.kind) {
      case "gone":
        return `${fish} আর বিক্রি হচ্ছে না।`;
      case "twice":
        return `${fish} একই কাটে কার্টে দুবার আছে।`;
      case "cut":
        return `${fish} ওই কাটে পাওয়া যায় না।`;
      case "steps":
        return `${fish} কমপক্ষে ${problem.from} নিতে হয়, তারপর ${problem.step} করে বাড়ানো যায়।`;
      case "left":
        return `${fish} আর মাত্র ${problem.weight} আছে।`;
      case "unknown":
        return `${fish} এভাবে অর্ডার করা যাচ্ছে না।`;
    }
  },
  linesRefused: "আপনার কার্টের কিছু মাছ এভাবে অর্ডার করা যাচ্ছে না। উপরে চিহ্নিত মাছগুলি বদলান বা সরান।",
  signIn: {
    body: "মোট দাম দেখতে ও অর্ডার করতে সাইন ইন করুন।",
    action: "অর্ডার করতে সাইন ইন করুন",
  },
  noAddress: {
    body: "যে ঠিকানায় ডেলিভারি চান সেটি যোগ করুন।",
    action: "ঠিকানা যোগ করুন",
  },
  deliverTo: "ডেলিভারির ঠিকানা",
  pricing: "মোট দাম হিসাব করা হচ্ছে…",
  bill: {
    fish: "মাছ",
    cutting: "কাটার খরচ",
    delivery: "ডেলিভারি",
    free: "ফ্রি",
    total: "মোট",
  },
  closed: (shop, opens) => `${shop} এখন বন্ধ। ${opens}। আপনার কার্ট যেমন আছে তেমনই থাকবে।`,
  closedForNow: (shop) => `${shop} এখন বন্ধ। দোকানটি এই মুহূর্তে অর্ডার নিচ্ছে না। আপনার কার্ট যেমন আছে তেমনই থাকবে।`,
  belowMinimum: (minimum) => `ডেলিভারির খরচ বাদে এই দোকানের ন্যূনতম অর্ডার ${minimum}। আর একটু যোগ করুন।`,
  freeDeliveryAt: (more) => `আরও ${more}-এর মাছ নিলে এই দোকান ফ্রি ডেলিভারি দেবে।`,
  noCash: "এই দোকান ক্যাশ অন ডেলিভারি নেয় না, আর অনলাইনে টাকা দেওয়া এখনও চালু হয়নি।",
  note: {
    label: "দোকানের জন্য নোট (ঐচ্ছিক)",
    placeholder: "মাঝারি পিস করে দেবেন",
  },
  payCash: (total) => `মাছ পৌঁছলে ${total} নগদে দিন।`,
  place: "অর্ডার করুন",
  placeFor: (total) => `অর্ডার করুন · ${total}`,
  unsure: "আপনার অর্ডার পৌঁছেছে কি না বোঝা গেল না। বোতামটি আবার টিপুন: অর্ডার দু-বার হবে না।",
  placing: "আপনার অর্ডার করা হচ্ছে…",
  placed: {
    title: "অর্ডার হয়ে গেছে",
    accept: (shop) => `${shop} এটি গ্রহণ করার জন্য দশ মিনিট সময় পাবে।`,
    acceptUnnamed: "দোকান এটি গ্রহণ করার জন্য দশ মিনিট সময় পাবে।",
  },
};
