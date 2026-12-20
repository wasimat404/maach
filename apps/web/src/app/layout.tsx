import type { Metadata, Viewport } from "next";
import { Inter, Noto_Sans_Bengali } from "next/font/google";

import { PressFeedback } from "@/components/press-feedback";
import { PushKeeper } from "@/components/push-keeper";

import "./globals.css";

const inter = Inter({
  subsets: ["latin"],
  variable: "--font-inter",
  display: "swap",
});

// Inter has no Bengali glyphs, and fish names are shown in Bengali everywhere.
// Without a font of our own, a device with no Bengali system font shows empty
// boxes. The browser only downloads this when Bengali text is on the page.
const bengali = Noto_Sans_Bengali({
  subsets: ["bengali"],
  weight: ["400", "600"],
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

export default function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  return (
    <html lang="en" className={`${inter.variable} ${bengali.variable}`}>
      <body>
        {children}
        <PushKeeper />
        <PressFeedback />
      </body>
    </html>
  );
}
