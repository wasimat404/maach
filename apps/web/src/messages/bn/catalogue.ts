import type { catalogue as source } from "../en/catalogue.ts";

export const catalogue: typeof source = {
  waters: {
    pond: { label: "পুকুরের মাছ", line: "রুই, কাতলা, কই" },
    river: { label: "নদীর মাছ", line: "ইলিশ, পাবদা, ট্যাংরা" },
    estuary: { label: "মোহনার মাছ", line: "ভেটকি, পার্শে, বাগদা" },
    sea: { label: "সমুদ্রের মাছ", line: "পমফ্রেট, সুরমাই, ম্যাকারেল" },
  },
  kinds: { prawn: "চিংড়ি", crab: "কাঁকড়া", dried: "শুঁটকি" },
  pictures: { ilish: "বরফের উপর ইলিশ" },
};
