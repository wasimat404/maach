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
  signIn: "साइन इन",
  account: "अकाउंट",
  unread: "अपठित",
};
