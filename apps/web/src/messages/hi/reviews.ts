import type { reviews as source } from "../en/reviews.ts";

export const reviews: typeof source = {
  parts: { fish: "मछली", delivery: "डिलीवरी" },
  partsHint: "चाहें तो हर एक की अलग रेटिंग दें",
  ratePart: (part, stars) => `${part}: 5 में से ${stars}`,
  partRating: (part, stars) => `${part} ${stars}/5`,
  photos: {
    heading: "फ़ोटो जोड़ें (वैकल्पिक)",
    hint: "ज़्यादा से ज़्यादा 3। भेजने से पहले हर फ़ोटो छोटी की जाती है, और वह कहां ली गई यह नहीं रखा जाता।",
    add: "फ़ोटो जोड़ें",
    remove: (position) => `फ़ोटो ${position} हटाएं`,
    yours: (position) => `आपकी समीक्षा की फ़ोटो ${position}`,
    preparing: "फ़ोटो तैयार की जा रही है…",
    problems: {
      "not-a-picture": "यह फ़ाइल ऐसी तस्वीर नहीं है जिसे हम इस्तेमाल कर सकें।",
      "too-large": "यह तस्वीर भेजने लायक छोटी नहीं की जा सकी।",
    },
    sending: (position, of) => `${of} में से फ़ोटो ${position} भेजी जा रही है…`,
    notSent: "एक फ़ोटो भेजी नहीं जा सकी। अपना इंटरनेट कनेक्शन देखकर फिर कोशिश करें।",
    open: (position, of) => `${of} में से फ़ोटो ${position} खोलें`,
    large: (position, of) => `${of} में से फ़ोटो ${position}`,
    close: "बंद करें",
  },
  hidden: "MAACH ने यह समीक्षा हटा दी है। इसे सिर्फ़ आप देख सकते हैं।",
  shop: {
    heading: "ग्राहक क्या कहते हैं",
    count: (reviews) => `${reviews} समीक्षाएं`,
    none: "इस दुकान की अभी कोई समीक्षा नहीं है।",
    more: "और समीक्षाएं देखें",
    failed: "समीक्षाएं लोड नहीं हो सकीं।",
  },
};
