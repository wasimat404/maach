import type { Metadata, Viewport } from "next";
import { DM_Sans, Noto_Sans_Bengali, Noto_Sans_Devanagari } from "next/font/google";
import { headers } from "next/headers";

import { AppKeeper } from "@/components/app-keeper";
import { PressFeedback } from "@/components/press-feedback";
import { PushKeeper } from "@/components/push-keeper";
import { ThemeKeeper } from "@/components/theme-keeper";
import { LanguageProvider } from "@/lib/i18n/provider";
import { requestLanguage, requestMessages } from "@/lib/i18n/server";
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

// The same for Hindi. Only fetched when there is Devanagari on the page.
const devanagari = Noto_Sans_Devanagari({
  subsets: ["devanagari"],
  weight: ["400", "700"],
  variable: "--font-devanagari",
  display: "swap",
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
    <html lang={language} className={`${dmSans.variable} ${bengali.variable} ${devanagari.variable}`} suppressHydrationWarning>
      <body>
        {/* First in the body, so the theme is chosen before anything is painted. */}
        <script nonce={nonce} dangerouslySetInnerHTML={{ __html: THEME_SCRIPT }} />
        <LanguageProvider initial={language}>{children}</LanguageProvider>
        <AppKeeper />
        <PushKeeper />
        <PressFeedback />
        <ThemeKeeper />
      </body>
    </html>
  );
}
