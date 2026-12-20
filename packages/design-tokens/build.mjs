// Generates theme.css (a Tailwind v4 @theme block) from tokens.json.
//
//   node build.mjs          write theme.css
//   node build.mjs --check  exit 1 if theme.css is out of date (used in CI)
//
// tokens.json is the single source of truth; theme.css is committed so that the
// web app can import it without a build step.
import { readFileSync, writeFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

const tokensPath = fileURLToPath(new URL("./tokens.json", import.meta.url));
const themePath = fileURLToPath(new URL("./theme.css", import.meta.url));

const tokens = JSON.parse(readFileSync(tokensPath, "utf8"));

/** Flattens {primary: {DEFAULT: a, soft: b}, bg: c} to [["primary", a], ["primary-soft", b], ["bg", c]]. */
function flatten(group, prefix = []) {
  return Object.entries(group).flatMap(([key, value]) => {
    const path = key === "DEFAULT" ? prefix : [...prefix, key];
    return typeof value === "object" && value !== null
      ? flatten(value, path)
      : [[path.join("-"), String(value)]];
  });
}

function pxToRem(value) {
  const match = /^(\d+(?:\.\d+)?)px$/.exec(value);
  if (!match) throw new Error(`font size must be in px, got "${value}"`);
  return `${Number(match[1]) / 16}rem`;
}

const FALLBACK_SANS = 'ui-sans-serif, system-ui, -apple-system, "Segoe UI", sans-serif';

const sections = [
  // Tailwind's default palette is removed so that only token colours exist.
  ["Colours", [["--color-*", "initial"], ...flatten(tokens.color).map(([k, v]) => [`--color-${k}`, v])]],
  ["Radii", flatten(tokens.radius).map(([k, v]) => [`--radius-${k}`, v])],
  ["Shadows", flatten(tokens.shadow).map(([k, v]) => [`--shadow-${k}`, v])],
  ["Spacing", flatten(tokens.spacing).map(([k, v]) => [`--spacing-${k}`, v])],
  [
    "Typography",
    [
      ["--font-sans", `"${tokens.font.family.sans}", ${FALLBACK_SANS}`],
      ...flatten(tokens.font.weight).map(([k, v]) => [`--font-weight-${k}`, v]),
      // Sizes are authored in px (as in Figma) and emitted in rem so that the
      // user's browser font-size setting still scales the UI.
      ...flatten(tokens.font.size).map(([k, v]) => [`--text-${k}`, pxToRem(v)]),
    ],
  ],
];

// The dark theme is the same names with other values. Only what differs is
// listed: a name left out (the white that sits on the brand blue, the radii,
// the type) is the same in both. It is applied wherever an ancestor carries
// data-theme="dark", which the web app sets on <html>.
const dark = [
  ...flatten(tokens.dark.color).map(([k, v]) => [`--color-${k}`, v]),
  ...flatten(tokens.dark.shadow).map(([k, v]) => [`--shadow-${k}`, v]),
];

const css = [
  "/* Generated from tokens.json by build.mjs. Do not edit; run `pnpm tokens`. */",
  "@theme {",
  sections
    .map(([title, vars]) => [`  /* ${title} */`, ...vars.map(([name, value]) => `  ${name}: ${value};`)].join("\n"))
    .join("\n\n"),
  "}",
  "",
  "/* Dark theme */",
  '[data-theme="dark"] {',
  ...dark.map(([name, value]) => `  ${name}: ${value};`),
  "  color-scheme: dark;",
  "}",
  "",
].join("\n");

if (process.argv.includes("--check")) {
  let current = "";
  try {
    current = readFileSync(themePath, "utf8");
  } catch {
    // Missing file is reported as out of date below.
  }
  if (current !== css) {
    console.error("theme.css is out of date with tokens.json. Run `pnpm tokens` and commit the result.");
    process.exit(1);
  }
  console.log("theme.css is up to date.");
} else {
  writeFileSync(themePath, css);
  console.log(`Wrote ${themePath}`);
}
