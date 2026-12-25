// The customer's orders: the list, one order's page, reviewing an order and
// ordering it again.
export const orders = {
  title: "My Orders",
  // Keyed by the API's status code. `label` is the full wording, for a
  // heading; `short` is for a chip.
  status: {
    created: { label: "Awaiting payment", short: "Awaiting payment" },
    placed: { label: "Waiting for the shop", short: "Waiting" },
    accepted: { label: "Accepted", short: "Accepted" },
    preparing: { label: "Being prepared", short: "Preparing" },
    ready_for_pickup: { label: "Ready", short: "Ready" },
    out_for_delivery: { label: "On its way", short: "Out for delivery" },
    delivered: { label: "Delivered", short: "Delivered" },
    payment_failed: { label: "Payment failed", short: "Payment failed" },
    declined: { label: "Declined", short: "Declined" },
    cancelled: { label: "Cancelled", short: "Cancelled" },
  },
  list: {
    tagline: "Your fresh catch, every step",
    searchLabel: "Search your orders",
    searchPlaceholder: "Search order ID or fish",
    whichOrders: "Which orders",
    views: { all: "All Orders", ongoing: "Ongoing", delivered: "Delivered" },
    heading: "Recent orders",
    headingNarrowed: "Orders",
    count: (n: number) => `${n} ${n === 1 ? "order" : "orders"}`,
    noMatch: (query: string) => `No order matches “${query}”.`,
    // What an empty view says, by the view.
    none: {
      all: "You have not ordered anything yet.",
      ongoing: "No ongoing orders.",
      delivered: "No delivered orders.",
    },
    explore: "Explore fish",
    showOlder: "Show older orders",
    // A card's heading when the order held more than two fish: "Rohu + 2 more".
    andMore: (first: string, more: number) => `${first} + ${more} more`,
    // "1 kg Rohu"
    weighed: (weight: string, fish: string) => `${weight} ${fish}`,
    itemsAndTotal: (count: number, total: string) => `${count} ${count === 1 ? "item" : "items"} • ${total}`,
    track: "Track order",
    view: "View order",
  },
  screen: {
    title: (number: string) => `Order ${number}`,
    titleLoading: "Your order",
    from: (shop: string) => `From ${shop}`,
    loading: "Loading your order…",
    missing: { title: "We cannot find that order", line: "It may belong to a different account." },
    // The road an order travels, keyed by the status that ends each stretch.
    steps: {
      placed: "Order placed",
      accepted: "The shop accepted it",
      preparing: "Your fish is being prepared",
      ready_for_pickup: "Packed and ready",
      out_for_delivery: "On its way to you",
      delivered: "Delivered",
    },
    waiting: (shop: string) => `Waiting for ${shop} to accept. Shops have ten minutes to answer.`,
    // Why an order fell through. The reason is the shop's own words.
    ended: {
      timedOut: "The shop did not respond in time, so the order was closed. You have not been charged.",
      declined: (reason: string) => `The shop could not take this order: ${reason}. You have not been charged.`,
      declinedNoReason: "The shop could not take this order: no reason given. You have not been charged.",
      cancelledByYou: "You cancelled this order. You have not been charged.",
      cancelledBySupport: "This order was cancelled by MAACH support. You have not been charged.",
    },
    ordered: "What you ordered",
    delivery: "Delivery",
    free: "Free",
    total: "Total",
    payment: {
      paid: "Paid in cash on delivery.",
      void: "Nothing to pay.",
      due: (total: string) => `Pay ${total} in cash when it arrives.`,
      awaiting: "Delivered. The shop has not yet recorded your payment.",
      recorded: (amount: string) => `The shop recorded ${amount} in cash.`,
      short: (amount: string, total: string) => `The shop recorded ${amount} in cash of ${total}. If that is not what you paid, report a problem.`,
    },
    deliveringTo: "Delivering to",
    yourNote: (note: string) => `Your note: ${note}`,
    call: (shop: string) => `Call ${shop}`,
    cancel: "Cancel order",
    cancelling: "Cancelling…",
    // The rule, said before it matters and after it has passed.
    cancelUntil: "You can cancel until the shop starts preparing your fish. You pay nothing if you do.",
    cancelTooLate: (shop: string) =>
      `${shop} has started on your fish, so this order can no longer be cancelled here. Call the shop if something is wrong.`,
    confirm: {
      title: "Cancel this order?",
      line: "The shop will be told, and the fish goes back on sale.",
      keep: "Keep it",
    },
  },
  review: {
    yours: "Your review",
    outOf5: (rating: number) => `${rating} out of 5`,
    question: (shop: string) => `How was your order from ${shop}?`,
    // What each number of stars means.
    meaning: { 1: "Poor", 2: "Not good", 3: "Fine", 4: "Good", 5: "Excellent" },
    rate: (stars: number, meaning: string) => `${stars} out of 5: ${meaning}`,
    add: "Anything to add? (optional)",
    send: "Send review",
    sending: "Sending…",
  },
  again: {
    button: "Order again",
    checking: "Checking what is on sale…",
    // `fish` are the names of what the shop no longer has.
    nothing: {
      title: "Not on sale today",
      line: (shop: string, fish: string[]) =>
        `${shop} does not have ${fish.join(", ")} right now. Nothing was added to your cart.`,
      close: "Close",
    },
    replace: {
      title: "Replace your cart?",
      line: (shop: string) => `Your cart has fish from ${shop}; ordering again will empty it first.`,
      keep: "Keep my cart",
      confirm: "Replace it",
    },
    // `count` is how many of the order's lines can still go in the cart.
    partly: {
      title: "Some of it is not on sale today",
      line: (shop: string, fish: string[], count: number) =>
        `${shop} does not have ${fish.join(", ")} right now, so ${count === 1 ? "only one thing" : `only ${count} things`} will go in.`,
      keep: "Cancel",
      confirm: "Add what there is",
    },
  },
};
