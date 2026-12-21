import type { Metadata, Viewport } from "next";
import { DM_Sans, Noto_Sans_Bengali } from "next/font/google";
import { headers } from "next/headers";

import { PressFeedback } from "@/components/press-feedback";
import { PushKeeper } from "@/components/push-keeper";
import { ThemeKeeper } from "@/components/theme-keeper";
import { THEME_SCRIPT } from "@/lib/theme";

import "./globals.css";

// The typeface of the approved designs. The extended Latin subset is the one
// that carries the rupee sign.
const dmSans = DM_Sans({
  subsets: ["latin", "latin-ext"],
  variable: "--font-dm-sans",
  display: "swap",
});

// DM Sans has no Bengali glyphs, and fish names are shown in Bengali everywhere.
// Without a font of our own, a device with no Bengali system font shows empty
// boxes. The browser only downloads this when Bengali text is on the page.
const bengali = Noto_Sans_Bengali({
  subsets: ["bengali"],
  weight: ["400", "700"],
  variable: "--font-bengali",
  display: "swap",
});

export const metadata: Metadata = {
  title: { default: "MAACH", template: "%s · MAACH" },
  description: "Fresh fish from fish shops near you, ordered by weight and cut.",
};

export const viewport: Viewport = {
  width: "device-width",
  initialScale: 1,
  themeColor: "#145DEB",
};

export default async function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  // The page's policy lets a script run only if it carries this request's
  // nonce (see src/middleware.ts). Reading it here is also what makes every
  // page be rendered per request, which a nonce needs: a page built once
  // would carry one nonce for ever.
  const nonce = (await headers()).get("x-nonce") ?? undefined;
  return (
    // The script below sets data-theme on <html> before React is on the page,
    // which is exactly the difference React is told not to mind here.
    <html lang="en" className={`${dmSans.variable} ${bengali.variable}`} suppressHydrationWarning>
      <body>
        {/* First in the body, so the theme is chosen before anything is painted. */}
        <script nonce={nonce} dangerouslySetInnerHTML={{ __html: THEME_SCRIPT }} />
        {children}
        <PushKeeper />
        <PressFeedback />
        <ThemeKeeper />
      </body>
    </html>
  );
}
