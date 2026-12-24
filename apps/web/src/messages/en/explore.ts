// Explore: the search and its microphone, the waters, the list of what is on
// sale, and the filter sheet behind the button beside the count.
export const explore = {
  home: "Home",
  title: "Explore seafood",
  noPlace: {
    heading: "Choose where to deliver first",
    line: "We show the fish that the shops near you have today.",
    choose: "Choose a place",
  },
  search: {
    label: "Search for a fish",
    placeholder: "Find your favorite catch",
    // In the field, and then read out below it, while the microphone is on.
    listening: "Listening…",
    listeningHint: "Listening. Say the name of a fish.",
  },
  voice: {
    start: "Search by voice",
    stop: "Stop listening",
    // Keyed by why nothing was heard (ListenProblem in lib/voice.ts).
    problems: {
      blocked: "The microphone is switched off for MAACH in this browser. Allow it in the site's settings, or type the name.",
      "no-microphone": "No microphone was found. Type the name of the fish instead.",
      "nothing-heard": "We did not catch that. Tap the microphone and say the name of a fish.",
      offline: "Voice search needs a connection. Check yours and try again, or type the name.",
    },
  },
  waters: { heading: "Shop categories", all: "All fish" },
  today: {
    heading: "Today",
    options: { deals: "On offer", fresh: "Fresh today", new: "New" },
  },
  active: {
    heading: "Active filters",
    clear: "Clear all",
    remove: (filter: string) => `Remove ${filter}`,
  },
  choices: {
    heading: "Fresh choices",
    // `more` when there are further pages, so the count is "at least".
    count: (count: number, more: boolean) => `${count}${more ? "+" : ""} fresh ${count === 1 ? "choice" : "choices"}`,
  },
  filter: {
    // The button that opens the sheet says the order in force once one is chosen.
    button: {
      relevance: "Filter",
      price_asc: "Price: low",
      price_desc: "Price: high",
      rating: "Top rated",
      distance: "Nearest",
      discount: "Saving",
      newest: "Newest",
    },
    // Read out after the button's words.
    hint: ": open filters and sorting",
  },
  finding: "Finding what is on sale…",
  elsewhere: "MAACH delivers in Kolkata, Howrah, Salt Lake and New Town. Choose a place there to see its fish.",
  none: (place: string) => `No shop delivering to ${place} has any of these today.`,
  noneFor: (place: string, query: string) => `No shop delivering to ${place} has “${query}” today.`,
  clearFilters: "Clear the filters",
  more: "Show more fish",
  price: {
    heading: "Price per kg",
    any: "Any price",
    // The top of the slider is no upper limit.
    andAbove: (low: string) => `${low} and above`,
    lowest: "Lowest price per kilogram",
    highest: "Highest price per kilogram",
    rupees: (value: number) => `${value} rupees`,
  },
  cuts: {
    whole: "Whole",
    cleaned: "Cleaned",
    bengali_cut: "Bengali cut",
    curry_cut: "Curry cut",
    steaks: "Steaks",
    fillet: "Fillet",
  },
  sorts: {
    relevance: "Recommended",
    price_asc: "Price: low to high",
    price_desc: "Price: high to low",
    rating: "Top-rated shops first",
    distance: "Nearest shops first",
    discount: "Biggest saving first",
    newest: "Newest first",
  },
  sheet: {
    title: "Filter seafood",
    description: "Find exactly what you are looking for",
    close: "Close",
    water: "Water",
    kind: "Kind",
    any: "Any",
    rating: "Shop rating",
    anyRating: "Any rating",
    cut: "Preparation style",
    sortBy: "Sort by",
    reset: "Reset all",
    show: "Show fish",
    showCount: (count: number, more: boolean) => `Show ${count}${more ? "+" : ""} fish`,
  },
};
