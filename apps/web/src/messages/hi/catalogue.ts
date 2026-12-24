import type { catalogue as source } from "../en/catalogue.ts";

export const catalogue: typeof source = {
  waters: {
    pond: { label: "तालाब की मछली", line: "रोहू, कतला, कोई" },
    river: { label: "नदी की मछली", line: "हिल्सा, पाबदा, टेंगरा" },
    estuary: { label: "मुहाने की मछली", line: "भेटकी, पारशे, बागदा" },
    sea: { label: "समुद्री मछली", line: "पॉम्फ्रेट, सुरमई, बांगड़ा" },
  },
  kinds: { prawn: "झींगा", crab: "केकड़ा", dried: "सूखी मछली" },
  cut: {
    weighedWhole: "काटने से पहले तौलकर दाम लगाया जाता है।",
    leaves: (low, high) => (low === high ? `काटने के बाद लगभग ${low}` : `काटने के बाद लगभग ${low} से ${high}`),
    makes: (low, high) => (low === high ? `लगभग ${low} टुकड़े` : `लगभग ${low} से ${high} टुकड़े`),
  },
  pictures: { ilish: "बर्फ़ पर रखी हिल्सा" },
};
