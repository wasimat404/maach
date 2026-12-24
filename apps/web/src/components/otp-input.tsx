"use client";

import * as React from "react";

import { useT } from "@/lib/i18n/provider";
import { cn } from "@/lib/utils";

const LENGTH = 6;

interface OtpInputProps {
  value: string;
  onChange: (value: string) => void;
  /** Called once all six digits are present. */
  onComplete?: (value: string) => void;
  disabled?: boolean;
  invalid?: boolean;
  "aria-describedby"?: string;
}

// The 6-box code input from the component inventory. It is six real inputs so
// each box can be focused and corrected, but typing, backspace and paste behave
// as if it were one field.
function OtpInput({ value, onChange, onComplete, disabled, invalid, ...aria }: OtpInputProps) {
  const boxes = React.useRef<(HTMLInputElement | null)[]>([]);
  const t = useT().signIn.code;

  const commit = (next: string, focusIndex: number) => {
    const digits = next.replace(/\D/g, "").slice(0, LENGTH);
    onChange(digits);
    boxes.current[Math.min(focusIndex, LENGTH - 1)]?.focus();
    if (digits.length === LENGTH) {
      onComplete?.(digits);
    }
  };

  const handleChange = (index: number, raw: string) => {
    const typed = raw.replace(/\D/g, "");
    if (typed === "") {
      return;
    }
    // The value has no gaps: a digit typed into a later, empty box joins the end.
    const at = Math.min(index, value.length);
    // More than one digit arrives when the browser autofills the SMS code or the
    // user pastes into a box: spread it from this box onwards.
    const next = (value.slice(0, at) + typed + value.slice(at + typed.length)).slice(0, LENGTH);
    commit(next, at + typed.length);
  };

  const handleKeyDown = (index: number, event: React.KeyboardEvent<HTMLInputElement>) => {
    if (event.key === "Backspace") {
      event.preventDefault();
      if (value[index] !== undefined) {
        commit(value.slice(0, index) + value.slice(index + 1), index);
      } else if (value.length > 0) {
        commit(value.slice(0, -1), value.length - 1);
      }
    } else if (event.key === "ArrowLeft" && index > 0) {
      event.preventDefault();
      boxes.current[index - 1]?.focus();
    } else if (event.key === "ArrowRight" && index < LENGTH - 1) {
      event.preventDefault();
      boxes.current[index + 1]?.focus();
    }
  };

  return (
    <div role="group" aria-label={t.boxes} className="flex justify-between gap-2" {...aria}>
      {Array.from({ length: LENGTH }, (_, index) => (
        <input
          key={index}
          ref={(element) => {
            boxes.current[index] = element;
          }}
          type="text"
          inputMode="numeric"
          pattern="[0-9]*"
          autoComplete={index === 0 ? "one-time-code" : "off"}
          aria-label={t.digit(index + 1)}
          aria-invalid={invalid || undefined}
          disabled={disabled}
          value={value[index] ?? ""}
          onChange={(event) => handleChange(index, event.target.value)}
          onKeyDown={(event) => handleKeyDown(index, event)}
          onFocus={(event) => event.target.select()}
          className={cn(
            "tabular h-14 w-full min-w-0 rounded-button border border-input bg-surface text-center text-xl font-heading text-text",
            "transition-[border-color,background-color,box-shadow] duration-200 ease-soft",
            "focus-visible:border-primary focus-visible:outline-none focus-visible:ring-4 focus-visible:ring-ring/15",
            "disabled:cursor-not-allowed disabled:opacity-60",
            // A box that holds a digit is tinted, so the eye sees how far along the code is.
            value[index] !== undefined && "border-primary/40 bg-primary-soft",
            invalid && "border-danger",
          )}
        />
      ))}
    </div>
  );
}

export { OtpInput };
