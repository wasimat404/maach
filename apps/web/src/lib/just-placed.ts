// Remembers, for the length of one navigation, which order was placed a moment
// ago. The cart writes it; the order screen it lands on reads it once and
// celebrates. It lives in sessionStorage so that reloading the order page, or
// opening it later from the order list, does not celebrate again.

const KEY = "maach.just-placed";

function markJustPlaced(orderId: string): void {
  try {
    window.sessionStorage.setItem(KEY, orderId);
  } catch {
    // Storage can be switched off; the order is placed all the same.
  }
}

/** True the first time it is asked about the order just placed, false ever after. */
function takeJustPlaced(orderId: string): boolean {
  try {
    if (window.sessionStorage.getItem(KEY) !== orderId) {
      return false;
    }
    window.sessionStorage.removeItem(KEY);
    return true;
  } catch {
    return false;
  }
}

/** Drops the note, for when whoever placed the order signs out. */
function forgetJustPlaced(): void {
  try {
    window.sessionStorage.removeItem(KEY);
  } catch {
    // Nothing was kept.
  }
}

export { forgetJustPlaced, markJustPlaced, takeJustPlaced };
