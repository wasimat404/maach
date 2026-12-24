// How the counter is sorted: by the water a fish comes from, and by what is
// on it besides fish. Fish and cuts themselves are named by the API.
export const catalogue = {
  waters: {
    // `line` names a few of each, so the word "estuary" needs no explaining.
    pond: { label: "Pond fish", line: "Rui, katla, koi" },
    river: { label: "River fish", line: "Ilish, pabda, tangra" },
    estuary: { label: "Estuary", line: "Bhetki, parshe, bagda" },
    sea: { label: "Sea fish", line: "Pomfret, surmai, mackerel" },
  },
  kinds: { prawn: "Prawns", crab: "Crab", dried: "Dry fish" },
  // What a cut leaves and makes, by the store's own estimate. `low` and `high`
  // are weights ("375 g") or counts, and are the same when the store gave one figure.
  cut: {
    weighedWhole: "Weighed and priced before cutting.",
    leaves: (low: string, high: string) =>
      low === high ? `About ${low} after cutting` : `About ${low} to ${high} after cutting`,
    makes: (low: number, high: number) =>
      low === high ? `about ${low} ${low === 1 ? "piece" : "pieces"}` : `about ${low} to ${high} pieces`,
  },
  // What the photograph of a fish shows, for someone who cannot see it. One
  // entry per fish that has a picture of its own (src/photos).
  pictures: {
    ilish: "Ilish on ice",
    rohu: "Rohu on ice",
    koi: "A koi held in a hand",
    magur: "Live magur in a tub",
    shol: "A shol in a tank of water",
    pangas: "A pangas on a steel tray",
    tilapia: "Tilapia on ice",
    bhetki: "Bhetki laid out after the catch",
    pomfret: "Silver pomfret laid out for sale",
    mackerel: "Mackerel on ice",
    surmai: "A surmai cut across, showing its flesh",
    tuna: "A tuna on a wet deck",
    lote: "Lote on ice",
    "golda-chingri": "Golda prawns with blue claws on ice",
    "tiger-prawn": "Tiger prawns in a tray",
    "sea-crab": "Sea crabs on ice with their claws tied",
    "chingri-shutki": "A sack of dried shrimp",
  },
};
