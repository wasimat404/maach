import assert from "node:assert/strict";
import { test } from "node:test";

import { documentFile, emptyRegistration, MAX_DOCUMENT_BYTES, registrationBody, registrationProblems, type RegistrationDraft } from "./store-registration.ts";

function filled(change: Partial<RegistrationDraft> = {}): RegistrationDraft {
  return {
    ...emptyRegistration("+919830012345"),
    name: "Lake Market Fish",
    line1: "Stall 14, Lake Market",
    pincode: "700029",
    pin: { lat: 22.5177, lng: 88.3653 },
    ...change,
  };
}

test("a new form starts with the number that signed in, in Kolkata, delivering within 5 km", () => {
  const draft = emptyRegistration("+919830012345");
  assert.deepEqual([draft.phone, draft.city, draft.radiusM, draft.pin], ["9830012345", "Kolkata", 5000, null]);
  assert.equal(emptyRegistration(null).phone, "");
  assert.deepEqual(registrationProblems(draft), ["name", "line1", "pincode", "pin"]);
});

test("a filled form becomes what the API takes, with nothing for what was left empty", () => {
  assert.deepEqual(registrationProblems(filled()), []);
  assert.deepEqual(registrationBody(filled({ description: "  Fresh river fish every morning ", email: "" })), {
    name: "Lake Market Fish",
    description: "Fresh river fish every morning",
    phone: "+919830012345",
    email: null,
    line1: "Stall 14, Lake Market",
    line2: null,
    city: "Kolkata",
    pincode: "700029",
    lat: 22.5177,
    lng: 88.3653,
    delivery_radius_m: 5000,
  });
});

test("each thing that can be wrong is named", () => {
  assert.deepEqual(registrationProblems(filled({ name: "LM" })), ["name"]);
  assert.deepEqual(registrationProblems(filled({ name: "x".repeat(81) })), ["name"]);
  assert.deepEqual(registrationProblems(filled({ phone: "12345" })), ["phone"]);
  assert.deepEqual(registrationProblems(filled({ phone: "5830012345" })), ["phone"]);
  assert.deepEqual(registrationProblems(filled({ email: "shop at lake" })), ["email"]);
  assert.deepEqual(registrationProblems(filled({ email: "shop@lake.example" })), []);
  assert.deepEqual(registrationProblems(filled({ line1: "   " })), ["line1"]);
  assert.deepEqual(registrationProblems(filled({ city: "" })), ["city"]);
  assert.deepEqual(registrationProblems(filled({ pincode: "70002" })), ["pincode"]);
  assert.deepEqual(registrationProblems(filled({ pincode: "070029" })), ["pincode"]);
  assert.deepEqual(registrationProblems(filled({ pin: null })), ["pin"]);
});

test("a document is a PDF, a JPEG or a PNG of up to 10 MB", () => {
  assert.deepEqual(documentFile({ type: "application/pdf", size: 300_000 }), { type: "application/pdf" });
  assert.deepEqual(documentFile({ type: "image/jpeg", size: MAX_DOCUMENT_BYTES }), { type: "image/jpeg" });
  assert.deepEqual(documentFile({ type: "image/png", size: 1 }), { type: "image/png" });
  assert.deepEqual(documentFile({ type: "image/heic", size: 300_000 }), { problem: "type" });
  assert.deepEqual(documentFile({ type: "", size: 300_000 }), { problem: "type" });
  assert.deepEqual(documentFile({ type: "application/pdf", size: MAX_DOCUMENT_BYTES + 1 }), { problem: "too-large" });
  assert.deepEqual(documentFile({ type: "application/pdf", size: 0 }), { problem: "empty" });
});
