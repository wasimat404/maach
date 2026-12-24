// The heart on a fish or a shop, and the screen that lists what it has saved.
export const saved = {
  title: "Saved",
  subtitle: "Your wish list and favourite shops",
  back: "Your account",
  loading: "Loading what you saved…",
  empty: {
    heading: "Nothing saved yet",
    line: "Tap the heart on a fish or a shop and it will be waiting for you here.",
    look: "Look at today's fish",
  },
  wishList: "Your wish list",
  choosePlace: "Choose where to deliver on the home screen to see who has each one today.",
  // `pricePerKg` is the lowest price among the shops, already written as "₹320/kg".
  onSale: (pricePerKg: string, shops: number) => `From ${pricePerKg} at ${shops} ${shops === 1 ? "shop" : "shops"} near you`,
  notOnSale: "Not on sale near you today",
  shops: "Favourite shops",
  noReviews: "No reviews yet",
  // What the heart is called, by the name of the fish or the shop it is on.
  save: (name: string) => `Save ${name}`,
  remove: (name: string) => `Remove ${name} from your saved list`,
  // Why a tap on the heart did not hold (SaveProblem in lib/saved.ts). No
  // connection is said in the words of errors.network.
  problems: {
    loading: "Your saved list is still loading. Try again in a moment.",
    full: "Your list is full. Remove something to save this.",
    failed: "Could not save that. Try again.",
  },
};
