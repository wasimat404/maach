// A shop's own page: what is said of the shop at its head, the fish on its
// counter, and the controls that put a fish in the cart.
export const shop = {
  // The page's title until the shop's own name has loaded.
  title: "Fish shop",
  // The distance arrives written out, and may be "under 100 m".
  away: (distance: string) => `${distance} away`,
  back: "All shops",
  loading: "Loading the shop…",
  missing: {
    title: "This shop is not on MAACH",
    body: "The link may be old, or the shop may have closed its account.",
  },
  hours: {
    heading: "Opening hours",
    closed: "Closed",
    fromTo: (opens: string, closes: string) => `${opens} to ${closes}`,
  },
  doesNotDeliver: (place: string, radius: string) =>
    `This shop does not deliver to ${place}. It delivers up to ${radius} from its counter.`,
  fish: {
    heading: "Today's fish",
    none: "This shop has not listed any fish yet.",
    more: "Show more fish",
  },
  item: {
    // Read out before the struck-through price of a fish on offer.
    usually: "usually",
    // `until` is the whole phrase for when the deal ends: "until 9:00 pm".
    dealOff: (percent: number, until: string) => `${percent}% off ${until}`,
    dealOn: (until: string) => `On offer ${until}`,
    freshToday: "Fresh today",
    isNew: "New",
    cuts: "Cuts",
    fromInSteps: (from: string, step: string) => `From ${from}, in steps of ${step}`,
    soldOut: "Sold out today",
  },
  add: {
    cutFor: (fish: string) => `Cut for ${fish}`,
    add: "Add to cart",
    added: "Added",
    inCart: (weight: string) => `${weight} in your cart.`,
    inCartAllLeft: (weight: string) => `${weight} in your cart, which is all this shop has left.`,
    viewCart: "View cart",
    newCart: {
      title: "Start a new cart?",
      body: (shop: string) =>
        `Your cart has fish from ${shop}. An order comes from one shop, so adding this will empty it.`,
      keep: "Keep my cart",
      start: "Start a new cart",
    },
  },
  // What a screen reader calls the two ends of a weight's stepper, here and in the cart.
  stepper: {
    less: (fish: string) => `Less ${fish}`,
    more: (fish: string) => `More ${fish}`,
    // In the cart, where one step down from the least a shop sells takes the fish out.
    remove: (fish: string) => `Remove ${fish}`,
  },
};
