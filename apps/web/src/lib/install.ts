// Putting MAACH on the phone's home screen.
//
// A browser that is willing to install the app says so with an event, once,
// soon after the page loads, and the only way to show its install sheet later
// is to have kept that event. This keeps it, and tells whoever is listening
// whether there is an offer to act on. Safari on an iPhone never sends the
// event (it installs from its Share menu), so there the offer is simply absent.

/** The event Chrome and its relatives send; TypeScript's DOM library does not describe it. */
interface InstallOffer extends Event {
  prompt(): Promise<void>;
  userChoice: Promise<{ outcome: "accepted" | "dismissed" }>;
}

let offer: InstallOffer | null = null;
let started = false;
const listeners = new Set<() => void>();

function changed() {
  for (const listener of listeners) {
    listener();
  }
}

/** Starts keeping the browser's offer. Called once, as the app starts. */
export function watchForInstallOffer(): void {
  if (started || typeof window === "undefined") {
    return;
  }
  started = true;
  window.addEventListener("beforeinstallprompt", (event) => {
    // Without this Chrome shows a banner of its own, at a moment of its choosing.
    event.preventDefault();
    offer = event as InstallOffer;
    changed();
  });
  window.addEventListener("appinstalled", () => {
    offer = null;
    changed();
  });
}

export function subscribeToInstallOffer(listener: () => void): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

/** Whether the browser has offered to install the app and has not been taken up on it. */
export function canInstall(): boolean {
  return offer !== null;
}

/** The server never has an offer. */
export function cannotInstall(): boolean {
  return false;
}

/**
 * Shows the browser's install sheet. Must be called from a press. An offer is
 * good for one showing, whatever the person chooses.
 */
export async function install(): Promise<"accepted" | "dismissed"> {
  const current = offer;
  if (!current) {
    return "dismissed";
  }
  offer = null;
  changed();
  await current.prompt();
  return (await current.userChoice).outcome;
}
