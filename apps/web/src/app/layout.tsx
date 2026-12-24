import type { Metadata, Viewport } from "next";
import localFont from "next/font/local";
import { headers } from "next/headers";

import { AppKeeper } from "@/components/app-keeper";
import { ConnectionNotice } from "@/components/connection-notice";
import { PressFeedback } from "@/components/press-feedback";
import { PushKeeper } from "@/components/push-keeper";
import { ThemeKeeper } from "@/components/theme-keeper";
import { LanguageProvider } from "@/lib/i18n/provider";
import { requestLanguage, requestMessages } from "@/lib/i18n/server";
import { THEME_SCRIPT } from "@/lib/theme";

import "./globals.css";

// The typefaces are files in this repository (src/fonts, with their licences),
// not fetched from Google when the app is built. A build that depends on
// another company's server answering fails when it does not, and one did.
//
// Each file covers one set of characters, and says which (`unicode-range`),
// so a browser downloads a file only when the page has a character from it.
// The ranges are the ones the fonts are published with.

// The typeface of the approved designs.
const dmSans = localFont({
  src: "../fonts/dm-sans-latin-wght-normal.woff2",
  weight: "100 1000",
  variable: "--font-dm-sans",
  display: "swap",
  declarations: [
    {
      prop: "unicode-range",
      value:
        "U+0000-00FF,U+0131,U+0152-0153,U+02BB-02BC,U+02C6,U+02DA,U+02DC,U+0304,U+0308,U+0329,U+2000-206F,U+20AC,U+2122,U+2191,U+2193,U+2212,U+2215,U+FEFF,U+FFFD",
    },
  ],
});

// Its extended Latin half, which is the one that carries the rupee sign.
const dmSansExtended = localFont({
  src: "../fonts/dm-sans-latin-ext-wght-normal.woff2",
  weight: "100 1000",
  variable: "--font-dm-sans-ext",
  display: "swap",
  declarations: [
    {
      prop: "unicode-range",
      value:
        "U+0100-02BA,U+02BD-02C5,U+02C7-02CC,U+02CE-02D7,U+02DD-02FF,U+0304,U+0308,U+0329,U+1D00-1DBF,U+1E00-1E9F,U+1EF2-1EFF,U+2020,U+20A0-20AB,U+20AD-20C0,U+2113,U+2C60-2C7F,U+A720-A7FF",
    },
  ],
});

// (The rupee sign is in the Bengali and Devanagari files too. It is left out
// of their ranges here, so that a price is always drawn in DM Sans.)

// DM Sans has no Bengali glyphs, and fish names are shown in Bengali everywhere.
// Without a font of our own, a device with no Bengali system font shows empty
// boxes. Not preloaded: it is wanted only where there is Bengali on the page.
const bengali = localFont({
  src: "../fonts/noto-sans-bengali-bengali-wght-normal.woff2",
  weight: "100 900",
  variable: "--font-bengali",
  display: "swap",
  preload: false,
  declarations: [
    {
      prop: "unicode-range",
      value: "U+0951-0952,U+0964-0965,U+0980-09FE,U+1CD0,U+1CD2,U+1CD5-1CD6,U+1CD8,U+1CE1,U+1CEA,U+1CED,U+1CF2,U+1CF5-1CF7,U+200C-200D,U+25CC,U+A8F1",
    },
  ],
});

// The same for Hindi. The two share the sentence-ending danda (U+0964), and
// whichever comes first in the font list draws it; globals.css puts this one
// first on a Hindi page so that a Hindi page does not fetch the Bengali font
// for a full stop.
const devanagari = localFont({
  src: "../fonts/noto-sans-devanagari-devanagari-wght-normal.woff2",
  weight: "100 900",
  variable: "--font-devanagari",
  display: "swap",
  preload: false,
  declarations: [
    {
      prop: "unicode-range",
      value: "U+0900-097F,U+1CD0-1CF4,U+1CF7-1CF9,U+200C-200D,U+20A8,U+20F0,U+25CC,U+A830-A839,U+A8E0-A8FF,U+11B00-11B0A",
    },
  ],
});

export async function generateMetadata(): Promise<Metadata> {
  return {
    title: { default: "MAACH", template: "%s · MAACH" },
    description: (await requestMessages()).pages.description,
    // For a phone's home screen. app/manifest.ts is linked by Next itself.
    icons: { icon: "/icons/icon-192.png", apple: "/icons/apple-touch-icon.png" },
    appleWebApp: { capable: true, title: "MAACH", statusBarStyle: "default" },
  };
}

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
  // The language the person chose, or their browser's on a first visit. The
  // server renders in it, so the page does not arrive in one language and
  // change to another.
  const language = await requestLanguage();
  return (
    // The script below sets data-theme on <html> before React is on the page,
    // which is exactly the difference React is told not to mind here.
    <html lang={language} className={`${dmSans.variable} ${dmSansExtended.variable} ${bengali.variable} ${devanagari.variable}`} suppressHydrationWarning>
      <body>
        {/* First in the body, so the theme is chosen before anything is painted. */}
        <script nonce={nonce} dangerouslySetInnerHTML={{ __html: THEME_SCRIPT }} />
        <LanguageProvider initial={language}>
          {children}
          <ConnectionNotice />
        </LanguageProvider>
        <AppKeeper />
        <PushKeeper />
        <PressFeedback />
        <ThemeKeeper />
      </body>
    </html>
  );
}
