import assert from "node:assert/strict";
import { test } from "node:test";

import { describe, isLanguage, preferredLanguage } from "./languages.ts";

test("only our three languages are languages", () => {
  assert.ok(isLanguage("en") && isLanguage("bn") && isLanguage("hi"));
  for (const other of ["ta", "EN", "en-IN", "", null, undefined, "constructor"]) {
    assert.equal(isLanguage(other), false, String(other));
  }
});

test("a browser's first language of ours is the one offered", () => {
  assert.equal(preferredLanguage("bn-IN,bn;q=0.9,en;q=0.8"), "bn");
  assert.equal(preferredLanguage("hi-IN,hi;q=0.9,en-US;q=0.8,en;q=0.7"), "hi");
  assert.equal(preferredLanguage("en-GB,en;q=0.9,bn;q=0.8"), "en");
  // Tamil first, Hindi second: Hindi is the first we can speak.
  assert.equal(preferredLanguage("ta-IN,ta;q=0.9,hi;q=0.8,en;q=0.7"), "hi");
  assert.equal(preferredLanguage("BN"), "bn");
});

test("no header, or none of ours in it, is English", () => {
  for (const header of [undefined, null, "", "fr-FR,fr;q=0.9", "*", ";;,,", "x".repeat(5000)]) {
    assert.equal(preferredLanguage(header), "en");
  }
});

test("each language says how dates and speech are to be done for it", () => {
  assert.deepEqual(describe("bn"), { code: "bn", name: "বাংলা", locale: "bn-IN", speech: "bn-IN" });
  assert.equal(describe("hi").speech, "hi-IN");
});
