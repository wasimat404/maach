// "Buy again", the stepper on a fish tile, and the cart's nudges towards the
// shop's minimum and free delivery. A customer has an order delivered through
// the API; the demo shop is given a minimum and a delivery fee for the length
// of the check.
import type { Page } from "@playwright/test";
import { browse, call, HOME_ADDRESS, placeOrder, shopTakes, tokenFor } from "../support/api";
import { AT_GARIAHAT, OWNER_PHONE, WEB } from "../support/env";
import { expect, test } from "../support/fixtures";
import { asShown, consoleErrors, noOverflow, offers, shopItems, signIn } from "../support/page";

/** Nothing inside a tile may sit on anything else in it. */
async function nothingCollides(page: Page, where: string): Promise<void> {
  const clashes = await page.evaluate(() => {
    const found: string[] = [];
    const hit = (a: DOMRect, b: DOMRect) => !(a.right <= b.left || b.right <= a.left || a.bottom <= b.top || b.bottom <= a.top);
    for (const tile of document.querySelectorAll("li")) {
      const parts = [...tile.querySelectorAll("button, output, span.uppercase, s, span.text-lg")].filter((el) => el.getBoundingClientRect().width > 0);
      for (let i = 0; i < parts.length; i++) {
        for (let j = i + 1; j < parts.length; j++) {
          const [a, b] = [parts[i]!, parts[j]!];
          if (a.contains(b) || b.contains(a)) continue;
          // The parts of one stepper touch each other by design.
          if (a.parentElement === b.parentElement && a.parentElement!.querySelector("output")) continue;
          if (hit(a.getBoundingClientRect(), b.getBoundingClientRect())) {
            found.push(`"${(a.textContent!.trim() || a.getAttribute("aria-label") || "").slice(0, 24)}" on "${(b.textContent!.trim() || b.getAttribute("aria-label") || "").slice(0, 24)}"`);
          }
        }
      }
    }
    return found;
  });
  expect(clashes, `${where}: things overlap`).toEqual([]);
}

test("what was bought before can be bought again, and the cart says what it is short of", async ({ page, context, newPerson }) => {
  const person = newPerson();

  // --- last week: 1.5 kg of rohu as a Bengali cut, and 500 g of koi, delivered ---
  const customer = await tokenFor(person.e164, "customer");
  const home = await call(customer, "POST", "/v1/me/addresses", HOME_ADDRESS);
  const shop = await browse(`/v1/vendors/gariahat-fish-centre?${AT_GARIAHAT}`);
  const listing = (slug: string) => shop.items.find((i: { fish: { slug: string } }) => i.fish.slug === slug);
  const order = await placeOrder(customer, {
    vendor_id: shop.shop.id,
    address_id: home.id,
    items: [
      { vendor_item_id: listing("rohu").id, cut_code: "bengali_cut", quantity_grams: 1500 },
      { vendor_item_id: listing("koi").id, cut_code: "whole", quantity_grams: 500 },
    ],
  });
  const owner = await tokenFor(OWNER_PHONE, "vendor");
  await shopTakes(owner, order.id);
  // For this check the shop asks Rs 400 at least, and Rs 30 to deliver under Rs 800.
  await call(owner, "PATCH", "/v1/vendor/profile", { min_order_paise: 40000, delivery_fee_paise: 3000, free_delivery_above_paise: 80000 });

  const errors = consoleErrors(page);
  const again = page.locator("section[aria-labelledby='again-heading'] li");
  const rohuTile = again.filter({ hasText: "Rohu" });
  const stepper = rohuTile.locator("output");
  const cartIs = () => page.evaluate(() => JSON.parse(localStorage.getItem("maach.cart") ?? "null") as { lines: { cutCode: string; grams: number }[] } | null);

  await test.step("a visitor is shown no Buy again row", async () => {
    await page.goto("/");
    await page.getByRole("button", { name: "Gariahat", exact: true }).click();
    await expect(page.locator("section[aria-labelledby='picks-heading'] li").first()).toBeVisible();
    await expect(page.getByRole("heading", { name: "Buy again" })).toHaveCount(0);
  });

  await test.step("the home screen offers what was delivered before, in the cut and weight it was taken in, at today's price", async () => {
    await page.goto("/login?next=%2F");
    await signIn(page, person.national);
    await page.waitForURL(WEB + "/");
    await expect(page.getByRole("heading", { name: "Buy again" })).toBeVisible();
    await expect(again).toHaveCount(2);
    // 1.5 kg at Rs 320 is 480, and the Bengali cut's Rs 20/kg is 30 more.
    await expect(rohuTile).toContainText(/Rohu[\s\S]*Bengali cut • 1\.5 kg[\s\S]*Gariahat Fish Centre[\s\S]*₹510/, asShown);
    await expect(again.filter({ hasText: "Koi" })).toContainText(/Whole • 500 g[\s\S]*₹275/, asShown);
    await nothingCollides(page, "home");
    await noOverflow(page, "home");
  });

  await test.step("a tap puts it in the cart, and the tile then steps the weight up and down", async () => {
    await rohuTile.getByRole("button", { name: "Add Rohu, Bengali cut • 1.5 kg, to cart" }).click();
    await expect(stepper).toHaveText("1.5 kg");
    await expect(page.getByRole("link", { name: /1 item from Gariahat Fish Centre/ })).toBeVisible();
    await rohuTile.getByRole("button", { name: "More Rohu" }).click();
    await expect(stepper).toHaveText("1.75 kg");
    await rohuTile.getByRole("button", { name: "Less Rohu" }).click();
    await rohuTile.getByRole("button", { name: "Less Rohu" }).click();
    await expect(stepper).toHaveText("1.25 kg");
    // The tile now says what the cart holds: 1.25 kg at Rs 340 with its cut is Rs 425.
    await expect(rohuTile).toContainText(/Bengali cut • 1\.25 kg[\s\S]*₹425/, asShown);
    await nothingCollides(page, "home, with a stepper");
    await noOverflow(page, "home, with a stepper");
    // The same fish from the same shop shows the same line wherever its tile is: but only in the same cut.
    expect((await cartIs())!.lines.map((l) => [l.cutCode, l.grams])).toEqual([["bengali_cut", 1250]]);
  });

  await test.step("stepping below the least the shop sells takes the fish out, and the + is back", async () => {
    // Down to the least the shop sells, and one more takes it out.
    for (let grams = 1250; grams > 500; grams -= 250) {
      await rohuTile.getByRole("button", { name: "Less Rohu" }).click();
    }
    await expect(stepper).toHaveText("500 g");
    await rohuTile.getByRole("button", { name: "Remove Rohu" }).click();
    await expect(rohuTile.getByRole("button", { name: /^Add Rohu/ })).toBeVisible();
    expect(await cartIs()).toBeNull();
  });

  const items = shopItems(page);
  await test.step("the cart bar counts down to free delivery and says when it is reached", async () => {
    await rohuTile.getByRole("button", { name: /^Add Rohu/ }).click(); // 1.5 kg Bengali cut: Rs 510
    await expect(page.getByRole("link", { name: /1 item from Gariahat Fish Centre/ })).toBeVisible();
    await expect(page.getByText(/more for/), "nothing is reckoned before the shop's page has been seen").toHaveCount(0);
    await page.locator("section[aria-labelledby='nearby-heading'] li a").first().click();
    await page.waitForURL("**/v/gariahat-fish-centre");
    // Rs 510 is over the Rs 400 minimum and Rs 290 short of free delivery.
    await expect(page.getByText("₹290 more for free delivery")).toBeVisible();
    await items.filter({ hasText: "Ilish" }).first().getByRole("button", { name: /Add to cart/ }).click(); // 500 g: Rs 900
    await expect(page.getByText("Free delivery on this order")).toBeVisible();
  });

  await test.step("under the shop's minimum, that is what it says", async () => {
    // Back to a small cart: under the shop's minimum.
    await page.evaluate(() => {
      const cart = JSON.parse(localStorage.getItem("maach.cart")!) as { lines: { cutCode: string; grams: number }[] };
      cart.lines = cart.lines.filter((l) => l.cutCode === "bengali_cut").map((l) => ({ ...l, grams: 500 }));
      localStorage.setItem("maach.cart", JSON.stringify(cart));
      window.dispatchEvent(new StorageEvent("storage", { key: "maach.cart" }));
    });
    // 500 g at Rs 340 with its cut is Rs 170: Rs 230 short of the Rs 400 minimum.
    await expect(page.getByText("₹230 more for this shop's minimum order")).toBeVisible();
  });

  await test.step("the cart says the same from the API's own figures: the minimum first, then what would save the fee", async () => {
    await page.getByRole("link", { name: /1 item from Gariahat Fish Centre/ }).click();
    await page.waitForURL("**/cart");
    await expect(page.getByText("This shop's minimum order is ₹400 before delivery. Add a little more.")).toBeVisible();
    await expect(page.getByText(/delivers free/), "free delivery is not talked of before the minimum is met").toHaveCount(0);
    for (let i = 0; i < 4; i++) await page.getByRole("button", { name: "More Rohu" }).click(); // 1.5 kg: Rs 510
    await expect(page.getByText("Add ₹290 more and this shop delivers free.")).toBeVisible();
    await expect(page.getByText("₹30", { exact: true }).first()).toBeVisible();
    await noOverflow(page, "cart");
  });

  await test.step("a row on Explore steps the same way", async () => {
    await page.goto("/explore?q=katla");
    const katla = offers(page).filter({ hasText: "Gariahat Fish Centre" }).first();
    await katla.getByRole("button", { name: /^Add Katla/ }).click();
    await expect(katla.locator("output")).toHaveText("500 g");
    await katla.getByRole("button", { name: "More Katla" }).click();
    await expect(katla.locator("output")).toHaveText("750 g");
    await expect(katla).toContainText(/Whole • 750 g[\s\S]*₹285/, asShown);
    await nothingCollides(page, "explore, with a stepper");
    await noOverflow(page, "explore, with a stepper");
  });

  await test.step("the same in Bengali", async () => {
    await context.addCookies([{ name: "maach.lang", value: "bn", url: WEB }]);
    await page.goto("/");
    await expect(page.getByRole("heading", { name: "আবার কিনুন" })).toBeVisible();
  });

  await test.step("no console errors", async () => {
    expect(errors.filter((e) => !/401|Failed to load resource/.test(e))).toEqual([]);
  });
});
