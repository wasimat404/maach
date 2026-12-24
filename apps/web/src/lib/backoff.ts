// How long to wait before trying something again.
//
// When the API restarts, every open order page loses its stream in the same
// instant. If each waited exactly one second and came back, they would all
// arrive together, and again a second later. So the wait doubles with each
// failure, and within it has an element of chance, which spreads a crowd out
// in time.

/** The longest first wait, and the ceiling waits grow to. */
export const RETRY_FIRST_MS = 1_000;
export const RETRY_MAX_MS = 15_000;

/**
 * The wait before the next try after `failures` in a row (one or more).
 * `chance` is a number from 0 up to 1, Math.random() outside tests. The wait
 * is in the upper half of a ceiling that doubles with each failure: never
 * less than half a second, never more than fifteen.
 */
export function retryWait(failures: number, chance: number): number {
  const ceiling = Math.min(RETRY_MAX_MS, RETRY_FIRST_MS * 2 ** Math.max(0, failures - 1));
  return Math.round(ceiling / 2 + (ceiling / 2) * chance);
}
