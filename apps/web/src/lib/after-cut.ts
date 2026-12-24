// What a weight of fish comes to after it has been cut, by the store's own
// estimate. Fish is weighed whole and priced on that weight; a store may say
// roughly what share of it a cut leaves and how many pieces a kilogram makes.

interface Span {
  min: number;
  max: number;
}

/**
 * The weight left of grams after a cut that leaves a share of it, as a range
 * in grams, each end rounded to the nearest 5 g. An estimate given to the
 * gram would claim a precision a fishmonger's knife does not have.
 */
export function weightAfterCut(grams: number, percent: Span): Span {
  const left = (share: number) => Math.round((grams * share) / 100 / 5) * 5;
  return { min: left(percent.min), max: left(percent.max) };
}

/**
 * The pieces grams makes at so many to the kilogram, as a range of whole
 * pieces, never fewer than one: half a kilogram at "10 to 12 a kilogram" is
 * 5 to 6 pieces.
 */
export function piecesIn(grams: number, perKg: Span): Span {
  const count = (each: number) => Math.max(1, Math.round((grams * each) / 1000));
  return { min: count(perKg.min), max: count(perKg.max) };
}
