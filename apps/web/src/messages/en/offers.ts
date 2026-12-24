// A fish as a tile or a row in a list, and the "+" that puts it in the cart.
export const offers = {
  percentOff: (percent: number) => `${percent}% off`,
  freshToday: "Fresh today",
  new: "New",
  bestPrice: "Best price",
  // Read out before the struck-through price a deal has replaced.
  usually: "usually",
  add: (fish: string, pack: string) => `Add ${fish}, ${pack}, to cart`,
  newCart: {
    title: "Start a new cart?",
    description: (shop: string) =>
      `Your cart has fish from ${shop}. An order comes from one shop, so adding this will empty it.`,
    keep: "Keep my cart",
    start: "Start a new cart",
  },
};
