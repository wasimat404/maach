// The address book, and the form an address is added or changed with.
export const addresses = {
  title: "Your addresses",
  back: "Your account",
  empty: "You have not saved an address yet. Add the one you want your fish delivered to.",
  isDefault: "Default",
  landmark: (landmark: string) => `Landmark: ${landmark}`,
  edit: "Edit",
  makeDefault: "Make default",
  remove: "Remove",
  add: "Add an address",
  full: (most: number) => `An account holds up to ${most} addresses. Remove one to add another.`,
  removing: {
    title: (label: string) => `Remove ${label}?`,
    // The address is as the customer typed it.
    note: (line1: string, city: string, pincode: string) =>
      `${line1}, ${city} ${pincode}. Orders already sent there are not affected.`,
    keep: "Keep it",
    remove: "Remove",
    busy: "Removing…",
  },
  form: {
    addTitle: "Add an address",
    editTitle: (label: string) => `Edit ${label}`,
    serviceArea: "We deliver in Kolkata, Howrah, Salt Lake and New Town.",
    // What a new address is called until the customer names it, and the
    // example in the empty field. It is saved as it is written here.
    defaultName: "Home",
    fields: {
      label: "Name",
      line1: "Flat or house, and street",
      line2: "Area (optional)",
      landmark: "Landmark (optional)",
      landmarkExample: "Opposite the sweet shop",
      city: "City",
      pincode: "PIN code",
    },
    problems: {
      nameMissing: "Give the address a name, such as Home or Office.",
      tooLong: (most: number) => `At most ${most} characters.`,
      line1Missing: "A flat or house number and street are required.",
      cityMissing: "A city is required.",
      pincode: "A PIN code is six digits.",
      pinMissing: "Pin the address so the rider can find it.",
      // The API says what is wrong with a field, in English.
      fromApi: (problem: string) => `This ${problem}.`,
    },
    pin: {
      heading: "Pin",
      fresh: "Pinned to where you are now.",
      kept: "This address already has a pin. Drop a new one only if it was wrong.",
      none: "Stand at the door and pin the spot. The rider is sent here, and it decides which shops reach you.",
      finding: "Finding you…",
      again: "Pin again from here",
      first: "Pin where I am now",
      // Keyed by why the browser could not say where the device is.
      failed: {
        unsupported: "This browser cannot share its location. Pick an area instead.",
        denied: "Location access was turned down. Allow it in the browser, or pick an area instead.",
        unavailable: "We could not find your location. Try again, or pick an area instead.",
      },
    },
    cancel: "Cancel",
    saving: "Saving…",
    saveChanges: "Save changes",
    saveAddress: "Save address",
  },
};
