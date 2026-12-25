import type { chrome as source } from "../en/chrome.ts";

export const chrome: typeof source = {
  tabs: { label: "मुख्य", home: "होम", explore: "खोजें", orders: "ऑर्डर", profile: "प्रोफ़ाइल" },
  cartBar: {
    summary: (count, shop) => `${shop} से ${count} चीज़ें`,
    view: "कार्ट देखें",
    nudge: {
      minimum: (more) => `दुकान के न्यूनतम ऑर्डर के लिए ${more} और`,
      "free-delivery": (more) => `मुफ़्त डिलीवरी के लिए ${more} और`,
      "free-delivery-reached": "इस ऑर्डर पर डिलीवरी मुफ़्त",
    },
  },
  loading: "लोड हो रहा है…",
  connection: {
    offline: "इंटरनेट कनेक्शन नहीं है। जो दिख रहा है वह पुराना हो सकता है।",
    back: "कनेक्शन वापस आ गया",
  },
  tryAgain: "फिर कोशिश करें",
  broken: {
    title: "यह पन्ना दिखाया नहीं जा सका",
    body: "हमारी तरफ़ कुछ गड़बड़ हुई है। आपका कार्ट और आपके ऑर्डर वैसे ही हैं जैसे आपने छोड़े थे।",
    home: "शुरुआत पर जाएँ",
  },
  notFound: {
    title: "इस पते पर कुछ नहीं है",
    body: "लिंक पुराना हो सकता है, या ग़लत लिखा गया है।",
  },
  signIn: "साइन इन",
  account: "अकाउंट",
  unread: "अपठित",
};
