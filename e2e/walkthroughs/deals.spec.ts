// Today's deals, "just in today" and "new in the market": on the home screen,
// on Explore with its three switches, on a shop's page and in its prices. The
// demo shop's owner lists one new fish (boal) through the API part-way.
import type { Page } from "@playwright/test";
import { browse, call, raw, tokenFor } from "../support/api";
import { GARIAHAT_FISH_CENTRE, removeListing } from "../support/demo";
import { OWNER_PHONE } from "../support/env";
import { expect, test } from "../support/fixtures";
import { asShown, consoleErrors, noOverflow, offers, rail, shopItems } from "../support/page";

/** No label, heart or button of a tile may sit on another. */
async function nothingCollides(page: Page, where: string): Promise<void> {
  const clashes = await page.evaluate(() => {
    const found: string[] = [];
    const hit = (a: DOMRect, b: DOMRect) => !(a.right <= b.left || b.right <= a.left || a.bottom <= b.top || b.bottom <= a.top);
    for (const tile of document.querySelectorAll("li")) {
      const parts = [...tile.querySelectorAll("button, span.uppercase, s")].filter((el) => el.getBoundingClientRect().width > 0);
      for (let i = 0; i < parts.length; i++) {
        for (let j = i + 1; j < parts.length; j++) {
          const [a, b] = [parts[i]!, parts[j]!];
          if (a.contains(b) || b.contains(a)) continue;
          if (hit(a.getBoundingClientRect(), b.getBoundingClientRect())) {
            found.push(`"${a.textContent!.trim() || a.getAttribute("aria-label")}" on "${b.textContent!.trim() || b.getAttribute("aria-label")}"`);
          }
        }
      }
    }
    return found;
  });
  expect(clashes, `${where}: things overlap`).toEqual([]);
}

let owner = "";
let listed: string | undefined;

test.afterEach(async () => {
  // Through the API first, so that the shop's page drops the fish at once; then for certain.
  if (listed) await raw(owner, "DELETE", `/v1/vendor/items/${listed}`);
  await removeListing(GARIAHAT_FISH_CENTRE, "boal");
});

test("deals, the morning's catch and new listings are shown and priced", async ({ page }) => {
  const errors = consoleErrors(page);
  const rows = offers(page);
  const items = shopItems(page);

  await test.step("the home screen lines up today's deals, deepest first, each with its usual price struck through", async () => {
    await page.goto("/");
    await page.getByRole("button", { name: "Gariahat", exact: true }).click();
    await expect(page.getByRole("heading", { name: "Today's deals" })).toBeVisible();
    const deals = rail(page, "deals").locator("li");
    // Deepest first: pabda 15%, then the two at 10%.
    await expect(deals).toHaveCount(3);
    const dealText = await deals.allInnerTexts();
    expect(dealText[0]).toMatch(/15% off[\s\S]*Pabda[\s\S]*Gariahat Fish Centre[\s\S]*₹276\s*usually\s*₹325/i);
    expect(dealText.some((t) => /10% off[\s\S]*Katla[\s\S]*Lake Market/i.test(t)), dealText.join(" | ")).toBe(true);
    expect(dealText.some((t) => /10% off[\s\S]*Golda Chingri[\s\S]*₹540\s*usually\s*₹600/i.test(t)), dealText.join(" | ")).toBe(true);
  });

  await test.step("what the shops took in this morning has its own rail; an empty rail is not shown", async () => {
    await expect(page.getByRole("heading", { name: "Just in today" })).toBeVisible();
    const fresh = await rail(page, "fresh").locator("li").allInnerTexts();
    expect(fresh.map((t) => t.match(/Ilish|Pabda|Tiger Prawn|Koi/)?.[0]).sort()).toEqual(["Ilish", "Pabda", "Tiger Prawn"]);
    // Pabda is both; money off is the label it wears.
    expect(fresh.find((t) => /Pabda/.test(t))).toMatch(/15% off/i);
    expect(fresh.find((t) => /Ilish/.test(t))).toMatch(/Fresh today/i);
    await expect(page.getByRole("heading", { name: "New in the market" }), "nothing is new yet, so there is no such rail").toHaveCount(0);
    await nothingCollides(page, "home");
    await noOverflow(page, "home");
  });

  await test.step("See all opens Explore on the deals, deepest first, with the price per kg that is paid today", async () => {
    await page.getByRole("link", { name: "See all deals" }).click();
    await page.waitForURL("**/explore?deals=1&sort=discount");
    await expect(page.getByRole("heading", { name: "3 fresh choices" })).toBeVisible();
    await expect(page.getByRole("button", { name: "On offer", exact: true })).toHaveAttribute("aria-pressed", "true");
    await expect(rows.first()).toContainText(/15% off[\s\S]*Pabda[\s\S]*₹552\/kg[\s\S]*₹276\s*usually\s*₹325/i, asShown);
    await expect(page.getByRole("button", { name: "Remove On offer" })).toBeVisible();
    await nothingCollides(page, "explore, deals");
    await noOverflow(page, "explore, deals");
  });

  await test.step("on offer and fresh today together leave the one fish that is both", async () => {
    await page.getByRole("button", { name: "Fresh today", exact: true }).click();
    await expect(page.getByRole("heading", { name: "1 fresh choice" })).toBeVisible();
    await expect(rows.first()).toContainText("Pabda", asShown);
    expect(page.url()).toMatch(/deals=1&fresh=1/);
  });

  await test.step("taking the deal filter off leaves everything that came in today, from every shop", async () => {
    await page.getByRole("button", { name: "Remove On offer" }).click();
    await expect(page.getByRole("heading", { name: /fresh choices/ })).toBeVisible();
    await page.waitForFunction(() => !location.search.includes("deals=1"));
    const text = await rows.allInnerTexts();
    // A row has one label: money off, or the best price among shops, come before "fresh today".
    expect(text.length).toBeGreaterThanOrEqual(4);
    expect(text.filter((t) => !/Fresh today|% off|Best price/i.test(t)), text.join(" | ")).toEqual([]);
    expect([...new Set(text.map((t) => t.match(/Ilish|Pabda|Tiger Prawn|Koi|Katla|Rohu/)?.[0]))].sort()).toEqual(["Ilish", "Koi", "Pabda", "Tiger Prawn"]);
    expect(text.some((t) => /Koi[\s\S]*Lake Market/.test(t)), "koi came in at Lake Market today").toBe(true);
  });

  await test.step("price order, and the best-price mark, go by today's price", async () => {
    // Pabda at 552 sorts under its own usual 650.
    await page.goto("/explore?q=pabda&sort=price_asc");
    await expect(page.getByRole("heading", { name: "2 fresh choices" })).toBeVisible();
    const text = await rows.allInnerTexts();
    expect(text[0], "Gariahat's pabda at its deal price is the cheaper: " + text.join(" | ")).toMatch(/Gariahat Fish Centre/);
    expect(text[0]).toMatch(/15% off/i);
    expect(text.join(" "), "a deal keeps its own label").not.toMatch(/Best price/i);
  });

  await test.step("the filter sheet offers the same switches and says how many fish they leave", async () => {
    await page.goto("/explore");
    await expect(rows.first()).toBeVisible();
    await page.getByRole("button", { name: /open filters and sorting/ }).click();
    const sheet = page.getByRole("dialog");
    await sheet.getByRole("button", { name: "On offer", exact: true }).click();
    await sheet.getByRole("button", { name: "Show 3 fish" }).click();
    await expect(page.getByRole("heading", { name: "3 fresh choices" })).toBeVisible();
  });

  const pabda = items.filter({ hasText: "Pabda" }).first();
  await test.step("the shop's page shows the deal, when it ends and the usual price, only on the fish that has one", async () => {
    await page.goto("/v/gariahat-fish-centre");
    await expect(page.getByRole("heading", { name: "Gariahat Fish Centre", level: 1 })).toBeVisible();
    const pabdaText = await pabda.innerText();
    expect(pabdaText).toMatch(/₹552\s*\/kg/);
    expect(pabdaText).toMatch(/usually\s*₹650/);
    // "until 9:00 pm" by day; in the last hour before nine and after it, the deal is tomorrow's and says so.
    expect(pabdaText).toMatch(/15% off until (tomorrow, )?9:00 pm/);
    expect(pabdaText).toMatch(/Fresh today/);
    const rohu = await items.filter({ hasText: "Rohu" }).first().innerText();
    expect(rohu).not.toMatch(/% off|Fresh today|usually/);
    await noOverflow(page, "shop page");
  });

  await test.step("the API's own answer for the shop agrees with what the page shows", async () => {
    await pabda.getByRole("button", { name: /Add to cart/ }).click();
    await page.goto("/cart");
    await expect(page.getByText("Pabda").first()).toBeVisible();
    // Signed out, the cart cannot be priced by the server; the API is asked directly.
    const shopPage = await browse("/v1/vendors/gariahat-fish-centre");
    const onPage = shopPage.items.find((i: { fish: { slug: string } }) => i.fish.slug === "pabda");
    expect(onPage.deal.price_per_kg_paise).toBe(55200);
    expect(onPage.price_per_kg_paise).toBe(65000);
  });

  await test.step("a fish a shop has just started selling appears under New in the market within half a minute", async () => {
    owner = await tokenFor(OWNER_PHONE, "vendor");
    const boal = (await browse("/v1/fish?q=boal")).items.find((f: { slug: string }) => f.slug === "boal");
    const made = await call(owner, "POST", "/v1/vendor/items", {
      fish_id: boal.id,
      price_per_kg_paise: 70000,
      stock_grams: 6000,
      cuts: [{ code: "whole" }, { code: "curry_cut", surcharge_per_kg_paise: 2000 }],
    });
    listed = made.id;
    // Browsing is cached for half a minute; a customer who looks again sees it by then.
    await expect(async () => {
      await page.goto("/");
      await expect(page.getByRole("heading", { name: "New in the market" })).toBeVisible({ timeout: 3000 });
    }).toPass({ timeout: 40_000 });
    const fresh = rail(page, "new").locator("li");
    await expect(fresh).toHaveCount(1);
    // Listed with stock a moment ago, it is fresh today as well; that outranks new.
    await expect(fresh).toContainText("Boal", asShown);
    await page.getByRole("link", { name: "See all that is new" }).click();
    await page.waitForURL("**/explore?new=1&sort=newest");
    await expect(page.getByRole("heading", { name: "1 fresh choice" })).toBeVisible();
    await expect(rows.first()).toContainText("Boal", asShown);
    await expect(page.getByRole("button", { name: "New", exact: true })).toHaveAttribute("aria-pressed", "true");
  });

  await test.step("on the shop's page it wears both marks", async () => {
    // This browser read the shop's page less than half a minute ago, and may be shown that copy until it is that old.
    await expect(async () => {
      await page.goto("/v/gariahat-fish-centre");
      await expect(items.filter({ hasText: "Boal" }).first()).toContainText(/Fresh today[\s\S]*New/, { ...asShown, timeout: 3000 });
    }).toPass({ timeout: 40_000 });
  });

  await test.step("in the dark theme the deals are on Explore and on the home screen", async () => {
    await page.emulateMedia({ colorScheme: "dark" });
    await page.goto("/explore?deals=1&sort=discount");
    await expect(page.getByRole("heading", { name: "3 fresh choices" })).toBeVisible();
    await page.goto("/");
    await expect(page.getByRole("heading", { name: "Today's deals" })).toBeVisible();
  });

  await test.step("no console errors", async () => {
    expect(errors.filter((e) => !/401|Failed to load resource/.test(e))).toEqual([]);
  });
});
