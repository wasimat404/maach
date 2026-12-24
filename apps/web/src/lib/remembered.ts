// What the storefront's screens last showed, kept for the life of the tab.
//
// Going from the home screen to a shop and back used to mean two waits: each
// screen asked the API afresh and drew grey boxes meanwhile. Now a screen
// that has been shown before is shown again at once from here, and asked for
// again behind it; if the answer differs, the screen changes to it. Nothing
// here is trusted for more than showing: what a cart costs and whether an
// order goes through are always the API's to say.
//
// Only what is the same for everybody is kept (shops, fish, prices, reviews),
// never anything of the person's own, so there is nothing to clear on sign-out.

/** How long a screen's last answer is worth showing before asking again. */
const KEEP_MS = 5 * 60_000;

/** How many answers are kept. The oldest goes when one more arrives. */
const MOST = 80;

interface Kept {
  value: unknown;
  at: number;
}

// A Map remembers the order things were put in, which is all an
// oldest-out-first store needs: reading or writing an entry moves it to the end.
const kept = new Map<string, Kept>();

// How many times something has been remembered. Something on screen that is
// worked out from what another screen remembered (the cart bar, from a shop's
// page) watches this to know when to look again.
let changes = 0;
const watchers = new Set<() => void>();

/** Calls watcher whenever something is remembered. */
export function watchMemory(watcher: () => void): () => void {
  watchers.add(watcher);
  return () => {
    watchers.delete(watcher);
  };
}

/** A number that is different after every change, for useSyncExternalStore. */
export function memoryChanges(): number {
  return changes;
}

/** What was last remembered under key, unless it is older than KEEP_MS. */
export function recall<T>(key: string, now: number = Date.now()): T | undefined {
  const entry = kept.get(key);
  if (!entry) {
    return undefined;
  }
  if (now - entry.at > KEEP_MS) {
    kept.delete(key);
    return undefined;
  }
  kept.delete(key);
  kept.set(key, entry);
  return entry.value as T;
}

/** Remembers value under key, dropping the entry least recently used if there are too many. */
export function remember<T>(key: string, value: T, now: number = Date.now()): void {
  kept.delete(key);
  kept.set(key, { value, at: now });
  if (kept.size > MOST) {
    const oldest = kept.keys().next().value;
    if (oldest !== undefined) {
      kept.delete(oldest);
    }
  }
  changes++;
  for (const watcher of watchers) {
    watcher();
  }
}

/** Forgets everything. For tests. */
export function forgetEverything(): void {
  kept.clear();
}

/**
 * A key for what a screen asked for: its name and the parts of the question,
 * with those left out (undefined) not counted, so that two ways of asking the
 * same thing share an answer.
 */
export function keyFor(screen: string, asked: Record<string, string | number | boolean | undefined>): string {
  const parts = Object.keys(asked)
    .filter((name) => asked[name] !== undefined)
    .sort()
    .map((name) => `${name}=${String(asked[name])}`);
  return `${screen}?${parts.join("&")}`;
}
