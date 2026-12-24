// The languages the customer's side of MAACH is written in.
//
// The choice is kept in a cookie and not in localStorage, as the theme is,
// because the server has to know it: a page that arrived in English and
// turned Bengali a moment later would flash the wrong words on every load.

export const LANGUAGES = [
  // Each is named in itself, so that someone who cannot read the language the
  // app is showing can still find their own.
  { code: "en", name: "English", locale: "en-IN", speech: "en-IN" },
  { code: "bn", name: "বাংলা", locale: "bn-IN", speech: "bn-IN" },
  { code: "hi", name: "हिन्दी", locale: "hi-IN", speech: "hi-IN" },
] as const;

export type Language = (typeof LANGUAGES)[number]["code"];

export const DEFAULT_LANGUAGE: Language = "en";

export const LANGUAGE_COOKIE = "maach.lang";

/** A year: the choice is made once and should not have to be made again. */
export const LANGUAGE_COOKIE_MAX_AGE = 365 * 24 * 60 * 60;

export function isLanguage(value: string | null | undefined): value is Language {
  return LANGUAGES.some((language) => language.code === value);
}

/**
 * The language for someone who has not chosen one, from the Accept-Language
 * header their browser sends: the first of ours among the languages it lists,
 * in the order it lists them, and English if none is.
 *
 * The header's quality values are not read. Browsers send languages in order
 * of preference already, and a phone set to Bengali sends "bn-IN,bn;q=0.9,
 * en;q=0.8", which the order alone gets right.
 */
export function preferredLanguage(acceptLanguage: string | null | undefined): Language {
  for (const part of (acceptLanguage ?? "").split(",")) {
    const primary = part.trim().split(";")[0]?.split("-")[0]?.toLowerCase();
    if (isLanguage(primary)) {
      return primary;
    }
  }
  return DEFAULT_LANGUAGE;
}

/** What `<html lang>`, date formatting and speech recognition are told for a language. */
export function describe(language: Language): (typeof LANGUAGES)[number] {
  return LANGUAGES.find((entry) => entry.code === language) ?? LANGUAGES[0];
}
