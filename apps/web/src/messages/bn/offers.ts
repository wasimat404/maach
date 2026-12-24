import type { offers as source } from "../en/offers.ts";

export const offers: typeof source = {
  percentOff: (percent) => `${percent}% ছাড়`,
  freshToday: "আজকের টাটকা",
  new: "নতুন",
  bestPrice: "সেরা দাম",
  usually: "সাধারণত",
  add: (fish, pack) => `${fish}, ${pack}, কার্টে যোগ করুন`,
  newCart: {
    title: "নতুন কার্ট শুরু করবেন?",
    description: (shop) =>
      `আপনার কার্টে ${shop}-এর মাছ আছে। একটি অর্ডার একটি দোকান থেকেই আসে, তাই এটি যোগ করলে কার্ট খালি হয়ে যাবে।`,
    keep: "আমার কার্ট রাখুন",
    start: "নতুন কার্ট শুরু করুন",
  },
};
