// Turning what someone said into what they would have typed.
//
// Nobody types "show me some rohu fish please" into a search box, but that is
// how people speak to one. The catalogue search matches the words it is given
// against fish names, so the words around the fish's name have to come off
// first: "rohu fish" finds surmai and topse as well as rohu, and "show me
// ilish" finds nothing at all.

// Words that carry a request and name no fish, in the three languages the app
// is spoken to in. "Fresh" is here because every fish on MAACH is.
const CARRIERS = new Set([
  // English
  "a", "an", "any", "are", "can", "do", "find", "for", "fresh", "get", "give", "have", "i", "is", "like", "look",
  "looking", "me", "need", "of", "please", "search", "show", "some", "the", "there", "to", "today", "us", "want",
  "we", "would", "you",
  // What a fish is called when it is not named: fish, and mach in its spellings.
  "fish", "fishes", "mach", "maach", "machh", "maachh", "machher", "macher", "machli", "machhli", "machchli",
  // Bengali
  "মাছ", "মাছের", "আমাকে", "আমার", "আমি", "দাও", "দিন", "দেখাও", "দেখান", "চাই", "লাগবে", "আছে", "কি", "একটু", "টাটকা",
  // Hindi
  "मछली", "मछलियां", "मुझे", "मेरे", "मैं", "दो", "दीजिए", "दिखाओ", "दिखाइए", "चाहिए", "है", "क्या", "थोड़ी", "ताज़ा", "ताजा",
]);

// What recognisers put at the end of a sentence, and around words.
const PUNCTUATION = /[.,!?;:"'“”‘’।॥()]/g;

/**
 * The search a spoken sentence asks for: its words, lower-cased, without the
 * ones that only carry the request. If nothing would be left (someone said
 * just "fish"), the sentence is returned as it was said, since a search for
 * what they said is better than a search for nothing.
 */
export function spokenQuery(transcript: string): string {
  const words = transcript.toLowerCase().replace(PUNCTUATION, " ").split(/\s+/).filter(Boolean);
  const kept = words.filter((word) => !CARRIERS.has(word));
  return (kept.length > 0 ? kept : words).join(" ");
}
