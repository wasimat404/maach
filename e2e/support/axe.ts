import AxeBuilder from "@axe-core/playwright";
import { expect, type Page, type TestInfo } from "@playwright/test";

/**
 * Rules that are switched off, and why.
 *
 * color-contrast: the approved palette does not meet WCAG AA. Muted text on
 * white is 2.2:1 and the success, warning and danger pairs are 3.1 to 3.8:1
 * (docs/audit/FEATURE_GAP_ANALYSIS.md, G21). That is a design decision being
 * settled separately, and every screen would fail on it until it is. When
 * the palette is fixed, empty this list and the scans check contrast too.
 */
export const RULES_NOT_CHECKED_YET: string[] = ["color-contrast"];

/** The two grades of finding that fail a scan: they stop somebody using the screen. */
const FAILING = ["serious", "critical"];

/**
 * Scans the screen the page is showing and fails on any serious or critical
 * accessibility violation. What was found is attached to the test in full,
 * whatever its grade.
 */
export async function expectNoSeriousViolations(page: Page, testInfo: TestInfo): Promise<void> {
  const results = await new AxeBuilder({ page }).disableRules(RULES_NOT_CHECKED_YET).analyze();
  await testInfo.attach("axe-violations.json", { body: JSON.stringify(results.violations, null, 2), contentType: "application/json" });
  const failing = results.violations
    .filter((v) => FAILING.includes(v.impact ?? ""))
    .map((v) => `${v.id} (${v.impact}): ${v.help}\n${v.nodes.map((n) => `    ${n.target.join(" ")}\n      ${n.failureSummary?.replace(/\n\s*/g, " ")}`).join("\n")}`);
  expect(failing, `serious or critical accessibility violations on ${new URL(page.url()).pathname}`).toEqual([]);
}
