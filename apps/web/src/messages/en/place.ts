// Saying where to deliver: the bar that shows the place, and the picker.
export const place = {
  deliverTo: "Deliver to",
  pickerTitle: "Where should we deliver?",
  pickerLine: "Stores and prices are shown for this place.",
  useCurrent: "Use my current location",
  finding: "Finding you…",
  // What a place chosen by the device's position is called.
  currentLocation: "Current location",
  // The same, when the position is within reach of a neighbourhood we know.
  near: (area: string) => `Near ${area}`,
  yourAddresses: "Your addresses",
  manage: "Manage",
  pickArea: "Or pick an area",
  // One sentence with a link in it; the link falls where the language puts it.
  signInToSave: { before: "", link: "Sign in", after: " to save your address for next time." },
  // Why the device's position could not be had.
  locating: {
    unsupported: "This browser cannot share its location. Pick an area instead.",
    denied: "Location access was turned down. Allow it in the browser, or pick an area instead.",
    unavailable: "We could not find your location. Try again, or pick an area instead.",
  },
  // The neighbourhoods of lib/place.ts, by the name each is stored under.
  localities: {
    Alipore: "Alipore",
    Ballygunge: "Ballygunge",
    Behala: "Behala",
    "Dum Dum": "Dum Dum",
    Garia: "Garia",
    Gariahat: "Gariahat",
    Howrah: "Howrah",
    Jadavpur: "Jadavpur",
    Kasba: "Kasba",
    "New Town": "New Town",
    "Park Street": "Park Street",
    "Salt Lake": "Salt Lake",
    "Salt Lake Sector V": "Salt Lake Sector V",
    Shyambazar: "Shyambazar",
    Tollygunge: "Tollygunge",
  },
};
