import type { Messages } from "../index.ts";
import { account } from "./account.ts";
import { chrome } from "./chrome.ts";
import { errors } from "./errors.ts";
import { units } from "./units.ts";

export const bn: Messages = { account, chrome, errors, units };
