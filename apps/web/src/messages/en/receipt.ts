// The receipt of an order: one page that prints, or saves as a PDF.
export const receipt = {
  title: "Receipt",
  back: "The order",
  // On the order's page.
  link: "Receipt",
  order: (number: string) => `Order ${number}`,
  placed: (when: string) => `Placed ${when}`,
  delivered: (when: string) => `Delivered ${when}`,
  from: "From",
  to: "Delivered to",
  toPending: "Delivering to",
  // The columns of the lines.
  item: "Item",
  weight: "Weight",
  rate: "Rate",
  amount: "Amount",
  // "+ ₹20/kg cutting", after the price of the fish.
  cuttingRate: (rate: string) => `+ ${rate} cutting`,
  fish: "Fish",
  cutting: "Cutting",
  delivery: "Delivery",
  free: "Free",
  discount: "Discount",
  total: "Total",
  payment: "Payment",
  cash: "Cash on delivery",
  paid: "Paid",
  due: "To pay when it arrives",
  nothingDue: "Nothing to pay",
  partPaid: (amount: string) => `${amount} paid`,
  unrecorded: "Not yet recorded by the shop",
  print: "Print or save as PDF",
  // Under everything. A tax invoice is a legal document with its own
  // requirements; this is not one, and says so.
  note: "This is a record of your order with the shop, at the shop's prices on the day. It is not a tax invoice.",
  missing: "This order could not be found.",
};
