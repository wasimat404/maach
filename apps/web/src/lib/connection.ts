import * as React from "react";

// Whether the phone has a connection, as far as the browser can tell.
//
// The browser is sure of one thing only: when it says there is no connection,
// there is none. "Online" means that some network is attached, not that
// anything can be reached through it. So the app speaks up when the browser
// says offline, and treats "online again" as a reason to ask once more for
// whatever failed, not as a promise that it will work.

function subscribe(onChange: () => void): () => void {
  window.addEventListener("online", onChange);
  window.addEventListener("offline", onChange);
  return () => {
    window.removeEventListener("online", onChange);
    window.removeEventListener("offline", onChange);
  };
}

/** False while the browser says there is no connection. True on the server, which cannot know. */
export function useOnline(): boolean {
  return React.useSyncExternalStore(
    subscribe,
    () => navigator.onLine,
    () => true,
  );
}

/**
 * Calls again() when the connection comes back, for as long as waiting is
 * true. It is for a screen that failed to load: the person should not have to
 * find the button and press it once their train is out of the tunnel.
 */
export function useAgainWhenOnline(waiting: boolean, again: () => void): void {
  // The newest again is the one called, without the listener being taken off
  // and put back each time the screen is drawn.
  const latest = React.useRef(again);
  React.useEffect(() => {
    latest.current = again;
  });
  React.useEffect(() => {
    if (!waiting) {
      return;
    }
    const retry = () => latest.current();
    window.addEventListener("online", retry);
    return () => window.removeEventListener("online", retry);
  }, [waiting]);
}
