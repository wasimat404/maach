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
  pictures: {
    ilish: "বরফের উপর ইলিশ",
    rohu: "বরফের উপর রুই",
    koi: "হাতের তালুতে একটি কই",
    magur: "গামলায় জ্যান্ত মাগুর",
    shol: "জলের পাত্রে একটি শোল",
    pangas: "স্টিলের ট্রেতে একটি পাঙাস",
    tilapia: "বরফের উপর তেলাপিয়া",
    bhetki: "সদ্য ধরা ভেটকি সাজিয়ে রাখা",
    pomfret: "বিক্রির জন্য সাজানো রুপোলি পমফ্রেট",
    mackerel: "বরফের উপর ম্যাকারেল",
    surmai: "আড়াআড়ি কাটা সুরমাই, ভেতরের মাছ দেখা যাচ্ছে",
    tuna: "ভেজা পাটাতনে একটি টুনা",
    lote: "বরফের উপর লটে",
    "golda-chingri": "বরফের উপর নীল দাঁড়াওয়ালা গলদা চিংড়ি",
    "tiger-prawn": "ট্রেতে সাজানো বাগদা চিংড়ি",
    "sea-crab": "বরফের উপর দাঁড়া বাঁধা সামুদ্রিক কাঁকড়া",
    "chingri-shutki": "এক বস্তা চিংড়ি শুঁটকি",
  },
};
