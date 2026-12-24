// The account screen and the settings on it.
export const account = {
  title: "Your account",
  signedInAs: (who: string) => `Signed in as ${who}`,
  back: "All shops",
  rows: {
    orders: { title: "Orders", subtitle: "Track an order or look back at old ones" },
    saved: { title: "Saved", subtitle: "Your wish list and favourite shops" },
    regular: { title: "Regular orders", subtitle: "Fish ordered for you on the days you choose" },
    notifications: { title: "Notifications", subtitle: "News of your orders" },
    addresses: { title: "Addresses", subtitle: "Where your fish is delivered" },
  },
  signOut: "Sign out",
  signingOut: "Signing out…",
  install: {
    heading: "MAACH on your home screen",
    line: "Opens like an app, straight to today's fish, without the browser's bars.",
    action: "Add to home screen",
  },
  language: {
    heading: "Language",
    // Said in the language itself, like the names of the choices.
    line: "MAACH is shown in English.",
  },
  theme: {
    heading: "Appearance",
    following: "Following this device’s light or dark setting.",
    always: { light: "Always light.", dark: "Always dark." },
    choices: { system: "System", light: "Light", dark: "Dark" },
  },
  push: {
    heading: "Order alerts on this device",
    explanation: {
      on: "This device shows a notification at each step of your orders, even when MAACH is closed.",
      off: "Get a notification on this device at each step of your orders, even when MAACH is closed.",
      blocked: "Notifications are blocked for MAACH in this browser. Allow them in the browser's site settings, then come back here.",
      unsupported: "This browser cannot show notifications from websites.",
    },
    failed: "Could not change this just now. Try again.",
    turnOn: "Turn on",
    turnOff: "Turn off",
  },
};
