import { cookies, headers } from "next/headers";

import { MESSAGES, type Messages } from "@/messages";

import { isLanguage, LANGUAGE_COOKIE, preferredLanguage, type Language } from "./languages";

/**
 * The language to render this request in: the one the person chose, or, for
 * someone who has not chosen, the first of ours their browser asks for.
 */
export async function requestLanguage(): Promise<Language> {
  const chosen = (await cookies()).get(LANGUAGE_COOKIE)?.value;
  if (isLanguage(chosen)) {
    return chosen;
  }
  return preferredLanguage((await headers()).get("accept-language"));
}

/** The words for this request, for the server-rendered parts of a page such as its title. */
export async function requestMessages(): Promise<Messages> {
  return MESSAGES[await requestLanguage()];
}
