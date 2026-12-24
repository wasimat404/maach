import type { Schemas } from "@maach/api-client";

// A shop's registration as its form holds it, what can be wrong with it
// before it is sent, and the same for a document chosen to go with it.

type Shop = Schemas["Vendor"];

export interface RegistrationDraft {
  name: string;
  description: string;
  /** The ten digits after +91. */
  phone: string;
  email: string;
  line1: string;
  line2: string;
  city: string;
  pincode: string;
  /** Where the shop is, from the phone standing in it; null until that is done. */
  pin: { lat: number; lng: number } | null;
  radiusM: number;
}

/** A form for a shop not yet registered, with the number its owner signed in with. */
export function emptyRegistration(signedInPhone: string | null | undefined): RegistrationDraft {
  return {
    name: "",
    description: "",
    phone: signedInPhone?.startsWith("+91") ? signedInPhone.slice(3) : "",
    email: "",
    line1: "",
    line2: "",
    city: "Kolkata",
    pincode: "",
    pin: null,
    radiusM: 5000,
  };
}

/** The form for a shop that was turned down and is being corrected. */
export function registrationOf(shop: Shop): RegistrationDraft {
  return {
    name: shop.name,
    description: shop.description ?? "",
    phone: shop.phone.startsWith("+91") ? shop.phone.slice(3) : shop.phone,
    email: shop.email ?? "",
    line1: shop.line1,
    line2: shop.line2 ?? "",
    city: shop.city,
    pincode: shop.pincode,
    pin: { lat: shop.location.lat, lng: shop.location.lng },
    radiusM: shop.delivery_radius_m,
  };
}

export type RegistrationProblem = "name" | "phone" | "email" | "line1" | "city" | "pincode" | "pin";

/** What is wrong with the form, in the order it is read; empty when it can be sent. */
export function registrationProblems(draft: RegistrationDraft): RegistrationProblem[] {
  const problems: RegistrationProblem[] = [];
  const name = draft.name.trim();
  if ([...name].length < 3 || [...name].length > 80) {
    problems.push("name");
  }
  if (!/^[6-9][0-9]{9}$/.test(draft.phone.trim())) {
    problems.push("phone");
  }
  const email = draft.email.trim();
  // Enough to catch a slip of the thumb; the API has the last word on what an address is.
  if (email !== "" && !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email)) {
    problems.push("email");
  }
  if (draft.line1.trim() === "") {
    problems.push("line1");
  }
  if (draft.city.trim() === "") {
    problems.push("city");
  }
  if (!/^[1-9][0-9]{5}$/.test(draft.pincode.trim())) {
    problems.push("pincode");
  }
  if (!draft.pin) {
    problems.push("pin");
  }
  return problems;
}

/** The form as the API takes a registration, for a form with no problems. What is optional and empty is sent as null. */
export function registrationBody(draft: RegistrationDraft): Schemas["StoreRegistration"] {
  const orNull = (text: string) => (text.trim() === "" ? null : text.trim());
  return {
    name: draft.name.trim(),
    description: orNull(draft.description),
    phone: `+91${draft.phone.trim()}`,
    email: orNull(draft.email),
    line1: draft.line1.trim(),
    line2: orNull(draft.line2),
    city: draft.city.trim(),
    pincode: draft.pincode.trim(),
    lat: draft.pin?.lat ?? 0,
    lng: draft.pin?.lng ?? 0,
    delivery_radius_m: draft.radiusM,
  };
}

export type DocumentKind = Schemas["DocumentKind"];
type ContentType = Schemas["DocumentContentType"];

/** The kinds of document a shop can send, in the order MAACH asks for them. */
export const DOCUMENT_KINDS: readonly DocumentKind[] = ["trade_license", "fssai", "gst", "bank_proof", "id_proof"];

/** The kinds of file a document may be (the API's DocumentContentType). */
export const DOCUMENT_TYPES: readonly ContentType[] = ["application/pdf", "image/jpeg", "image/png"];

/** The largest document the API takes: 10 MB. */
export const MAX_DOCUMENT_BYTES = 10 * 1024 * 1024;

/**
 * Whether a chosen file can be sent as a document: its type as the API names
 * it, or what is wrong with it. Checked before anything is asked of the API,
 * so that a 40 MB scan is refused on the phone and not after an upload.
 */
export function documentFile(file: { type: string; size: number }): { type: ContentType } | { problem: "type" | "too-large" | "empty" } {
  const type = DOCUMENT_TYPES.find((accepted) => accepted === file.type);
  if (!type) {
    return { problem: "type" };
  }
  if (file.size === 0) {
    return { problem: "empty" };
  }
  if (file.size > MAX_DOCUMENT_BYTES) {
    return { problem: "too-large" };
  }
  return { type };
}
