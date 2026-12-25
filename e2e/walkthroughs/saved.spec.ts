// The wish list and favourite shops: hearts on every fish and shop, saving
// while signed out, the Saved screen, and what happens when a save fails.
import { expect, test } from "../support/fixtures";
import { changePlace, consoleErrors, noOverflow, offers as offersOn, shopItems, signIn } from "../support/page";
import type { Page } from "@playwright/test";

/** Every heart on a tile must sit clear of the tile's other controls and text. */
async function heartsSitClear(page: Page, where: string): Promise<void> {
  const clashes = await page.evaluate(() => {
    const found: string[] = [];
    for (const heart of document.querySelectorAll("button[aria-pressed][aria-label*='Save'], button[aria-pressed][aria-label^='Remove']")) {
      const tile = heart.closest("li") ?? heart.closest("header") ?? heart.parentElement!.parentElement!;
      const h = heart.getBoundingClientRect();
      const walker = document.createTreeWalker(tile, NodeFilter.SHOW_TEXT);
      const range = document.createRange();
      for (let node = walker.nextNode(); node; node = walker.nextNode()) {
        if (!node.textContent!.trim() || heart.contains(node)) continue;
        range.selectNodeContents(node);
        for (const r of range.getClientRects()) {
          if (r.width && r.height && !(h.right <= r.left || r.right <= h.left || h.bottom <= r.top || r.bottom <= h.top)) {
            found.push(`${heart.getAttribute("aria-label")} over "${node.textContent!.trim().slice(0, 30)}"`);
          }
        }
      }
      for (const other of tile.querySelectorAll("button")) {
        if (other === heart) continue;
        const r = other.getBoundingClientRect();
        if (r.width && !(h.right <= r.left || r.right <= h.left || h.bottom <= r.top || r.bottom <= h.top)) {
          found.push(`${heart.getAttribute("aria-label")} over button "${other.getAttribute("aria-label") ?? other.textContent!.trim()}"`);
        }
      }
    }
    return found;
  });
  expect(clashes, `${where}: a heart covers something`).toEqual([]);
}

test("fish and shops are saved, listed and unsaved", async ({ page, newPerson }) => {
  const customer = newPerson();
  const errors = consoleErrors(page);
  const offers = offersOn(page);
  const hearts = page.getByRole("button", { name: /^Save / });

  await test.step("every fish on Explore has a hollow heart, clear of the price, the tag and the add button", async () => {
    await page.goto("/");
    await page.getByRole("button", { name: "Gariahat", exact: true }).click();
    await expect(page.getByRole("heading", { name: "Fish shops delivering to Gariahat" })).toBeVisible();
    await heartsSitClear(page, "home, signed out");
    await noOverflow(page, "home");

    await page.goto("/explore?habitat=river");
    await expect(offers.first()).toBeVisible();
    await expect(hearts, "one heart per offer").toHaveCount(await offers.count());
    await expect(page.getByRole("button", { name: /^Remove .* from your saved list$/ })).toHaveCount(0);
    await heartsSitClear(page, "explore, signed out");
    await noOverflow(page, "explore");
  });

  await test.step("a heart tapped while signed out goes to sign-in and comes back to the same list", async () => {
    await hearts.first().click();
    await page.waitForURL(/\/login\?next=%2Fexplore%3Fhabitat%3Driver$/);
    await signIn(page, customer.national);
    await page.waitForURL("**/explore?habitat=river");
    await expect(offers.first()).toBeVisible();
  });

  let fishName = "";
  await test.step("saving a fish fills its heart on every tile, and it is still filled after a reload", async () => {
    const firstLabel = (await hearts.first().getAttribute("aria-label"))!;
    fishName = firstLabel.replace(/^Save /, "");
    const put = page.waitForResponse((r) => r.request().method() === "PUT" && /\/v1\/me\/saved\/fish\//.test(r.url()));
    await hearts.first().click();
    expect((await put).status()).toBe(204);
    const removeFish = page.getByRole("button", { name: `Remove ${fishName} from your saved list` });
    await expect(removeFish.first()).toBeVisible();
    await expect(removeFish.first()).toHaveAttribute("aria-pressed", "true");
    // The same fish sold by another shop is the same fish: its heart fills too.
    const sameFish = await page.getByRole("button", { name: new RegExp(`^(Save|Remove) ${fishName}( from|$)`) }).count();
    await expect(removeFish, "every tile of that fish shows it saved").toHaveCount(sameFish);
    await page.reload();
    await expect(removeFish.first()).toBeVisible();
  });

  const items = shopItems(page);
  let secondName = "";
  await test.step("a shop is saved from its page, and a fish from the shop's list", async () => {
    await page.goto("/v/gariahat-fish-centre");
    await expect(page.getByRole("heading", { name: "Gariahat Fish Centre", level: 1 })).toBeVisible();
    const saveShop = page.getByRole("button", { name: "Save Gariahat Fish Centre" });
    await expect(saveShop).toBeVisible();
    await heartsSitClear(page, "shop page");
    await noOverflow(page, "shop page");
    const putShop = page.waitForResponse((r) => r.request().method() === "PUT" && /\/v1\/me\/saved\/shops\//.test(r.url()));
    await saveShop.click();
    expect((await putShop).status()).toBe(204);
    await expect(page.getByRole("button", { name: "Remove Gariahat Fish Centre from your saved list" })).toBeVisible();
    // A second fish, from the shop's own list.
    await expect(items.getByRole("button", { name: `Remove ${fishName} from your saved list` }), "the fish saved on Explore is saved here too").toHaveCount(1);
    const second = items.filter({ has: page.getByRole("button", { name: /^Save / }) }).first();
    secondName = (await second.getByRole("button", { name: /^Save / }).getAttribute("aria-label"))!.replace(/^Save /, "");
    await second.getByRole("button", { name: /^Save / }).click();
    await expect(items.getByRole("button", { name: `Remove ${secondName} from your saved list` })).toBeVisible();
  });

  const wish = page.locator("section[aria-labelledby='saved-fish-heading'] li");
  const shops = page.locator("section[aria-labelledby='saved-shops-heading'] li");
  await test.step("the Saved screen lists both fish, newest first, with today's lowest price and shop count, and the shop", async () => {
    await page.goto("/account");
    await page.getByRole("link", { name: /Saved/ }).click();
    await page.waitForURL("**/account/saved");
    await expect(page.getByRole("heading", { name: "Your wish list" })).toBeVisible();
    await expect(wish).toHaveCount(2);
    await expect(shops).toHaveCount(1);
    expect(await wish.first().innerText(), "the newest save comes first").toContain(secondName);
    expect(await wish.nth(1).innerText()).toContain(fishName);
    await expect(page.getByText(/From ₹[\d,]+\/kg at \d+ shops? near you/).first()).toBeVisible();
    for (const text of await wish.allInnerTexts()) {
      expect(text).toMatch(/From ₹[\d,]+\/kg at \d+ shops? near you/);
    }
    expect(await shops.first().innerText()).toMatch(/Gariahat Fish Centre/);
    await heartsSitClear(page, "saved screen");
    await noOverflow(page, "saved screen");
  });

  await test.step("where no shop delivers, each saved fish says it is not on sale near you today", async () => {
    // Somewhere no shop reaches, nothing is on sale; the list says so and stays.
    await page.goto("/");
    await changePlace(page, "Behala");
    await expect(page.getByRole("heading", { name: "No fish shops deliver here yet" })).toBeVisible();
    await page.goto("/account/saved");
    await expect(page.getByText("Not on sale near you today")).toHaveCount(2);
    await page.goto("/");
    await changePlace(page, "Gariahat");
  });

  await test.step("in the dark theme the Saved screen and Explore show the same", async () => {
    await page.emulateMedia({ colorScheme: "dark" });
    await page.goto("/account/saved");
    await expect(page.getByRole("heading", { name: "Your wish list" })).toBeVisible();
    await expect(page.getByText(/near you/).first()).toBeVisible();
    await page.goto("/explore");
    await expect(offers.first()).toBeVisible();
    await expect(page.getByRole("button", { name: /^Remove / }).first()).toBeVisible();
    await page.emulateMedia({ colorScheme: "light" });
  });

  await test.step("hearts on the Saved screen take things off; an empty list says how to fill it, and stays empty after a reload", async () => {
    await page.goto("/account/saved");
    await expect(page.getByRole("heading", { name: "Your wish list" })).toBeVisible();
    const del = page.waitForResponse((r) => r.request().method() === "DELETE" && /\/v1\/me\/saved\/fish\//.test(r.url()));
    await wish.first().getByRole("button", { name: /^Remove / }).click();
    expect((await del).status()).toBe(204);
    await expect(wish).toHaveCount(1);
    await wish.first().getByRole("button", { name: /^Remove / }).click();
    await expect(page.getByRole("heading", { name: "Your wish list" })).toHaveCount(0);
    await expect(page.getByRole("heading", { name: "Favourite shops" })).toBeVisible();
    await shops.first().getByRole("button", { name: /^Remove / }).click();
    await expect(page.getByRole("heading", { name: "Nothing saved yet" })).toBeVisible();
    await page.reload();
    await expect(page.getByRole("heading", { name: "Nothing saved yet" })).toBeVisible();
  });

  await test.step("a save that cannot reach the API is undone on screen, with a sentence saying why", async () => {
    await page.goto("/explore");
    await expect(offers.first()).toBeVisible();
    await page.route("**/v1/me/saved/fish/**", (route) => route.abort());
    await hearts.first().click();
    await expect(page.getByRole("alert").filter({ hasText: "Could not reach MAACH" })).toBeVisible();
    await expect(page.getByRole("button", { name: /^Remove / }), "the heart went hollow again").toHaveCount(0);
    await page.unroute("**/v1/me/saved/fish/**");
  });

  await test.step("after sign-out every heart is hollow and the Saved screen asks for sign-in", async () => {
    await hearts.first().click();
    await expect(page.getByRole("button", { name: /^Remove / }).first()).toBeVisible();
    await page.goto("/account");
    await page.getByRole("button", { name: "Sign out" }).click();
    await page.waitForFunction(() => !localStorage.getItem("maach.signed-in"));
    await page.goto("/explore");
    await expect(offers.first()).toBeVisible();
    // A heart fills when the list of what is saved arrives. Once the page has
    // nothing more on its way, none can still be about to.
    await page.waitForLoadState("networkidle");
    await expect(page.getByRole("button", { name: /^Remove / }), "no filled heart once signed out").toHaveCount(0);
    await page.goto("/account/saved");
    await page.waitForURL(/\/login\?next=%2Faccount%2Fsaved$/);
  });

  await test.step("no console errors", async () => {
    expect(errors.filter((e) => !/net::ERR_FAILED|Failed to load resource|401/.test(e))).toEqual([]);
  });
});
