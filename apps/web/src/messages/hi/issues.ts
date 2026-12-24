import type { issues as source } from "../en/issues.ts";

export const issues: typeof source = {
  ask: "इस ऑर्डर में कोई गड़बड़ी हुई?",
  window: "डिलीवरी के बाद एक दिन तक समस्या बताई जा सकती है।",
  tooLate: (shop) => `इस ऑर्डर की समस्या बताने का समय निकल चुका है। आप अब भी ${shop} को फ़ोन कर सकते हैं।`,
  heading: "क्या गड़बड़ी हुई?",
  kinds: {
    short_weight: "जितने के पैसे दिए उससे कम मछली आई",
    not_fresh: "मछली ताज़ी नहीं थी",
    wrong_item: "दूसरी मछली आई",
    wrong_cut: "जैसा कहा था वैसी नहीं कटी",
    missing_item: "कुछ आया ही नहीं",
    damaged: "ख़राब हालत में आई",
    other: "कुछ और",
  },
  note: "हमें बताइए क्या हुआ",
  noteOptional: "और बताइए (वैकल्पिक)",
  photos: {
    heading: "फ़ोटो",
    needed: "कम से कम एक फ़ोटो जोड़ें, ताकि जो आपने देखा वह हम भी देख सकें। अधिकतम 3।",
    optional: "फ़ोटो हो तो मदद मिलती है। अधिकतम 3।",
    yours: (position) => `आपकी शिकायत की फ़ोटो ${position}`,
  },
  send: "शिकायत भेजें",
  sending: "भेजा जा रहा है…",
  cancel: "अभी नहीं",
  yours: "आपने एक समस्या बताई है",
  reported: (when) => `${when} को बताई गई`,
  open: "हम इसे देख रहे हैं। जवाब यहाँ और आपकी सूचनाओं में दिखेगा।",
  decided: "जो तय हुआ",
};
