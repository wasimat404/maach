import { NextResponse, type NextRequest } from "next/server";

import { contentPolicy } from "@/lib/content-policy";
import { documentsOrigin, mediaOrigin } from "@/lib/media";

// Where the API is, as lib/api works it out. It is fixed when the app is built.
const API_ORIGIN = new URL(process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8080").origin;
// Where review photographs live. Also fixed at build time.
const MEDIA_ORIGIN = mediaOrigin();
const DOCUMENTS_ORIGIN = documentsOrigin();

/**
 * Gives every page a Content-Security-Policy with a nonce of its own.
 *
 * The policy is set on the request as well as the response: that is where
 * Next reads the nonce from to put it on the scripts it writes into the page.
 * The root layout reads x-nonce for the one script we write ourselves.
 */
export function middleware(request: NextRequest) {
  const bytes = crypto.getRandomValues(new Uint8Array(16));
  const nonce = btoa(String.fromCharCode(...bytes));
  const policy = contentPolicy(nonce, API_ORIGIN, MEDIA_ORIGIN, DOCUMENTS_ORIGIN, process.env.NODE_ENV !== "production");

  const headers = new Headers(request.headers);
  headers.set("x-nonce", nonce);
  headers.set("Content-Security-Policy", policy);

  const response = NextResponse.next({ request: { headers } });
  response.headers.set("Content-Security-Policy", policy);
  return response;
}

export const config = {
  matcher: [
    {
      // Pages only. Built assets, images and the service worker are files:
      // they run nothing a policy would govern, and are served from a cache.
      source: "/((?!_next/static|_next/image|favicon.ico|sw.js).*)",
      // A prefetch asks for data to show later, not for a page to run now.
      missing: [
        { type: "header", key: "next-router-prefetch" },
        { type: "header", key: "purpose", value: "prefetch" },
      ],
    },
  ],
};
