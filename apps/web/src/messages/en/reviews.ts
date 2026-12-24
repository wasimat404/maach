// Reviews: what is added to the review of an order beyond its stars and
// words, and the list of a shop's reviews on its page.
export const reviews = {
  // The two things about an order a customer may rate on their own.
  parts: { fish: "The fish", delivery: "The delivery" },
  partsHint: "Rate each on its own, if you like",
  // What a screen reader calls one star of a part: "The fish: 4 out of 5".
  ratePart: (part: string, stars: number) => `${part}: ${stars} out of 5`,
  // How a part's rating is written beside a review: "The fish 4/5".
  partRating: (part: string, stars: number) => `${part} ${stars}/5`,
  photos: {
    heading: "Add photos (optional)",
    hint: "Up to 3. Each is made smaller before it is sent, and where it was taken is not kept.",
    add: "Add a photo",
    remove: (position: number) => `Remove photo ${position}`,
    yours: (position: number) => `Photo ${position} of your review`,
    preparing: "Getting the photo ready…",
    problems: {
      "not-a-picture": "That file is not a picture we can use.",
      "too-large": "That picture could not be made small enough to send.",
    },
    sending: (position: number, of: number) => `Sending photo ${position} of ${of}…`,
    notSent: "A photo could not be sent. Check your connection and try again.",
    // A photograph in a review, as a button that opens it larger.
    open: (position: number, of: number) => `Open photo ${position} of ${of}`,
    large: (position: number, of: number) => `Photo ${position} of ${of}`,
    close: "Close",
  },
  hidden: "MAACH has taken this review down. Only you can see it.",
  shop: {
    heading: "What customers say",
    count: (reviews: number) => (reviews === 1 ? "1 review" : `${reviews} reviews`),
    none: "Nobody has reviewed this shop yet.",
    more: "Show more reviews",
    failed: "The reviews could not be loaded.",
  },
};
