import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { test } from "node:test";

const folder = import.meta.dirname;
const sources = fs.readFileSync(path.join(folder, "SOURCES.md"), "utf8");

/** The rows of the tables in SOURCES.md, by the file each is about. */
function rows(): Map<string, string[]> {
  const found = new Map<string, string[]>();
  for (const line of sources.split("\n")) {
    const cells = line.split("|").map((cell) => cell.trim());
    const named = /^`([^`]+\.jpg)`$/.exec(cells[1] ?? "");
    if (named?.[1]) {
      found.set(named[1], cells.slice(2, -1));
    }
  }
  return found;
}

// The rule in SOURCES.md is that a photograph's row is written before the
// photograph is committed. This is what holds us to it.
test("every photograph says where it came from, and every row has its photograph", () => {
  const files = fs.readdirSync(folder).filter((name) => name.endsWith(".jpg")).sort();
  const listed = rows();
  assert.deepEqual(files, [...listed.keys()].sort());
  for (const [file, cells] of listed) {
    assert.ok(cells[0], `${file}: what it shows is not said`);
    const link = cells.at(-1) ?? "";
    assert.match(link, /^https:\/\/(wordpress\.org\/photos\/photo\/|commons\.wikimedia\.org\/wiki\/File:)/, `${file}: no link to its source`);
  }
});

test("a photograph from Commons names its photographer and a licence nobody has to be asked about", () => {
  for (const [file, cells] of rows()) {
    if (!(cells.at(-1) ?? "").includes("commons.wikimedia.org")) {
      continue;
    }
    assert.equal(cells.length, 4, `${file}: a Commons row has what it shows, who took it, the licence and the link`);
    assert.ok(cells[1], `${file}: no photographer`);
    assert.match(cells[2] ?? "", /^(CC0|Public domain)$/, `${file}: ${cells[2]} is not CC0 or public domain`);
  }
});
