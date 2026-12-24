import assert from "node:assert/strict";
import { test } from "node:test";

import { localityNear, locatingProblem, LOCALITIES } from "./place.ts";

test("the middle of a locality is near that locality", () => {
  for (const locality of LOCALITIES) {
    assert.equal(localityNear(locality)?.label, locality.label);
  }
});

test("a point between two localities takes the nearer", () => {
  // Hindustan Park: a few hundred metres from Gariahat, further from Ballygunge and Kasba.
  assert.equal(localityNear({ lat: 22.5195, lng: 88.3637 })?.label, "Gariahat");
  // Just north of Ballygunge's centre, with Gariahat a kilometre south.
  assert.equal(localityNear({ lat: 22.5295, lng: 88.3652 })?.label, "Ballygunge");
});

test("a point far from all of them is near none", () => {
  // Delhi; and Barasat, inside the launch area's reach but no listed neighbourhood.
  assert.equal(localityNear({ lat: 28.6139, lng: 77.209 }), null);
  assert.equal(localityNear({ lat: 22.7228, lng: 88.4814 }), null);
});

test("near stops at two and a half kilometres", () => {
  const garia = LOCALITIES.find((l) => l.label === "Garia")!;
  // A degree of latitude is 111.19 km: 2.4 km and 2.6 km due south, where no other locality is nearer.
  assert.equal(localityNear({ lat: garia.lat - 2.4 / 111.19, lng: garia.lng })?.label, "Garia");
  assert.equal(localityNear({ lat: garia.lat - 2.6 / 111.19, lng: garia.lng }), null);
});

test("what currentPosition rejects with is read as one of three reasons", () => {
  assert.equal(locatingProblem(new Error("denied")), "denied");
  assert.equal(locatingProblem(new Error("unsupported")), "unsupported");
  assert.equal(locatingProblem(new Error("unavailable")), "unavailable");
  assert.equal(locatingProblem(new Error("timeout")), "unavailable");
  assert.equal(locatingProblem("denied"), "unavailable");
  assert.equal(locatingProblem(undefined), "unavailable");
});
