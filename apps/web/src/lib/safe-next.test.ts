import assert from "node:assert/strict";
import { test } from "node:test";

import { safeNext } from "./safe-next.ts";

test("a path on this site is where sign-in returns to", () => {
  assert.equal(safeNext("/cart"), "/cart");
  assert.equal(safeNext("/orders/3f2a?from=push#history"), "/orders/3f2a?from=push#history");
  assert.equal(safeNext("/explore?q=%E0%A6%87%E0%A6%B2%E0%A6%BF%E0%A6%B6"), "/explore?q=%E0%A6%87%E0%A6%B2%E0%A6%BF%E0%A6%B6");
});

test("nothing, or something that is not a path, goes home", () => {
  for (const raw of [null, "", "cart", "https://evil.example/", "javascript:alert(1)", "data:text/html,x"]) {
    assert.equal(safeNext(raw), "/", String(raw));
  }
});

test("a path that a browser would resolve to another site goes home", () => {
  for (const raw of [
    "//evil.example/x",
    "/\\evil.example/x",
    "/\\/evil.example",
    "\\\\evil.example",
    // What /login?next=/%09/evil.example decodes to: the tab is dropped by
    // the URL parser, leaving //evil.example.
    "/\t/evil.example/x",
    "/\n/evil.example/x",
    "/\r/evil.example",
    "/\t\n/evil.example",
  ]) {
    assert.equal(safeNext(raw), "/", JSON.stringify(raw));
  }
});

test("a path whose dots resolve to another site goes home", () => {
  // Each of these is a path on this site until its dot segments are removed;
  // what is left then starts with two slashes, which is another host. The
  // answer is what the router is handed, so it is the answer that must be
  // safe, not only the input.
  for (const raw of ["/.//evil.example", "/x/..//evil.example", "/%2e//evil.example", "/./\\evil.example", "/a/b/../..//evil.example/login?x=1"]) {
    assert.equal(safeNext(raw), "/", JSON.stringify(raw));
  }
});

test("what comes back is the path as the browser reads it", () => {
  // Dots are resolved here, so the router is handed nothing to interpret.
  assert.equal(safeNext("/orders/../account"), "/account");
  // An address in the query string is only text there.
  assert.equal(safeNext("/login?next=https://evil.example"), "/login?next=https://evil.example");
});
