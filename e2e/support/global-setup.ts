import { closeDatabase } from "./db";
import { rememberShops } from "./demo";
import { API, MAIL, WEB } from "./env";

/** Fails with a sentence a person can act on when part of the stack is not there. */
async function reachable(what: string, url: string, hint: string): Promise<void> {
  try {
    const res = await fetch(url);
    if (res.ok) return;
    throw new Error(`answered ${res.status}`);
  } catch (err) {
    throw new Error(`${what} is not reachable at ${url} (${(err as Error).message}). ${hint}`);
  }
}

export default async function globalSetup(): Promise<void> {
  await reachable("The API", `${API}/readyz`, "Start it with `make dev`, or set E2E_API_URL.");
  await reachable("The web app", `${WEB}/manifest.webmanifest`, "Start it with `make web`, or set E2E_WEB_URL.");
  await reachable("The mail catcher", `${MAIL}/api/v1/info`, "`make up` starts it, or set E2E_MAIL_URL.");
  try {
    await rememberShops();
  } finally {
    await closeDatabase();
  }
}
