// Where the stack under test is. The defaults are the local stack `make dev`
// brings up; CI and anyone running against other ports set the variables.

const from = (name: string, fallback: string) => (process.env[name] || fallback).replace(/\/+$/, "");

/** The web app. */
export const WEB = from("E2E_WEB_URL", "http://localhost:3000");
/** The API, at the address the web app was built to call. */
export const API = from("E2E_API_URL", "http://localhost:8080");
/** The mail catcher's HTTP API (Mailpit), where sign-in codes arrive. */
export const MAIL = from("E2E_MAIL_URL", "http://localhost:8025");
/** The database the API uses. Fixtures and clean-up write to it directly. */
export const DATABASE_URL = process.env.E2E_DATABASE_URL || "postgres://maach:maach@localhost:5432/maach?sslmode=disable";
/** The API's Redis. Only the counters that ration sign-in codes are touched. */
export const REDIS_URL = process.env.E2E_REDIS_URL || "redis://localhost:6379/0";
/** Where the browser uploads photographs and documents, and where they are removed from afterwards. */
export const S3 = from("E2E_S3_URL", "http://localhost:4566");
// The buckets go by the names the API itself is given.
export const MEDIA_BUCKET = process.env.S3_MEDIA_BUCKET || "maach-media-dev";
export const KYC_BUCKET = process.env.S3_KYC_BUCKET || "maach-kyc-dev";

/** The accounts `make seed` creates. */
export const ADMIN_PHONE = process.env.E2E_ADMIN_PHONE || "+919000000001";
export const OWNER_PHONE = process.env.E2E_OWNER_PHONE || "+919000000002";

/** Places a browser can be told it is in. */
export const GARIAHAT = { latitude: 22.5177, longitude: 88.3653 };
export const SALT_LAKE = { latitude: 22.588, longitude: 88.408 };
export const DELHI = { latitude: 28.6139, longitude: 77.209 };
/** The same Gariahat point as the API takes it. */
export const AT_GARIAHAT = "lat=22.5177&lng=88.3653";

/** A phone, as every walkthrough was written for. */
export const PHONE = { viewport: { width: 390, height: 844 }, deviceScaleFactor: 2 };
