import type { catalogue as source } from "../en/catalogue.ts";

export const catalogue: typeof source = {
  waters: {
    pond: { label: "तालाब की मछली", line: "रोहू, कतला, कोई" },
    river: { label: "नदी की मछली", line: "हिल्सा, पाबदा, टेंगरा" },
    estuary: { label: "मुहाने की मछली", line: "भेटकी, पारशे, बागदा" },
    sea: { label: "समुद्री मछली", line: "पॉम्फ्रेट, सुरमई, बांगड़ा" },
  },
  kinds: { prawn: "झींगा", crab: "केकड़ा", dried: "सूखी मछली" },
  pictures: { ilish: "बर्फ़ पर रखी हिल्सा" },
};
