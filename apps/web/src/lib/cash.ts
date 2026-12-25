// What a shop types when it records the cash it took for an order, turned
// into what the API is sent. The API decides what is allowed; this only stops
// what is plainly a slip before it is sent.

/** What is wrong with an entry, for the screen to say in the shop's language. */
export type CashProblem = "amount" | "tooMuch" | "needsNote";

export type CashEntry = { collectedPaise: number; note: string | undefined } | { problem: CashProblem };

/**
 * "300" → 30000; "300.5" → 30050; "₹ 1,250.75" → 125075. Null for anything
 * that is not an amount of money: letters, a negative, a third decimal place.
 * Paise are worked out from the digits, never by multiplying a fraction,
 * which would make 300.29 into 30028.999….
 */
export function paiseFromRupees(text: string): number | null {
  const cleaned = text.replace(/[₹,\s]/g, "");
  const parts = /^(\d{1,7})(?:\.(\d{1,2}))?$/.exec(cleaned);
  if (!parts) {
    return null;
  }
  const rupees = Number(parts[1]);
  const paise = Number((parts[2] ?? "").padEnd(2, "0"));
  return rupees * 100 + paise;
}

/**
 * Checks what was typed against the bill. Less than the bill has to come
 * with the reason; more than the bill is a slip of the finger.
 */
export function cashEntry(amountText: string, noteText: string, duePaise: number): CashEntry {
  const collectedPaise = paiseFromRupees(amountText);
  if (collectedPaise === null) {
    return { problem: "amount" };
  }
  if (collectedPaise > duePaise) {
    return { problem: "tooMuch" };
  }
  const note = noteText.trim();
  if (collectedPaise < duePaise && note === "") {
    return { problem: "needsNote" };
  }
  // A note on a bill paid in full says nothing the amount does not.
  return { collectedPaise, note: collectedPaise < duePaise ? note : undefined };
}
