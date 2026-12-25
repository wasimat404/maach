// A shop's usual delivery time. A customer orders five times through the API;
// each order's placing is dated back in the database (30, 60, 40, 50 and 45
// minutes) once the shop has accepted it, and the shop then delivers it, so
// the five deliveries took those times.
import { browse, call, HOME_ADDRESS, placeOrder, shopTakes, tokenFor } from "../support/api";
import { sql } from "../support/db";
import { AT_GARIAHAT, GARIAHAT, OWNER_PHONE, PHONE, WEB } from "../support/env";
import { expect, test } from "../support/fixtures";
import { consoleErrors, noOverflow, shopItems, signIn } from "../support/page";

test.use({ permissions: ["geolocation"], geolocation: GARIAHAT });

// How long the API may go on giving out the copy of a shop it already has.
const WITHIN_THE_CACHE = { timeout: 45_000 };

test("a shop's usual delivery time is worked out from its deliveries and shown to customers", async ({ page, context, browser, newPerson }) => {
  const person = newPerson();
  const shopNow = () => browse(`/v1/vendors/gariahat-fish-centre?${AT_GARIAHAT}`);

  const customer = await tokenFor(person.e164, "customer");
  const home = await call(customer, "POST", "/v1/me/addresses", HOME_ADDRESS);
  const owner = await tokenFor(OWNER_PHONE, "vendor");
  const start = await shopNow();
  expect(start.shop.usual_delivery_minutes, "a shop with no deliveries has no usual time").toBeNull();
  const rohu = start.items.find((i: { fish: { slug: string } }) => i.fish.slug === "rohu");
  const errors = consoleErrors(page);

  await test.step("a shop that has not delivered enough says nothing about how long it takes", async () => {
    // Looked at in a browser of its own: a shop's page may be reused for half a
    // minute, and the one below must not start from this copy.
    const earlier = await browser.newContext({ ...PHONE, deviceScaleFactor: 1 });
    const first = await earlier.newPage();
    await first.goto("/v/gariahat-fish-centre");
    await expect(first.getByRole("heading", { name: "Gariahat Fish Centre" }).first()).toBeVisible();
    await expect(first.getByText(/delivery/).first()).toBeVisible();
    await expect(first.getByText(/usually delivers/)).toHaveCount(0);
    await earlier.close();
  });

  await test.step("after five deliveries the API gives the middle one, 45 minutes", async () => {
    for (const minutes of [30, 60, 40, 50, 45]) {
      const order = await placeOrder(customer, { vendor_id: start.shop.id, address_id: home.id, items: [{ vendor_item_id: rohu.id, cut_code: "whole", quantity_grams: 500 }] });
      await call(owner, "POST", `/v1/vendor/orders/${order.id}/accept`);
      await sql("UPDATE orders SET placed_at = now() - make_interval(mins => $2) WHERE id = $1", [order.id, minutes]);
      await shopTakes(owner, order.id, ["preparing", "ready", "out-for-delivery", "delivered"]);
    }
    await expect.poll(async () => (await shopNow()).shop.usual_delivery_minutes, { message: "the middle of 30, 40, 45, 50 and 60 minutes", ...WITHIN_THE_CACHE }).toBe(45);
  });

  const sentence = "Gariahat Fish Centre usually delivers in about 45 minutes.";
  await test.step("the shop's page says how long it usually takes", async () => {
    await page.goto("/login?next=%2Fv%2Fgariahat-fish-centre");
    await signIn(page, person.national);
    await page.waitForURL("**/v/gariahat-fish-centre");
    await expect(page.getByText(sentence)).toBeVisible();
    await noOverflow(page, "shop page");
  });

  await test.step("the cart says it beside the address", async () => {
    await shopItems(page).filter({ hasText: "Rohu" }).first().getByRole("button", { name: /Add to cart/ }).click();
    await page.goto("/cart");
    await expect(page.getByText(sentence)).toBeVisible();
    await noOverflow(page, "cart");
  });

  await test.step("an order on its way says it, and a delivered one no longer does", async () => {
    await page.getByRole("button", { name: /^Place order/ }).click();
    await page.waitForURL(/\/orders\/[0-9a-f-]{36}$/);
    await expect(page.getByText(sentence)).toBeVisible();
    const orderId = page.url().split("/").pop()!;
    // Once the order has arrived there is nothing left to wait for, and the line goes.
    await shopTakes(owner, orderId);
    await expect(page.getByRole("heading", { name: "Delivered" })).toBeVisible();
    await expect(page.getByText(/usually delivers/)).toHaveCount(0);
  });

  await test.step("the list of shops says it in short, and an hour and a quarter reads as one in English and Bengali", async () => {
    // Set behind the API's back, so customers see it when the copy the API holds runs out.
    await sql("UPDATE vendors SET typical_delivery_minutes = 75 WHERE slug = 'gariahat-fish-centre'");
    const listed = page.getByRole("listitem").filter({ hasText: "Gariahat Fish Centre" }).filter({ hasText: /about 1 hr 15 min/ }).first();
    await expect(async () => {
      await page.goto("/");
      await expect(listed).toBeVisible({ timeout: 3000 });
    }).toPass(WITHIN_THE_CACHE);
    await expect(listed.getByText("Gariahat Fish Centre usually delivers in about 1 hr 15 min.")).toBeAttached();
    await noOverflow(page, "home");
    await context.addCookies([{ name: "maach.lang", value: "bn", url: WEB }]);
    await expect(async () => {
      await page.goto("/v/gariahat-fish-centre");
      await expect(page.getByText("সাধারণত প্রায় 1 ঘণ্টা 15 মিনিটের মধ্যে ডেলিভারি দেয়।")).toBeVisible({ timeout: 3000 });
    }).toPass(WITHIN_THE_CACHE);
    await noOverflow(page, "shop page in Bengali");
  });

  await test.step("no console errors", async () => {
    expect(errors.filter((e) => !/401|Failed to load resource/.test(e))).toEqual([]);
  });
});
