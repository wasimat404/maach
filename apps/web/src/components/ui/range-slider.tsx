"use client";

import * as React from "react";

interface RangeSliderProps {
  /** The ends of the track. */
  min: number;
  max: number;
  step: number;
  /** The chosen range, lower end first. */
  value: [number, number];
  onChange: (value: [number, number]) => void;
  /** What a screen reader calls each thumb, e.g. "Lowest price per kilogram". */
  labels: [string, string];
  /** How a value is read out, e.g. "₹250". */
  format: (value: number) => string;
}

/**
 * A track with two thumbs, for choosing a range. It is two native range inputs
 * laid over one another, so the keyboard, touch and screen readers all work as
 * they do for any slider; the thumbs cannot cross, and stop one step apart.
 */
function RangeSlider({ min, max, step, value, onChange, labels, format }: RangeSliderProps) {
  const [low, high] = value;
  const percent = (v: number) => ((v - min) / (max - min)) * 100;
  return (
    <div className="range relative h-7" style={{ "--from": `${percent(low)}%`, "--to": `${percent(high)}%` } as React.CSSProperties}>
      <div className="range-track" aria-hidden="true" />
      <input
        type="range"
        min={min}
        max={max}
        step={step}
        value={low}
        aria-label={labels[0]}
        aria-valuetext={format(low)}
        onChange={(event) => onChange([Math.min(Number(event.target.value), high - step), high])}
      />
      <input
        type="range"
        min={min}
        max={max}
        step={step}
        value={high}
        aria-label={labels[1]}
        aria-valuetext={format(high)}
        onChange={(event) => onChange([low, Math.max(Number(event.target.value), low + step)])}
      />
    </div>
  );
}

export { RangeSlider };
