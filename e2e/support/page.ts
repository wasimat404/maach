import { expect, type Locator, type Page } from "@playwright/test";
import { codeFor, forgetCodes } from "./mail";

/** The fish on a shop's page, one card each. */
export const shopItems = (page: Page): Locator => page.locator("section[aria-labelledby='items-heading'] > ul > li");
/** The rows of Explore: one fish at one shop each. */
export const offers = (page: Page): Locator => page.locator("section[aria-labelledby='choices-heading'] ul > li");
/** A rail of the home screen, by the id its heading goes by: deals, fresh, new, picks, nearby, again. */
export const rail = (page: Page, id: string): Locator => page.locator(`section[aria-labelledby='${id}-heading']`);

/**
 * For toContainText: read the text as it is laid out on the screen, one line
 * to a block and in the case it is shown in, as a person reading it would.
 * The default reads the markup's own text, which runs a table's cells together.
 */
export const asShown = { useInnerText: true } as const;

/** Fails if the page is wider than the screen, which on a phone means it scrolls sideways. */
export async function noOverflow(page: Page, where: string): Promise<void> {
  const extra = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
  expect(extra, `${where}: page is ${extra}px wider than the phone`).toBe(0);
}

/**
 * Fills in the sign-in form the page is showing, with the code the mail
 * catcher was sent for that number. `national` is the ten digits a person types.
 */
export async function signIn(page: Page, national: string): Promise<void> {
  const phone = "+91" + national;
  await forgetCodes(phone);
  await page.getByLabel("Mobile number").fill(national);
  await page.getByRole("button", { name: "Send code" }).click();
  await expect(page.getByRole("group", { name: "6-digit code" })).toBeVisible();
  await page.getByLabel("Digit 1").click();
  await page.keyboard.type(await codeFor(phone));
}

/** Chooses one of the named areas from the "Deliver to" sheet of the home screen. */
export async function changePlace(page: Page, area: string): Promise<void> {
  await page.getByRole("button", { name: /Deliver to/ }).click();
  await page.getByRole("dialog").getByRole("button", { name: area, exact: true }).click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
}

/**
 * Collects what the page writes to the console as an error, and any script
 * error it throws. A walkthrough ends by checking that nothing is here but
 * the failures it caused on purpose.
 */
export function consoleErrors(page: Page, into: string[] = [], prefix = ""): string[] {
  page.on("console", (m) => {
    if (m.type() === "error") into.push(prefix + m.text());
  });
  page.on("pageerror", (e) => into.push(prefix + String(e)));
  return into;
}

/** The browser's stored values for the site, by key. */
export const stored = (page: Page): Promise<Record<string, string>> => page.evaluate(() => Object.fromEntries(Object.entries(localStorage)));
