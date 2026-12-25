// The notifications screen.
export const notifications = {
  title: "Notifications",
  back: "Your account",
  empty: "Nothing yet. News of your orders will appear here.",
  // Read out after the title of one that has not been seen.
  isNew: "(new)",
  showOlder: "Show older",
  // What each kind of notification says, by who it was written for and the
  // API's name for the kind. The API writes its own words, in English, when
  // the thing happens, and in English the screen shows those; these are for
  // the languages the API does not write. All there is to build them from is
  // the order's number, so they do not name the shop or give a reason as the
  // API's do.
  notices: {
    customer: {
      order_accepted: {
        title: () => "Order accepted",
        body: (number: string) => `The shop has accepted order ${number}.`,
      },
      order_preparing: {
        title: () => "Your fish is being prepared",
        body: (number: string) => `The shop is preparing order ${number}.`,
      },
      order_ready: {
        title: () => "Order packed",
        body: (number: string) => `Order ${number} is packed and about to leave the shop.`,
      },
      order_out_for_delivery: {
        title: () => "On its way",
        body: (number: string) => `Order ${number} is on its way to you.`,
      },
      order_delivered: {
        title: () => "Delivered",
        body: (number: string) => `Order ${number} has been delivered. Tell us how it was.`,
      },
      // One kind for a shop that said no and for one that never answered.
      order_declined: {
        title: () => "Order not taken",
        body: (number: string) => `The shop could not take order ${number}. You have not been charged.`,
      },
      order_cancelled: {
        title: () => "Order cancelled",
        body: (number: string) => `Order ${number} was cancelled by MAACH support.`,
      },
      // The answer to a problem the customer reported. Its body is what
      // whoever answered wrote, and is shown as they wrote it in every language.
      issue_resolved: {
        title: (number: string) => `About your report on order ${number}`,
        body: null,
      },
      // What the shop says it was paid. The amount is on the order.
      cash_recorded: {
        title: () => "Payment recorded",
        body: (number: string) => `The shop has recorded the cash it took for order ${number}. Open the order to see the amount.`,
      },
    },
    // Someone who owns a shop and also buys has these in the same inbox.
    store: {
      order_placed: {
        title: (number: string) => `New order ${number}`,
        body: () => "Accept or decline it in time.",
      },
      order_declined: {
        title: (number: string) => `Order ${number} timed out`,
        body: () => "It was not accepted in time and has been declined.",
      },
      order_cancelled: {
        title: (number: string) => `Order ${number} cancelled`,
        body: () => "This order has been cancelled.",
      },
      issue_reported: {
        title: (number: string) => `Problem reported with order ${number}`,
        body: () => "The customer has reported a problem. MAACH support will look at it and may ring you.",
      },
    },
  },
};
