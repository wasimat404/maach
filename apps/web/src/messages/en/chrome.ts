// What is on every screen, or on many: the tab bar, the cart bar, and the
// handful of words that are the same wherever they appear.
export const chrome = {
  tabs: { label: "Main", home: "Home", explore: "Explore", orders: "Orders", profile: "Profile" },
  cartBar: {
    summary: (count: number, shop: string) => `${count} ${count === 1 ? "item" : "items"} from ${shop}`,
    view: "View cart",
    // A second line, when the shop's page has been seen and the cart can be
    // reckoned: what it is short of. `more` is an amount of money.
    nudge: {
      minimum: (more: string) => `${more} more for this shop's minimum order`,
      "free-delivery": (more: string) => `${more} more for free delivery`,
      "free-delivery-reached": "Free delivery on this order",
    },
  },
  // Over the top of every screen while the phone has no connection, and for a
  // moment when it has one again.
  connection: {
    offline: "No connection. What you see may be out of date.",
    back: "Back online",
  },
  loading: "Loading…",
  tryAgain: "Try again",
  signIn: "Sign in",
  account: "Account",
  unread: "unread",
};
