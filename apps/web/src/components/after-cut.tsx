"use client";

import { piecesIn, weightAfterCut } from "@/lib/after-cut";
import { useFormat, useT } from "@/lib/i18n/provider";
import { cn } from "@/lib/utils";

interface Span {
  min: number;
  max: number;
}

interface AfterCutProps {
  /** The weight paid for, before cutting. */
  grams: number;
  /** What the store says the cut leaves of it and makes of it; null where it has not said. */
  afterCutPercent: Span | null;
  piecesPerKg: Span | null;
  className?: string;
}

/**
 * "About 375 g to 400 g after cutting, about 5 to 6 pieces": what a weight of
 * fish comes to once it is cut, where the store has said. It is shown beside
 * the weight wherever a weight is chosen or charged for, in the same words,
 * so that the half kilogram on the bill and the fish in the bag are never a
 * surprise to each other. A store that has said nothing is not guessed for.
 */
function AfterCut({ grams, afterCutPercent, piecesPerKg, className }: AfterCutProps) {
  const t = useT().catalogue.cut;
  const f = useFormat();
  const parts: string[] = [];
  if (afterCutPercent) {
    const left = weightAfterCut(grams, afterCutPercent);
    parts.push(t.leaves(f.weight(left.min), f.weight(left.max)));
  }
  if (piecesPerKg) {
    const pieces = piecesIn(grams, piecesPerKg);
    parts.push(t.makes(pieces.min, pieces.max));
  }
  if (parts.length === 0) {
    return null;
  }
  return <p className={cn("tabular text-xs text-text-secondary", className)}>{parts.join(", ")}</p>;
}

export { AfterCut };
