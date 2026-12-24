// What is on every screen, or on many: the tab bar, the cart bar, and the
// handful of words that are the same wherever they appear.
export const chrome = {
  tabs: { label: "Main", home: "Home", explore: "Explore", orders: "Orders", profile: "Profile" },
  cartBar: {
    summary: (count: number, shop: string) => `${count} ${count === 1 ? "item" : "items"} from ${shop}`,
    view: "View cart",
  },
  loading: "Loading…",
  tryAgain: "Try again",
  signIn: "Sign in",
  account: "Account",
  unread: "unread",
};
