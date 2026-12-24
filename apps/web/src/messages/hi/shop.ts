import type { shop as source } from "../en/shop.ts";

export const shop: typeof source = {
  title: "मछली की दुकान",
  // Worded so that "100 मीटर के अंदर" fits as well as "1.8 किमी" does.
  away: (distance) => `दूरी ${distance}`,
  back: "सभी दुकानें",
  loading: "दुकान लोड हो रही है…",
  missing: {
    title: "यह दुकान MAACH पर नहीं है",
    body: "हो सकता है लिंक पुराना हो, या दुकान ने अपना अकाउंट बंद कर दिया हो।",
  },
  hours: {
    heading: "खुलने का समय",
    closed: "बंद",
    fromTo: (opens, closes) => `${opens} से ${closes} तक`,
  },
  doesNotDeliver: (place, radius) =>
    `यह दुकान ${place} में डिलीवरी नहीं करती। यह अपने काउंटर से ${radius} तक डिलीवरी करती है।`,
  fish: {
    heading: "आज की मछली",
    none: "इस दुकान ने अभी कोई मछली सूची में नहीं डाली है।",
    more: "और मछलियां दिखाएं",
  },
  item: {
    usually: "आम तौर पर",
    dealOff: (percent, until) => `${until} ${percent}% की छूट`,
    dealOn: (until) => `${until} ऑफ़र`,
    freshToday: "आज की ताज़ा",
    isNew: "नई",
    cuts: "कट",
    fromInSteps: (from, step) => `कम से कम ${from}, फिर ${step} करके बढ़ाएं`,
    soldOut: "आज खत्म हो गई",
  },
  add: {
    cutFor: (fish) => `${fish} का कट`,
    add: "कार्ट में जोड़ें",
    added: "जुड़ गई",
    inCart: (weight) => `आपके कार्ट में ${weight} है।`,
    inCartAllLeft: (weight) => `आपके कार्ट में ${weight} है, इस दुकान के पास इससे ज़्यादा नहीं बची।`,
    viewCart: "कार्ट देखें",
    newCart: {
      title: "नया कार्ट शुरू करें?",
      body: (shop) =>
        `आपके कार्ट में ${shop} की मछली है। एक ऑर्डर एक ही दुकान से होता है, इसलिए इसे जोड़ने पर कार्ट खाली हो जाएगा।`,
      keep: "मेरा कार्ट रहने दें",
      start: "नया कार्ट शुरू करें",
    },
  },
  stepper: {
    less: (fish) => `${fish} कम करें`,
    more: (fish) => `${fish} बढ़ाएं`,
    remove: (fish) => `${fish} हटाएं`,
  },
};
