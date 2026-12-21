// The look the customer chose for the app: light, dark, or whatever their
// device is set to. Kept in this browser; there is nothing to sync, a phone and
// a laptop may well want different answers.
//
// The choice becomes `data-theme="light" | "dark"` on <html>, which is what the
// design tokens' dark values hang off (packages/design-tokens/theme.css).
// "system" is resolved here, to one of the two, and resolved again whenever the
// device changes its mind.

type Theme = "system" | "light" | "dark";

const STORAGE_KEY = "maach.theme";
const DARK_QUERY = "(prefers-color-scheme: dark)";

/**
 * Sets the theme before the first paint, so a dark-theme customer never sees a
 * white flash. It runs as an inline script ahead of the page (see
 * app/layout.tsx), so it is plain text and repeats, in miniature, what
 * `apply` does below. The two must agree on the key and the attribute.
 */
const THEME_SCRIPT = `(function(){try{var t=localStorage.getItem(${JSON.stringify(STORAGE_KEY)});var d=t==="dark"||(t!=="light"&&matchMedia(${JSON.stringify(DARK_QUERY)}).matches);document.documentElement.dataset.theme=d?"dark":"light"}catch(e){}})()`;

const listeners = new Set<() => void>();

function stored(): Theme {
  try {
    const value = window.localStorage.getItem(STORAGE_KEY);
    return value === "light" || value === "dark" ? value : "system";
  } catch {
    // Storage can be switched off; the device's own setting is the fallback.
    return "system";
  }
}

function apply(theme: Theme): void {
  const dark = theme === "dark" || (theme === "system" && window.matchMedia(DARK_QUERY).matches);
  document.documentElement.dataset.theme = dark ? "dark" : "light";
}

function getTheme(): Theme {
  return stored();
}

/** Before the browser has been asked, the answer is "whatever the device says". */
function getServerTheme(): Theme {
  return "system";
}

function setTheme(theme: Theme): void {
  try {
    if (theme === "system") {
      window.localStorage.removeItem(STORAGE_KEY);
    } else {
      window.localStorage.setItem(STORAGE_KEY, theme);
    }
  } catch {
    // Not remembered, but still applied for this visit.
  }
  apply(theme);
  listeners.forEach((listener) => listener());
}

/**
 * Calls listener when the choice changes, here or in another tab, and keeps a
 * "system" choice following the device while anything is listening.
 */
function subscribeToTheme(listener: () => void): () => void {
  listeners.add(listener);
  const device = window.matchMedia(DARK_QUERY);
  const follow = () => apply(stored());
  const onStorage = (event: StorageEvent) => {
    if (event.key === STORAGE_KEY) {
      follow();
      listener();
    }
  };
  device.addEventListener("change", follow);
  window.addEventListener("storage", onStorage);
  return () => {
    listeners.delete(listener);
    device.removeEventListener("change", follow);
    window.removeEventListener("storage", onStorage);
  };
}

export { getServerTheme, getTheme, setTheme, subscribeToTheme, THEME_SCRIPT };
export type { Theme };
