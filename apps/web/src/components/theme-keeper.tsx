"use client";

import * as React from "react";

import { subscribeToTheme } from "@/lib/theme";

/**
 * Keeps the theme right for as long as the app is open: a "system" choice
 * follows the device when it switches at dusk, and a choice made in another
 * tab is taken up here. The first paint does not wait for this; an inline
 * script has already set the theme by then.
 */
function ThemeKeeper() {
  React.useEffect(() => subscribeToTheme(() => undefined), []);
  return null;
}

export { ThemeKeeper };
