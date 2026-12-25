import type { notifications as source } from "../en/notifications.ts";

export const notifications: typeof source = {
  title: "सूचनाएं",
  back: "आपका अकाउंट",
  empty: "अभी कुछ नहीं है। आपके ऑर्डर की खबर यहां दिखेगी।",
  isNew: "(नई)",
  showOlder: "पुरानी सूचनाएं देखें",
  notices: {
    customer: {
      order_accepted: {
        title: () => "ऑर्डर स्वीकार हुआ",
        body: (number) => `दुकान ने ऑर्डर ${number} स्वीकार कर लिया है।`,
      },
      order_preparing: {
        title: () => "आपकी मछली तैयार हो रही है",
        body: (number) => `दुकान ऑर्डर ${number} तैयार कर रही है।`,
      },
      order_ready: {
        title: () => "ऑर्डर पैक हो गया",
        body: (number) => `ऑर्डर ${number} पैक हो गया है और दुकान से निकलने वाला है।`,
      },
      order_out_for_delivery: {
        title: () => "रास्ते में है",
        body: (number) => `ऑर्डर ${number} आपके पास आ रहा है।`,
      },
      order_delivered: {
        title: () => "डिलीवर हो गया",
        body: (number) => `ऑर्डर ${number} डिलीवर हो गया है। हमें बताएं कैसा रहा।`,
      },
      order_declined: {
        title: () => "ऑर्डर नहीं लिया जा सका",
        body: (number) => `दुकान ऑर्डर ${number} नहीं ले सकी। आपसे कोई पैसा नहीं लिया गया है।`,
      },
      order_cancelled: {
        title: () => "ऑर्डर रद्द",
        body: (number) => `MAACH सहायता टीम ने ऑर्डर ${number} रद्द कर दिया है।`,
      },
      issue_resolved: {
        title: (number) => `ऑर्डर ${number} की आपकी शिकायत का जवाब`,
        body: null,
      },
      cash_recorded: {
        title: () => "भुगतान दर्ज हुआ",
        body: (number) => `ऑर्डर ${number} के लिए दुकान ने मिला हुआ नकद दर्ज किया है। रकम देखने के लिए ऑर्डर खोलें।`,
      },
    },
    store: {
      order_placed: {
        title: (number) => `नया ऑर्डर ${number}`,
        body: () => "समय रहते स्वीकार या अस्वीकार करें।",
      },
      order_declined: {
        title: (number) => `ऑर्डर ${number} का समय निकल गया`,
        body: () => "समय रहते स्वीकार न होने से यह अस्वीकार हो गया है।",
      },
      order_cancelled: {
        title: (number) => `ऑर्डर ${number} रद्द`,
        body: () => "यह ऑर्डर रद्द कर दिया गया है।",
      },
      issue_reported: {
        title: (number) => `ऑर्डर ${number} में समस्या बताई गई है`,
        body: () => "ग्राहक ने एक समस्या बताई है। MAACH सहायता टीम इसे देखेगी और आपको फ़ोन कर सकती है।",
      },
    },
  },
};
