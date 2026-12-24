import type { signIn as source } from "../en/signIn.ts";

export const signIn: typeof source = {
  title: "साइन इन",
  intro: "अपना मोबाइल नंबर डालें, हम आपको एसएमएस से 6 अंकों का कोड भेजेंगे।",
  checking: "देखा जा रहा है कि आप साइन इन हैं या नहीं…",
  signedIn: "आप साइन इन हैं। आपको वापस ले जाया जा रहा है…",
  phone: {
    label: "मोबाइल नंबर",
    send: "कोड भेजें",
    sending: "भेजा जा रहा है…",
  },
  code: {
    sentTo: (number) => `${number} पर भेजा गया 6 अंकों का कोड डालें।`,
    verify: "पुष्टि करें",
    checking: "जांच हो रही है…",
    changeNumber: "नंबर बदलें",
    resend: "कोड दोबारा भेजें",
    resendIn: (seconds) => `${seconds} सेकंड बाद कोड दोबारा भेजा जा सकेगा`,
    boxes: "6 अंकों का कोड",
    digit: (position) => `अंक ${position}`,
  },
};
