// The shop's own app: what a shopkeeper sees after signing in with the shop's number.
export const store = {
  brand: "MAACH for shops",
  tabs: { label: "Shop sections", home: "Home", products: "Products", orders: "Orders", account: "Account" },
  signIn: {
    title: "Sign in to your shop",
    intro: "Enter the mobile number your shop is registered with. We will text you a 6-digit code.",
    customers: "Looking to buy fish? Go to the shop front",
  },
  // What stands between a signed-in person and the shop's screens.
  gate: {
    checking: "Opening your shop…",
    failed: "Your shop could not be loaded.",
    signOut: "Sign out",
    notAShop: {
      title: "This is a customer's account",
      body: "A shop signs in with the number it was registered with. Sign out, then sign in with that number.",
    },
    notRegistered: {
      title: "No shop on this number yet",
      body: "This number has no shop registered with MAACH. To sell here, ask MAACH to register your shop.",
    },
    draft: {
      title: "Your registration is not finished",
      body: "Your shop's details or documents are incomplete. MAACH will be in touch to finish them with you.",
    },
    pending_review: {
      title: "Your shop is being checked",
      body: "MAACH is looking at your shop's details. You can list fish and take orders as soon as it is approved.",
    },
    rejected: {
      title: "Your shop was not approved",
      body: "MAACH could not approve your shop as it stands.",
      reason: (said: string) => `What MAACH said: ${said}`,
    },
    suspended: {
      title: "Your shop is suspended",
      body: "Orders are stopped for now. Call MAACH to find out why and what to do.",
    },
  },
  // What each way of preparing a fish is called, by the API's code for it.
  cuts: {
    whole: "Whole",
    cleaned: "Cleaned",
    bengali_cut: "Bengali cut",
    curry_cut: "Curry cut",
    steaks: "Steaks",
    fillet: "Fillet",
  },
  products: {
    title: "My Products",
    lead: "Manage fresh listings and stock",
    add: "Listing",
    addLabel: "Add a listing",
    searchLabel: "Search your listings",
    search: "Search fish name or SKU",
    // The chips above the list, each with how many listings it holds.
    filters: {
      label: "Which listings",
      all: (count: number) => `All ${count}`,
      active: (count: number) => `Active ${count}`,
      out: (count: number) => `Out of stock ${count}`,
      hidden: (count: number) => `Hidden ${count}`,
    },
    heading: "My catalogue",
    sortLabel: "Sort",
    sorts: { recent: "Recently added", name: "Name", price: "Price", stock: "Stock" },
    // "Whole • ₹/kg", or "3 cuts • ₹/kg" when the listing offers several.
    cuts: (count: number) => `${count} cuts`,
    perKg: "₹/kg",
    stock: (weight: string) => `${weight} in stock`,
    outOfStock: "Out of stock",
    hidden: "Hidden from customers",
    deal: (percent: number) => `${percent}% off today`,
    edit: (fish: string) => `Edit ${fish}`,
    none: "You have no listings yet. Add the first fish on your counter.",
    noMatch: "No listing matches that.",
    failed: "Your listings could not be loaded.",
  },
};
