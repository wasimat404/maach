import assert from "node:assert/strict";
import { test } from "node:test";

import { MESSAGES } from "./index.ts";

// A leaf may be null: a sentence the dictionary deliberately does not have,
// such as the body of a notice that is somebody's own words.
type Tree = { [key: string]: Tree | string | null | ((...args: never[]) => string) };

/** Every string in a dictionary, by its path: "account.rows.orders.title". */
function strings(tree: Tree, path = ""): Map<string, string> {
  const found = new Map<string, string>();
  for (const [key, value] of Object.entries(tree)) {
    const at = path ? `${path}.${key}` : key;
    if (typeof value === "string") {
      found.set(at, value);
    } else if (typeof value === "object" && value !== null) {
      for (const [inner, text] of strings(value, at)) {
        found.set(inner, text);
      }
    }
  }
  return found;
}

// The compiler already insists that Bengali and Hindi have every key English
// has. What it cannot see is a sentence that was copied over and never
// translated, or one that was translated into the wrong script.
const english = strings(MESSAGES.en as unknown as Tree);

// The two scripts, by their Unicode blocks. Devanagari is taken without the
// danda and double danda (U+0964, U+0965): those live in its block but end a
// Bengali sentence as well.
const BENGALI = /[\u0980-\u09FF]/;
const DEVANAGARI = /[\u0900-\u0963\u0966-\u097F]/;

// Sentences that are the same in every language: none yet.
const SAME_EVERYWHERE = new Set<string>([]);

for (const [language, own, other] of [
  ["bn", BENGALI, DEVANAGARI],
  ["hi", DEVANAGARI, BENGALI],
] as const) {
  test(`every ${language} sentence is written in its own script`, () => {
    const translated = strings(MESSAGES[language] as unknown as Tree);
    assert.deepEqual([...translated.keys()].sort(), [...english.keys()].sort());
    for (const [path, text] of translated) {
      if (SAME_EVERYWHERE.has(path)) {
        continue;
      }
      assert.notEqual(text, english.get(path), `${language} ${path} is still the English sentence`);
      assert.match(text, own, `${language} ${path} has no ${language} letters in it: ${text}`);
    }
  });

  test(`no ${language} sentence strays into the other script`, () => {
    for (const [path, text] of strings(MESSAGES[language] as unknown as Tree)) {
      assert.doesNotMatch(text, other, `${language} ${path}: ${text}`);
    }
  });
}

test("no English sentence has Bengali or Hindi letters in it", () => {
  for (const [path, text] of english) {
    assert.doesNotMatch(text, BENGALI, `en ${path}: ${text}`);
    assert.doesNotMatch(text, DEVANAGARI, `en ${path}: ${text}`);
  }
});
