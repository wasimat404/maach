import type { MetadataRoute } from "next";

/**
 * What a phone needs to put MAACH on its home screen and open it like an app:
 * a name, the icons, and where to start. The words are English: this file is
 * served to everyone alike, before the app knows who is asking.
 */
export default function manifest(): MetadataRoute.Manifest {
  return {
    name: "MAACH: fresh fish from shops near you",
    short_name: "MAACH",
    description: "Fresh fish from fish shops near you, ordered by weight and cut.",
    start_url: "/",
    scope: "/",
    display: "standalone",
    orientation: "portrait",
    // The blue of the home screen's header, and the page's own ground.
    theme_color: "#145DEB",
    background_color: "#F2F6FF",
    lang: "en-IN",
    categories: ["food", "shopping"],
    icons: [
      { src: "/icons/icon-192.png", sizes: "192x192", type: "image/png", purpose: "any" },
      { src: "/icons/icon-512.png", sizes: "512x512", type: "image/png", purpose: "any" },
      { src: "/icons/icon-maskable-512.png", sizes: "512x512", type: "image/png", purpose: "maskable" },
    ],
    // Held down on the icon, these go straight to a place worth going.
    shortcuts: [
      { name: "Explore fish", url: "/explore", icons: [{ src: "/icons/icon-192.png", sizes: "192x192" }] },
      { name: "My orders", url: "/orders", icons: [{ src: "/icons/icon-192.png", sizes: "192x192" }] },
    ],
  };
}
