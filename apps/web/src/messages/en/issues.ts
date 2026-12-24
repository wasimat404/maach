// Reporting a problem with a delivered order, and what came of it.
export const issues = {
  // The way in, under a delivered order.
  ask: "Something wrong with this order?",
  window: "You can report a problem for a day after delivery.",
  // Once that day has passed.
  tooLate: (shop: string) => `The day for reporting a problem with this order has passed. You can still call ${shop}.`,
  heading: "What went wrong?",
  // The API's names for the kinds of problem.
  kinds: {
    short_weight: "Less fish than I paid for",
    not_fresh: "The fish was not fresh",
    wrong_item: "A different fish came",
    wrong_cut: "Not cut the way I asked",
    missing_item: "Something was missing",
    damaged: "It arrived damaged",
    other: "Something else",
  },
  note: "Tell us what happened",
  noteOptional: "Tell us more (optional)",
  photos: {
    heading: "Photos",
    // For the problems a photograph shows.
    needed: "Add at least one photo, so we can see what you saw. Up to 3.",
    optional: "A photo helps, if you have one. Up to 3.",
    yours: (position: number) => `Photo ${position} of your report`,
  },
  send: "Send report",
  sending: "Sending…",
  cancel: "Not now",
  // The report, once made.
  yours: "You reported a problem",
  reported: (when: string) => `Reported ${when}`,
  open: "We are looking into it. The answer will appear here and in your notifications.",
  decided: "What was decided",
};
