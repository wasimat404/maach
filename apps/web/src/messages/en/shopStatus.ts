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
};
