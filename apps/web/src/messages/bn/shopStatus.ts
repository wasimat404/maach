import type { shopStatus as source } from "../en/shopStatus.ts";

export const shopStatus: typeof source = {
  open: "খোলা",
  closed: "বন্ধ",
  notTakingOrders: "এই মুহূর্তে অর্ডার নিচ্ছে না",
  ratingFrom: (count) => `5-এর মধ্যে, ${count}টি রিভিউ থেকে`,
  freeDelivery: "ফ্রি ডেলিভারি",
  delivery: (fee) => `ডেলিভারি ${fee}`,
  freeAbove: (amount) => `${amount}-এর বেশি হলে ফ্রি`,
  minOrder: (amount) => `ন্যূনতম অর্ডার ${amount}`,
};
