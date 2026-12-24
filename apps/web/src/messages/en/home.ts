// The home screen: the first visit, the storefront once a place is chosen,
// and the list of shops at its foot.
export const home = {
  first: {
    heading: "Fresh fish from shops near you",
    line: "Tell us where to deliver and we will show the fish shops that reach you.",
    ilishAlt: "Ilish on ice at a fish market",
    prawnsAlt: "Raw prawns on a banana leaf",
    fishermanAlt: "A fisherman pulling in his net from a wooden boat",
    language: "Language",
  },
  notifications: (unread: number) => (unread > 0 ? `Notifications, ${unread} unread` : "Notifications"),
  search: "Search rohu, prawns, pomfret…",
  banner: {
    alt: "Ilish on ice",
    eyebrow: "Today's fresh catch",
    headline: "From coast to kitchen.",
    line: "Cleaned, packed & chilled",
    action: "Shop today",
  },
  categories: "Shop by category",
  seeAll: "See all",
  picks: {
    heading: "Fresh picks",
    line: (place: string) => `On the counters near ${place} today`,
    finding: (place: string) => `Finding what is on sale near ${place}…`,
    nothing: (place: string) => `Nothing is on sale near ${place} right now.`,
  },
  rails: {
    deals: { heading: "Today's deals", line: "Marked down by the shops, while it lasts", seeAll: "See all deals" },
    fresh: { heading: "Just in today", line: "Taken in by the shops this morning", seeAll: "See all that came in today" },
    new: {
      heading: "New in the market",
      line: "On a counter near you for the first time this week",
      seeAll: "See all that is new",
    },
    again: { heading: "Buy again", line: "What you had before, as you had it", seeAll: "See your orders" },
    // For the rail of one water, whose heading is the water's own name.
    seeAllOf: (water: string) => `See all ${water.toLowerCase()}`,
  },
  shops: {
    finding: (place: string) => `Finding fish shops near ${place}…`,
    elsewhereHeading: "We are not there yet",
    elsewhereLine: "MAACH delivers in Kolkata, Howrah, Salt Lake and New Town. Choose a place there to see its fish shops.",
    noneHeading: "No fish shops deliver here yet",
    noneLine: (place: string) => `Nobody reaches ${place} at the moment. Try a nearby area, or check back soon.`,
    heading: (place: string) => `Fish shops delivering to ${place}`,
    more: "Show more shops",
  },
};
