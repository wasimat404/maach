// The cart, and the moment after an order is placed from it.

/**
 * What the cart screen recognised in the API's words for what is wrong with a
 * line. Weights arrive written in the customer's language.
 */
export type LineProblem =
  | { kind: "gone" | "twice" | "cut" | "unknown" }
  | { kind: "steps"; from: string; step: string }
  | { kind: "left"; weight: string };

// The API says what is wrong with a line in English, in words that follow the
// fish's name: "has only 2 kg left". English shows those words as they come.
// The other languages cannot, and go by `problem` instead.
const lineProblem: (fish: string, said: string, problem: LineProblem) => string = (fish, said) => `${fish} ${said}.`;

export const cart = {
  title: "Your cart",
  back: "All shops",
  from: (shop: string) => `From ${shop}`,
  empty: {
    title: "Nothing in it yet",
    body: "Pick a shop and add some fish.",
    find: "Find fish shops",
  },
  remove: "Remove",
  lineProblem,
  linesRefused: "Some of the fish in your cart cannot be ordered as it is. Change or remove the lines marked above.",
  signIn: {
    body: "Sign in to see the total and place your order.",
    action: "Sign in to order",
  },
  noAddress: {
    body: "Add the address you want this delivered to.",
    action: "Add an address",
  },
  deliverTo: "Deliver to",
  pricing: "Working out the total…",
  bill: {
    fish: "Fish",
    cutting: "Cutting",
    delivery: "Delivery",
    free: "Free",
    total: "Total",
  },
  // `opens` is the whole phrase for when the shop next opens: "Opens at 6:00 am".
  closed: (shop: string, opens: string) => `${shop} is closed. ${opens}. Your cart will keep.`,
  closedForNow: (shop: string) => `${shop} is closed. It is not taking orders at the moment. Your cart will keep.`,
  belowMinimum: (minimum: string) => `This shop's minimum order is ${minimum} before delivery. Add a little more.`,
  // `more` is an amount of money: how much more fish would save the delivery fee.
  freeDeliveryAt: (more: string) => `Add ${more} more and this shop delivers free.`,
  noCash: "This shop does not take cash on delivery, and paying online is not available yet.",
  note: {
    label: "Note for the shop (optional)",
    placeholder: "Medium pieces, please",
  },
  payCash: (total: string) => `Pay ${total} in cash when your fish arrives.`,
  place: "Place order",
  placeFor: (total: string) => `Place order · ${total}`,
  placing: "Placing your order…",
  // The connection dropped as the order was sent, and trying again did not get through either.
  unsure:
    "We could not tell whether your order went through. Press the button again: it will not be placed twice.",
  placed: {
    title: "Order placed",
    accept: (shop: string) => `${shop} has ten minutes to accept it.`,
    // Said while the order, and with it the shop's name, is still loading.
    acceptUnnamed: "The shop has ten minutes to accept it.",
  },
};
