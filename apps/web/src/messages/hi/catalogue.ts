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
  pictures: {
    ilish: "बर्फ़ पर रखी हिल्सा",
    rohu: "बर्फ़ पर रखी रोहू",
    koi: "हथेली पर रखी एक कोई मछली",
    magur: "टब में ज़िंदा मांगुर",
    shol: "पानी के टब में एक शोल",
    pangas: "स्टील की ट्रे में एक पंगास",
    tilapia: "बर्फ़ पर रखी तिलापिया",
    bhetki: "पकड़ने के बाद सजाकर रखी भेटकी",
    pomfret: "बिक्री के लिए सजी चाँदी जैसी पॉम्फ्रेट",
    mackerel: "बर्फ़ पर रखी बांगड़ा",
    surmai: "आड़ी कटी सुरमई, जिसका गूदा दिख रहा है",
    tuna: "गीले डेक पर एक टूना",
    lote: "बर्फ़ पर रखी लोटे",
    "golda-chingri": "बर्फ़ पर नीले पंजों वाले गोल्डा झींगे",
    "tiger-prawn": "ट्रे में रखे टाइगर झींगे",
    "sea-crab": "बर्फ़ पर बँधे पंजों वाले समुद्री केकड़े",
    "chingri-shutki": "सूखे झींगे की एक बोरी",
  },
};
