import type { signIn as source } from "../en/signIn.ts";

export const signIn: typeof source = {
  title: "সাইন ইন",
  intro: "আপনার মোবাইল নম্বর দিন, আমরা এসএমএসে 6 সংখ্যার একটি কোড পাঠাব।",
  checking: "আপনি সাইন ইন করা আছেন কি না দেখা হচ্ছে…",
  signedIn: "আপনি সাইন ইন করা আছেন। আপনাকে ফিরিয়ে নিয়ে যাওয়া হচ্ছে…",
  phone: {
    label: "মোবাইল নম্বর",
    send: "কোড পাঠান",
    sending: "পাঠানো হচ্ছে…",
  },
  code: {
    sentTo: (number) => `${number} নম্বরে পাঠানো 6 সংখ্যার কোডটি দিন।`,
    verify: "যাচাই করুন",
    checking: "যাচাই করা হচ্ছে…",
    changeNumber: "নম্বর বদলান",
    resend: "কোড আবার পাঠান",
    resendIn: (seconds) => `${seconds} সেকেন্ড পরে কোড আবার পাঠানো যাবে`,
    boxes: "6 সংখ্যার কোড",
    digit: (position) => `সংখ্যা ${position}`,
  },
};
