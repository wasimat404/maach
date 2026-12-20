"use client";

import * as React from "react";

/**
 * Draws the water-drop rings where something marked `data-ripple` is pressed.
 *
 * There is one listener for the whole document rather than one per button, so
 * links, cards and buttons all behave the same and none of them needs to be a
 * client component for it. The rings themselves are CSS (`.ripple` in
 * globals.css); this only says where they start and how far they must reach.
 */
function Ripples() {
  React.useEffect(() => {
    const calm = window.matchMedia("(prefers-reduced-motion: reduce)");

    const onPointerDown = (event: PointerEvent) => {
      // Only a finger, pen or the main mouse button counts as a press.
      if (calm.matches || event.button !== 0 || !(event.target instanceof Element)) {
        return;
      }
      const host = event.target.closest<HTMLElement>("[data-ripple]");
      if (!host || host.matches(":disabled, [aria-disabled='true']")) {
        return;
      }

      const box = host.getBoundingClientRect();
      const x = event.clientX - box.left;
      const y = event.clientY - box.top;
      // The rings stop at the corner furthest from the press.
      const reach = Math.hypot(Math.max(x, box.width - x), Math.max(y, box.height - y));

      const layer = document.createElement("span");
      layer.className = "ripple";
      layer.setAttribute("aria-hidden", "true");
      for (let ring = 0; ring < 2; ring++) {
        const wave = document.createElement("i");
        wave.style.left = `${x}px`;
        wave.style.top = `${y}px`;
        wave.style.width = wave.style.height = `${reach * 2}px`;
        layer.append(wave);
      }
      // The second ring starts later and runs longer, so its end is the end.
      layer.lastElementChild?.addEventListener("animationend", () => layer.remove(), { once: true });
      host.append(layer);
    };

    document.addEventListener("pointerdown", onPointerDown, { passive: true });
    return () => document.removeEventListener("pointerdown", onPointerDown);
  }, []);

  return null;
}

export { Ripples };
