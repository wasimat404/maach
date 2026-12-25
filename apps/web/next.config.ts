import path from "node:path";
import type { NextConfig } from "next";

// Headers every response carries. The Content-Security-Policy is not among
// them: it names a nonce that is new on every request, so src/middleware.ts
// writes it.
const securityHeaders = [
  // A browser takes each file for the type we say it is.
  { key: "X-Content-Type-Options", value: "nosniff" },
  // No other site may show this one inside a frame, where a visitor could be
  // led to press "Place order" or "Cancel" under something else's picture.
  // The policy's frame-ancestors says the same to browsers that read it.
  { key: "X-Frame-Options", value: "DENY" },
  // Another site learns that a visitor came from here, not which page or order.
  { key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
  // What the app uses of the device: where it is, for finding shops, and the
  // microphone, for searching by voice. Nothing embedded in a page may use
  // either, and nothing at all may use the rest.
  {
    key: "Permissions-Policy",
    value: "geolocation=(self), microphone=(self), camera=(), payment=(), usb=(), bluetooth=(), browsing-topics=()",
  },
  // Browsers only honour this over https, so it is harmless in development.
  { key: "Strict-Transport-Security", value: "max-age=63072000; includeSubDomains" },
];

const nextConfig: NextConfig = {
  // The container image (apps/web/Dockerfile) asks for a build that carries
  // its own server and only the modules that server uses. Everywhere else the
  // app is built and started the ordinary way, with `next start`.
  ...(process.env.NEXT_OUTPUT === "standalone"
    ? { output: "standalone" as const, outputFileTracingRoot: path.join(__dirname, "../..") }
    : {}),
  reactStrictMode: true,
  poweredByHeader: false,
  // The API client ships as TypeScript source inside the workspace.
  transpilePackages: ["@maach/api-client"],
  // Pictures go out as AVIF where the browser takes it and WebP where not,
  // each a good deal smaller than the JPEG it was made from, and at widths
  // that stop at what a phone can show: a picture is never wider than the
  // 448-pixel column, so nothing beyond three times that is ever asked for.
  images: {
    formats: ["image/avif", "image/webp"],
    deviceSizes: [360, 414, 640, 828, 1080, 1344],
    imageSizes: [64, 96, 128, 192, 256],
    // A picture is the same for a month at least; it is rebuilt with the app.
    minimumCacheTTL: 2_592_000,
  },
  async headers() {
    return [{ source: "/:path*", headers: securityHeaders }];
  },
};

export default nextConfig;
