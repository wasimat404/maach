import type { chrome as source } from "../en/chrome.ts";

export const chrome: typeof source = {
  tabs: { label: "मुख्य", home: "होम", explore: "खोजें", orders: "ऑर्डर", profile: "प्रोफ़ाइल" },
  cartBar: {
    summary: (count, shop) => `${shop} से ${count} चीज़ें`,
    view: "कार्ट देखें",
  },
  loading: "लोड हो रहा है…",
  tryAgain: "फिर कोशिश करें",
  signIn: "साइन इन",
  account: "अकाउंट",
  unread: "अपठित",
};
