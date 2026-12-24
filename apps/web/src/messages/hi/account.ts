import type { account as source } from "../en/account.ts";

export const account: typeof source = {
  title: "आपका अकाउंट",
  signedInAs: (who) => `${who} से साइन इन हैं`,
  back: "सभी दुकानें",
  rows: {
    orders: { title: "ऑर्डर", subtitle: "ऑर्डर कहां तक पहुंचा देखें, या पुराने ऑर्डर देखें" },
    saved: { title: "सेव किए गए", subtitle: "आपकी पसंद की मछलियां और पसंदीदा दुकानें" },
    regular: { title: "नियमित ऑर्डर", subtitle: "आपके चुने हुए दिनों पर आपकी ओर से मछली का ऑर्डर" },
    notifications: { title: "सूचनाएं", subtitle: "आपके ऑर्डर की खबर" },
    addresses: { title: "पते", subtitle: "जहां आपकी मछली पहुंचाई जाती है" },
  },
  signOut: "साइन आउट",
  signingOut: "साइन आउट हो रहा है…",
  install: {
    heading: "होम स्क्रीन पर MAACH",
    line: "ऐप की तरह खुलता है, सीधे आज की मछली पर, ब्राउज़र की पट्टियों के बिना।",
    action: "होम स्क्रीन पर जोड़ें",
  },
  language: {
    heading: "भाषा",
    line: "MAACH हिन्दी में दिखाया जा रहा है।",
  },
  theme: {
    heading: "रूप",
    following: "इस डिवाइस की लाइट या डार्क सेटिंग के अनुसार चल रहा है।",
    always: { light: "हमेशा लाइट।", dark: "हमेशा डार्क।" },
    choices: { system: "सिस्टम", light: "लाइट", dark: "डार्क" },
  },
  push: {
    heading: "इस डिवाइस पर ऑर्डर की सूचना",
    explanation: {
      on: "MAACH बंद होने पर भी इस डिवाइस पर आपके ऑर्डर के हर कदम की सूचना आती है।",
      off: "MAACH बंद होने पर भी इस डिवाइस पर अपने ऑर्डर के हर कदम की सूचना पाएं।",
      blocked: "इस ब्राउज़र में MAACH की सूचनाएं बंद हैं। ब्राउज़र की साइट सेटिंग में इन्हें चालू करके यहां वापस आएं।",
      unsupported: "यह ब्राउज़र वेबसाइटों की सूचनाएं नहीं दिखा सकता।",
    },
    failed: "अभी इसे बदला नहीं जा सका। फिर कोशिश करें।",
    turnOn: "चालू करें",
    turnOff: "बंद करें",
  },
};
