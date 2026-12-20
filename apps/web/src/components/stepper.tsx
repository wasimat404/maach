import { Minus, Plus } from "lucide-react";

interface StepperEnd {
  /** What a screen reader calls this end, e.g. "Less Ilish". */
  label: string;
  disabled?: boolean;
  onPress: () => void;
}

interface StepperProps {
  /** The amount as it should be read, e.g. "1.5 kg". */
  label: string;
  less: StepperEnd;
  more: StepperEnd;
}

/**
 * The stepper from the component inventory, "−  1 kg  +", as one capsule. The
 * amount gives a small bounce each time it changes; it is keyed on its own
 * text so that only a real change replays it.
 */
function Stepper({ label, less, more }: StepperProps) {
  return (
    <div className="inline-flex h-10 items-center rounded-chip border border-border bg-surface shadow-card">
      <StepperButton end={less}>
        <Minus className="size-4" aria-hidden="true" />
      </StepperButton>
      <output aria-live="polite" className="min-w-16 text-center font-heading text-text">
        <span key={label} className="inline-block animate-pop">
          {label}
        </span>
      </output>
      <StepperButton end={more}>
        <Plus className="size-4" aria-hidden="true" />
      </StepperButton>
    </div>
  );
}

function StepperButton({ end, children }: { end: StepperEnd; children: React.ReactNode }) {
  return (
    <button
      type="button"
      data-ripple=""
      aria-label={end.label}
      disabled={end.disabled}
      onClick={end.onPress}
      className="relative flex size-10 items-center justify-center rounded-chip text-primary transition-transform duration-200 ease-soft active:scale-90 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:text-text-muted"
    >
      {children}
    </button>
  );
}

export { Stepper };
