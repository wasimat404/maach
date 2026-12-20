// The small buzz a phone gives when something on screen is pressed.
//
// Browsers on Android have `navigator.vibrate`. Safari on an iPhone does not,
// but from iOS 17.4 it ticks the phone when a switch-style checkbox changes, so
// a hidden one is kept for that and flipped by a click on its label. Where
// neither exists (a laptop, an older iPhone) nothing happens.

type Feel = "tap" | "success" | "warning";

// Milliseconds on, off, on. A tap is barely there; success is a short then a
// longer beat; a warning is two equal knocks.
const PATTERN: Record<Feel, number | number[]> = {
  tap: 8,
  success: [12, 70, 28],
  warning: [28, 60, 28],
};

let switchLabel: HTMLLabelElement | null = null;

/** The hidden switch whose toggling makes an iPhone tick. Made on first use. */
function iosSwitch(): HTMLLabelElement {
  if (!switchLabel) {
    const input = document.createElement("input");
    input.type = "checkbox";
    input.setAttribute("switch", "");
    switchLabel = document.createElement("label");
    switchLabel.setAttribute("aria-hidden", "true");
    switchLabel.style.display = "none";
    switchLabel.append(input);
    document.body.append(switchLabel);
  }
  return switchLabel;
}

/**
 * Buzzes the phone. Must be called from inside a press or a click: browsers
 * ignore it otherwise.
 */
function haptic(feel: Feel = "tap"): void {
  if (typeof navigator === "undefined") {
    return;
  }
  if (typeof navigator.vibrate === "function") {
    navigator.vibrate(PATTERN[feel]);
    return;
  }
  // One tick is all the switch can give, whatever the feel asked for.
  iosSwitch().click();
}

export { haptic };
