// Every sentence the customer's side of MAACH shows, in each of its languages.
//
// One file per part of the app, the same file name in each language's folder.
// A value is a string, or a function where the sentence has something to fit
// in or a number to agree with: languages order their words differently, so
// the whole sentence is the unit, never its pieces.
import type { Language } from "../lib/i18n/languages.ts";
import { bn } from "./bn/index.ts";
import { en } from "./en/index.ts";
import { hi } from "./hi/index.ts";

export type Messages = typeof en;

export const MESSAGES: Record<Language, Messages> = { en, bn, hi };
