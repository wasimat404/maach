"use client";

import * as React from "react";

import { MESSAGES, type Messages } from "@/messages";

import { createFormat, type Format } from "./format";
import { describe, LANGUAGE_COOKIE, LANGUAGE_COOKIE_MAX_AGE, type Language } from "./languages";

interface Chosen {
  language: Language;
  choose: (language: Language) => void;
  messages: Messages;
  format: Format;
}

const LanguageContext = React.createContext<Chosen | null>(null);

/**
 * Holds the language the customer's screens are written in. The server reads
 * it from the cookie and renders in it, and passes it here as `initial`, so
 * the first paint is already in the right language.
 */
function LanguageProvider({ initial, children }: { initial: Language; children: React.ReactNode }) {
  const [language, setLanguage] = React.useState(initial);

  const choose = React.useCallback((next: Language) => {
    // The cookie is what the server reads on the next page load. Lax, because
    // it must come along when the app is opened from a link elsewhere.
    const secure = window.location.protocol === "https:" ? "; Secure" : "";
    document.cookie = `${LANGUAGE_COOKIE}=${next}; Path=/; Max-Age=${LANGUAGE_COOKIE_MAX_AGE}; SameSite=Lax${secure}`;
    // Screen readers pick their voice, and browsers their hyphenation, from this.
    document.documentElement.lang = next;
    setLanguage(next);
  }, []);

  const chosen = React.useMemo<Chosen>(
    () => ({ language, choose, messages: MESSAGES[language], format: createFormat(language, MESSAGES[language].units) }),
    [language, choose],
  );
  return <LanguageContext.Provider value={chosen}>{children}</LanguageContext.Provider>;
}

function useChosen(): Chosen {
  const chosen = React.useContext(LanguageContext);
  if (!chosen) {
    throw new Error("useT, useFormat and useLanguage need a LanguageProvider above them");
  }
  return chosen;
}

/** The words of the app in the customer's language: `const t = useT(); t.cart.title`. */
function useT(): Messages {
  return useChosen().messages;
}

/** Weights, distances and times written the way the customer's language writes them. */
function useFormat(): Format {
  return useChosen().format;
}

/** The language in use, how to change it, and what to tell the browser's speech recognition. */
function useLanguage(): { language: Language; choose: (language: Language) => void; speech: string } {
  const { language, choose } = useChosen();
  return { language, choose, speech: describe(language).speech };
}

interface Named {
  en: string;
  bn?: string;
  hi?: string;
}

/**
 * How a fish or a cut is named for this customer: in their language where the
 * catalogue has it, in English where it does not, and with a second name
 * beside it for the many who know a fish by another: Bengali under English
 * names, English under Bengali and Hindi ones.
 */
function useNames(): (names: Named) => { name: string; other: { name: string; lang: Language } | null } {
  const { language } = useChosen();
  return React.useCallback(
    (names: Named) => {
      const name = names[language] ?? names.en;
      const lang: Language = language === "en" ? "bn" : "en";
      const second = names[lang];
      return { name, other: second && second !== name ? { name: second, lang } : null };
    },
    [language],
  );
}

export { LanguageProvider, useFormat, useLanguage, useNames, useT };
