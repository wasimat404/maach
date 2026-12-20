import type { CSSProperties } from "react";

const STEP_MS = 45;
// Past this many rows the wait would be felt, so the rest arrive together.
const MAX_STEPS = 8;

/**
 * The delay that makes the rows of a list arrive one after another rather
 * than all at once. Goes with the `animate-rise` class.
 */
function stagger(index: number): CSSProperties {
  return { animationDelay: `${Math.min(index, MAX_STEPS) * STEP_MS}ms` };
}

export { stagger };
