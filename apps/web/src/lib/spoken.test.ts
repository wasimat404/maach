import assert from "node:assert/strict";
import { test } from "node:test";

import { spokenQuery } from "./spoken.ts";

test("a fish named on its own is searched as said", () => {
  assert.equal(spokenQuery("Ilish"), "ilish");
  assert.equal(spokenQuery("tiger prawn"), "tiger prawn");
  assert.equal(spokenQuery("গলদা চিংড়ি"), "গলদা চিংড়ি");
});

test("the words around the name come off", () => {
  assert.equal(spokenQuery("Show me some rohu fish, please."), "rohu");
  assert.equal(spokenQuery("I want to get fresh pomfret today"), "pomfret");
  assert.equal(spokenQuery("do you have any golda chingri?"), "golda chingri");
  assert.equal(spokenQuery("search for Bhetki"), "bhetki");
});

test("fish is dropped however it is said", () => {
  assert.equal(spokenQuery("rui maach"), "rui");
  assert.equal(spokenQuery("katla machh"), "katla");
  assert.equal(spokenQuery("ইলিশ মাছ"), "ইলিশ");
  assert.equal(spokenQuery("रोहू मछली"), "रोहू");
});

test("Bengali and Hindi requests", () => {
  assert.equal(spokenQuery("আমাকে ইলিশ মাছ দেখাও।"), "ইলিশ");
  assert.equal(spokenQuery("টাটকা পাবদা চাই"), "পাবদা");
  assert.equal(spokenQuery("मुझे ताज़ा रोहू मछली चाहिए।"), "रोहू");
  assert.equal(spokenQuery("क्या हिल्सा है?"), "हिल्सा");
});

test("a sentence with no fish in it is searched as it was said", () => {
  assert.equal(spokenQuery("fish"), "fish");
  assert.equal(spokenQuery("Show me the fish!"), "show me the fish");
  assert.equal(spokenQuery("মাছ"), "মাছ");
});

test("silence is nothing", () => {
  assert.equal(spokenQuery(""), "");
  assert.equal(spokenQuery("  ...  "), "");
});

test("a name is not cut where it contains a carrier word's letters", () => {
  // "a", "an", "i" and "me" are words to drop, not letters to strip.
  assert.equal(spokenQuery("aar"), "aar");
  assert.equal(spokenQuery("amudi"), "amudi");
  assert.equal(spokenQuery("mourala"), "mourala");
});
