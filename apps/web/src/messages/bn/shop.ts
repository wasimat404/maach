import type { shop as source } from "../en/shop.ts";

export const shop: typeof source = {
  title: "মাছের দোকান",
  // Worded so that "১০০ মিটারের মধ্যে" fits as well as "1.8 কিমি" does.
  away: (distance) => `দূরত্ব ${distance}`,
  back: "সব দোকান",
  loading: "দোকান লোড হচ্ছে…",
  missing: {
    title: "এই দোকান MAACH-এ নেই",
    body: "লিঙ্কটি পুরনো হতে পারে, অথবা দোকানটি তার অ্যাকাউন্ট বন্ধ করে দিয়ে থাকতে পারে।",
  },
  hours: {
    heading: "খোলা থাকার সময়",
    closed: "বন্ধ",
    fromTo: (opens, closes) => `${opens} থেকে ${closes}`,
  },
  doesNotDeliver: (place, radius) =>
    `এই দোকান ${place}-এ ডেলিভারি করে না। দোকান থেকে ${radius} পর্যন্ত ডেলিভারি করে।`,
  fish: {
    heading: "আজকের মাছ",
    none: "এই দোকান এখনও কোনও মাছ তালিকায় দেয়নি।",
    more: "আরও মাছ দেখুন",
  },
  item: {
    usually: "সাধারণত",
    dealOff: (percent, until) => `${until} ${percent}% ছাড়`,
    dealOn: (until) => `${until} অফার`,
    freshToday: "আজকের টাটকা",
    isNew: "নতুন",
    cuts: "কাট",
    fromInSteps: (from, step) => `কমপক্ষে ${from}, তারপর ${step} করে বাড়ান`,
    soldOut: "আজ শেষ হয়ে গেছে",
  },
  add: {
    cutFor: (fish) => `${fish} কোন কাটে নেবেন`,
    add: "কার্টে যোগ করুন",
    added: "যোগ হয়েছে",
    inCart: (weight) => `আপনার কার্টে ${weight} আছে।`,
    inCartAllLeft: (weight) => `আপনার কার্টে ${weight} আছে, এই দোকানে এর বেশি আর নেই।`,
    viewCart: "কার্ট দেখুন",
    newCart: {
      title: "নতুন কার্ট শুরু করবেন?",
      body: (shop) =>
        `আপনার কার্টে ${shop} থেকে নেওয়া মাছ আছে। একটি অর্ডার একটি দোকান থেকেই হয়, তাই এটি যোগ করলে কার্ট খালি হয়ে যাবে।`,
      keep: "আমার কার্ট রাখুন",
      start: "নতুন কার্ট শুরু করুন",
    },
  },
  stepper: {
    less: (fish) => `${fish} কমান`,
    more: (fish) => `${fish} বাড়ান`,
    remove: (fish) => `${fish} সরান`,
  },
};
