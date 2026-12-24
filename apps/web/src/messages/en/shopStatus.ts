// What is said of a shop in a list and at the head of its page: whether it is
// open, how it is rated, and what it charges to deliver.
export const shopStatus = {
  open: "Open",
  closed: "Closed",
  notTakingOrders: "Not taking orders at the moment",
  // Read out after the rating itself: "4.3 out of 5, from 27 reviews".
  ratingFrom: (count: number) => `out of 5, from ${count === 1 ? "1 review" : `${count} reviews`}`,
  // The terms are joined with " · ", leaving out what does not apply.
  freeDelivery: "Free delivery",
  delivery: (fee: string) => `${fee} delivery`,
  freeAbove: (amount: string) => `free above ${amount}`,
  minOrder: (amount: string) => `min order ${amount}`,
  // How long the shop usually takes to deliver, measured from its recent
  // deliveries, as hours and the minutes over. Short, beside its rating:
  // "about 45 min", "about 1 hr 15 min".
  usually: (hours: number, minutes: number) =>
    hours === 0 ? `about ${minutes} min` : minutes === 0 ? `about ${hours} hr` : `about ${hours} hr ${minutes} min`,
  // The same in full, in the cart and on an order that is on its way, and
  // read out in place of the short form.
  usuallyDelivers: (shop: string, hours: number, minutes: number) =>
    `${shop} usually delivers in ${
      hours === 0
        ? `about ${minutes} minutes`
        : minutes === 0
          ? `about ${hours === 1 ? "an hour" : `${hours} hours`}`
          : `about ${hours} hr ${minutes} min`
    }.`,
};
