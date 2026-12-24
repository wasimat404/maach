// The app's words in English, which is also the shape every other language
// must fill: bn and hi are typed against this, so a sentence added here and
// not there does not compile.
import { account } from "./account.ts";
import { chrome } from "./chrome.ts";
import { errors } from "./errors.ts";
import { units } from "./units.ts";

export const en = { account, chrome, errors, units };
