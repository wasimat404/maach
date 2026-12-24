import type { cart as source } from "../en/cart.ts";

export const cart: typeof source = {
  title: "आपका कार्ट",
  back: "सभी दुकानें",
  from: (shop) => `${shop} से`,
  empty: {
    title: "अभी इसमें कुछ नहीं है",
    body: "कोई दुकान चुनें और कुछ मछली जोड़ें।",
    find: "मछली की दुकानें खोजें",
  },
  remove: "हटाएं",
  // The API's own words are English; in Hindi the sentence is chosen by what
  // was recognised in them, and one general sentence covers the rest.
  lineProblem: (fish, said, problem) => {
    switch (problem.kind) {
      case "gone":
        return `${fish} अब बिक्री में नहीं है।`;
      case "twice":
        return `${fish} कार्ट में एक ही कट में दो बार है।`;
      case "cut":
        return `${fish} उस कट में नहीं मिलती।`;
      case "steps":
        return `${fish} कम से कम ${problem.from} लेनी होती है, फिर ${problem.step} करके बढ़ाई जा सकती है।`;
      case "left":
        return `${fish} सिर्फ़ ${problem.weight} बची है।`;
      case "unknown":
        return `${fish} इस तरह ऑर्डर नहीं की जा सकती।`;
    }
  },
  linesRefused: "आपके कार्ट की कुछ मछलियां इस तरह ऑर्डर नहीं की जा सकतीं। ऊपर चिह्नित मछलियों को बदलें या हटाएं।",
  signIn: {
    body: "कुल दाम देखने और ऑर्डर करने के लिए साइन इन करें।",
    action: "ऑर्डर करने के लिए साइन इन करें",
  },
  noAddress: {
    body: "वह पता जोड़ें जहां आप डिलीवरी चाहते हैं।",
    action: "पता जोड़ें",
  },
  deliverTo: "डिलीवरी का पता",
  pricing: "कुल दाम निकाला जा रहा है…",
  bill: {
    fish: "मछली",
    cutting: "कटाई",
    delivery: "डिलीवरी",
    free: "मुफ़्त",
    total: "कुल",
  },
  closed: (shop, opens) => `${shop} अभी बंद है। ${opens}। आपका कार्ट बना रहेगा।`,
  closedForNow: (shop) => `${shop} अभी बंद है। यह दुकान फ़िलहाल ऑर्डर नहीं ले रही है। आपका कार्ट बना रहेगा।`,
  belowMinimum: (minimum) => `डिलीवरी शुल्क के बिना इस दुकान का न्यूनतम ऑर्डर ${minimum} है। थोड़ा और जोड़ें।`,
  freeDeliveryAt: (more) => `${more} की और मछली लें तो यह दुकान मुफ़्त डिलीवरी देगी।`,
  noCash: "यह दुकान कैश ऑन डिलीवरी नहीं लेती, और ऑनलाइन भुगतान अभी उपलब्ध नहीं है।",
  note: {
    label: "दुकान के लिए नोट (वैकल्पिक)",
    placeholder: "टुकड़े मध्यम आकार के रखें",
  },
  payCash: (total) => `मछली पहुंचने पर ${total} नकद दें।`,
  place: "ऑर्डर करें",
  placeFor: (total) => `ऑर्डर करें · ${total}`,
  unsure: "यह पता नहीं चल सका कि आपका ऑर्डर पहुंचा या नहीं। बटन फिर दबाएं: ऑर्डर दो बार नहीं होगा।",
  placing: "आपका ऑर्डर किया जा रहा है…",
  placed: {
    title: "ऑर्डर हो गया",
    accept: (shop) => `${shop} के पास इसे स्वीकार करने के लिए दस मिनट हैं।`,
    acceptUnnamed: "दुकान के पास इसे स्वीकार करने के लिए दस मिनट हैं।",
  },
};
