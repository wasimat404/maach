// Regular orders: an order placed for the customer on chosen days of the week.
export const regular = {
  // On the cart.
  offer: "Get this regularly",
  offerHint: "Have this cart ordered for you on the days you choose.",
  setup: {
    title: "A regular order",
    intro: (shop: string) =>
      `We will place this order with ${shop} for you on the days you choose, at that day's prices. You pay in cash when it arrives.`,
    days: "On these days",
    time: "Order it at",
    timeHint: "The shop is closed then? We keep trying for an hour.",
    limit: "Skip a day that would cost more than",
    limitHint: (today: string) => `Today it comes to ${today}. Prices change from day to day.`,
    noLimit: "Leave empty for no limit.",
    rupees: "Rupees",
    save: "Start regular order",
    saving: "Setting it up…",
    needDay: "Choose at least one day.",
    done: "Your regular order is set up",
    first: (day: string, time: string) => `The first order will be placed on ${day} at ${time}. We will tell you each day.`,
    see: "See your regular orders",
    close: "Done",
  },
  // The list of them.
  title: "Regular orders",
  back: "Your account",
  empty: "No regular orders yet. Fill your cart with what you would like regularly, and choose “Get this regularly” there.",
  toShops: "Find fish",
  failed: "Your regular orders could not be loaded.",
  from: (shop: string) => `From ${shop}`,
  to: (label: string, line: string) => `To ${label}: ${line}`,
  addressRemoved: "Its address has been removed. End this one and set up another from your cart.",
  // "Every day at 7:00 am", "Mon, Wed, Fri at 7:00 am".
  schedule: (days: string, time: string) => `${days} at ${time}`,
  everyDay: "Every day",
  limit: (amount: string) => `Skips a day that costs more than ${amount}`,
  next: (day: string) => `Next order: ${day}`,
  paused: "Paused",
  pause: "Pause",
  resume: "Start again",
  change: "Change days or time",
  changeTitle: "Change days or time",
  saveChange: "Save",
  saving: "Saving…",
  end: "End",
  endTitle: "End this regular order?",
  endBody: "It will not be ordered again. Orders already placed are not affected.",
  endConfirm: "End it",
  keep: "Keep it",
  recent: "Recent days",
  placed: (number: string) => `Order ${number}`,
  // "Not placed: the shop was closed".
  notPlaced: (reason: string) => `Not placed: ${reason}`,
  // Why a day was not placed, by the API's name for the reason.
  reasons: {
    store_closed: "the shop was closed",
    unavailable: "the shop did not have everything",
    price_above_limit: "it cost more than your limit",
    below_minimum: "it was below the shop's minimum order",
    outside_delivery_area: "the shop no longer delivers there",
    address_removed: "its address was removed",
    payment_unavailable: "the shop was not taking cash",
    too_many_open_orders: "you already had 3 orders on the way",
    ordering_paused: "ordering was paused on your account that day",
    missed: "we did not place it in time. We are sorry",
  },
  // The two notifications of a regular order, in the languages the API does
  // not write: all there is to build them from is the order's number, or the
  // reason.
  notices: {
    placedTitle: "Your regular order is placed",
    placedBody: (number: string) => `Order ${number} has been placed for you. Pay in cash when it arrives.`,
    skippedTitle: "Today's regular order was not placed",
    skippedBody: (reason: string) => `Why: ${reason}.`,
  },
};
