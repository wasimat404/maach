import type { catalogue as source } from "../en/catalogue.ts";

export const catalogue: typeof source = {
  waters: {
    pond: { label: "পুকুরের মাছ", line: "রুই, কাতলা, কই" },
    river: { label: "নদীর মাছ", line: "ইলিশ, পাবদা, ট্যাংরা" },
    estuary: { label: "মোহনার মাছ", line: "ভেটকি, পার্শে, বাগদা" },
    sea: { label: "সমুদ্রের মাছ", line: "পমফ্রেট, সুরমাই, ম্যাকারেল" },
  },
  kinds: { prawn: "চিংড়ি", crab: "কাঁকড়া", dried: "শুঁটকি" },
  cut: {
    weighedWhole: "কাটার আগে ওজন করে দাম ধরা হয়।",
    leaves: (low, high) => (low === high ? `কাটার পরে প্রায় ${low}` : `কাটার পরে প্রায় ${low} থেকে ${high}`),
    makes: (low, high) => (low === high ? `প্রায় ${low} টুকরো` : `প্রায় ${low} থেকে ${high} টুকরো`),
  },
  pictures: { ilish: "বরফের উপর ইলিশ" },
};
