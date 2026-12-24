import assert from "node:assert/strict";
import { test } from "node:test";

import { contentPolicy } from "./content-policy.ts";

function directives(policy: string): Map<string, string[]> {
  return new Map(
    policy.split("; ").map((directive) => {
      const [name = "", ...values] = directive.split(" ");
      return [name, values];
    }),
  );
}

test("scripts run by nonce, and by nothing an injected tag could use", () => {
  const policy = directives(contentPolicy("abc123", "https://api.maach.example", "https://media.maach.example", "https://documents.maach.example", false));
  const scripts = policy.get("script-src") ?? [];
  assert.ok(scripts.includes("'nonce-abc123'"));
  assert.ok(scripts.includes("'strict-dynamic'"));
  assert.ok(!scripts.includes("'unsafe-inline'"));
  assert.ok(!scripts.includes("'unsafe-eval'"));
  assert.ok(!scripts.some((source) => source === "*" || source === "https:" || source === "data:"));
});

test("the page talks to itself, the API and the two buckets, and to nobody else", () => {
  const policy = directives(contentPolicy("n", "https://api.maach.example", "https://media.maach.example", "https://documents.maach.example", false));
  assert.deepEqual(policy.get("connect-src"), ["'self'", "https://api.maach.example", "https://media.maach.example", "https://documents.maach.example"]);
  assert.deepEqual(policy.get("default-src"), ["'self'"]);
});

test("pictures come from this site and the photo bucket only", () => {
  const policy = directives(contentPolicy("n", "https://api.maach.example", "https://media.maach.example", "https://documents.maach.example", false));
  // data: is next/image's blur placeholder; blob: is a photograph chosen for a review, before it is sent.
  assert.deepEqual(policy.get("img-src"), ["'self'", "data:", "blob:", "https://media.maach.example"]);
});

test("the page cannot be framed, rebased, or made to post a form elsewhere", () => {
  const policy = directives(contentPolicy("n", "https://api.maach.example", "https://media.maach.example", "https://documents.maach.example", false));
  assert.deepEqual(policy.get("frame-ancestors"), ["'none'"]);
  assert.deepEqual(policy.get("base-uri"), ["'self'"]);
  assert.deepEqual(policy.get("form-action"), ["'self'"]);
  assert.deepEqual(policy.get("object-src"), ["'none'"]);
});

test("only a development build may evaluate code", () => {
  const scripts = directives(contentPolicy("n", "http://localhost:8080", "http://localhost:4566", "http://localhost:4566", true)).get("script-src") ?? [];
  assert.ok(scripts.includes("'unsafe-eval'"));
});

test("a shop's documents can be sent to their bucket, and nothing is shown from it", () => {
  const policy = directives(contentPolicy("n", "https://api.maach.example", "https://media.maach.example", "https://documents.maach.example", false));
  assert.ok(policy.get("connect-src")?.includes("https://documents.maach.example"));
  assert.ok(!policy.get("img-src")?.includes("https://documents.maach.example"));
  // On a developer's machine the two buckets are one address, named once.
  const local = directives(contentPolicy("n", "http://localhost:8080", "http://localhost:4566", "http://localhost:4566", true));
  assert.equal(local.get("connect-src")?.filter((source) => source === "http://localhost:4566").length, 1);
});
