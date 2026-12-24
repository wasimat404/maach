import type { offers as source } from "../en/offers.ts";

export const offers: typeof source = {
  percentOff: (percent) => `${percent}% छूट`,
  freshToday: "आज की ताज़ा",
  new: "नई",
  bestPrice: "सबसे अच्छा दाम",
  usually: "आम तौर पर",
  add: (fish, pack) => `${fish}, ${pack}, कार्ट में जोड़ें`,
  newCart: {
    title: "नया कार्ट शुरू करें?",
    description: (shop) =>
      `आपके कार्ट में ${shop} की मछली है। एक ऑर्डर एक ही दुकान से आता है, इसलिए इसे जोड़ने पर कार्ट खाली हो जाएगा।`,
    keep: "मेरा कार्ट रखें",
    start: "नया कार्ट शुरू करें",
  },
};
