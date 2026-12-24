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
};
