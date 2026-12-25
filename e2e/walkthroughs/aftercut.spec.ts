// "What a cut leaves": the weight after cutting and the number of pieces,
// said the same on the shop's page, in the cart and on the order. The demo
// shop's owner adds a piece count to rohu's Bengali cut for the check, and
// changes it again once the order is placed.
import { call, HOME_ADDRESS, tokenFor } from "../support/api";
import { OWNER_PHONE, WEB } from "../support/env";
import { expect, test } from "../support/fixtures";
import { consoleErrors, noOverflow, shopItems, signIn } from "../support/page";

test("what a cut leaves is said on the shop's page, in the cart and on the order", async ({ page, context, newPerson }) => {
  const person = newPerson();

  // The shop says its Bengali cut of rohu leaves 75 to 80% and makes 10 to 12 pieces a kilogram.
  const owner = await tokenFor(OWNER_PHONE, "vendor");
  const listings = (await call(owner, "GET", "/v1/vendor/items?limit=100")).items;
  const rohu = listings.find((i: { fish: { slug: string } }) => i.fish.slug === "rohu");
  await call(owner, "PATCH", `/v1/vendor/items/${rohu.id}`, {
    cuts: [
      { code: "whole" },
      { code: "bengali_cut", surcharge_per_kg_paise: 2000, after_cut_percent: { min: 75, max: 80 }, pieces_per_kg: { min: 10, max: 12 } },
      { code: "curry_cut", surcharge_per_kg_paise: 2000, after_cut_percent: { min: 70, max: 75 } },
    ],
  });
  const customer = await tokenFor(person.e164, "customer");
  await call(customer, "POST", "/v1/me/addresses", HOME_ADDRESS);

  const errors = consoleErrors(page);
  await page.goto("/login?next=%2Fv%2Fgariahat-fish-centre");
  await signIn(page, person.national);
  await page.waitForURL("**/v/gariahat-fish-centre");

  const card = shopItems(page).filter({ hasText: "Rohu" }).first();
  await test.step("the shop's page says what the chosen weight comes to in the chosen cut, and nothing for whole fish", async () => {
    await expect(card).toBeVisible();
    // Whole fish leaves all of itself: nothing is said.
    expect(await card.innerText()).not.toMatch(/after cutting|before cutting/);
    await card.getByRole("radio", { name: /Bengali cut/ }).click();
    await expect(card.getByText("About 375 g to 400 g after cutting, about 5 to 6 pieces")).toBeVisible();
    await expect(card.getByText("Weighed and priced before cutting.")).toBeVisible();
    // It follows the weight chosen.
    await card.getByRole("button", { name: "More Rohu" }).click();
    await card.getByRole("button", { name: "More Rohu" }).click(); // 1 kg
    await expect(card.getByText("About 750 g to 800 g after cutting, about 10 to 12 pieces")).toBeVisible();
    // And the cut: a curry cut has a weight and no count.
    await card.getByRole("radio", { name: /Curry cut/ }).click();
    await expect(card.getByText("About 700 g to 750 g after cutting", { exact: true })).toBeVisible();
    await card.getByRole("radio", { name: /Bengali cut/ }).click();
    await noOverflow(page, "shop page");
  });

  await test.step("the cart says the same from the API's quote, and charges for the weight before cutting", async () => {
    await card.getByRole("button", { name: /Add to cart/ }).click();
    await page.goto("/cart");
    await expect(page.getByText("About 750 g to 800 g after cutting, about 10 to 12 pieces")).toBeVisible();
    // The price is on the kilogram that was weighed: Rs 320 and Rs 20 for the cut.
    await expect(page.getByRole("button", { name: "Place order · ₹340" })).toBeVisible();
    await page.getByRole("button", { name: "More Rohu" }).click(); // 1.25 kg
    await expect(page.getByText("About 940 g to 1 kg after cutting, about 13 to 15 pieces")).toBeVisible();
    await page.getByRole("button", { name: "Less Rohu" }).click();
    await expect(page.getByText("About 750 g to 800 g after cutting, about 10 to 12 pieces")).toBeVisible();
    await noOverflow(page, "cart");
  });

  let orderId = "";
  await test.step("the order says it too, and goes on saying what the customer was told after the shop changes its word", async () => {
    await page.getByRole("button", { name: "Place order · ₹340" }).click();
    await page.waitForURL(/\/orders\/[0-9a-f-]{36}$/);
    await expect(page.getByText("About 750 g to 800 g after cutting, about 10 to 12 pieces")).toBeVisible();
    orderId = page.url().split("/").pop()!;
    // The shop changes what it says of the cut. The order was placed on the old word and keeps it.
    await call(owner, "PATCH", `/v1/vendor/items/${rohu.id}`, {
      cuts: [
        { code: "whole" },
        { code: "bengali_cut", surcharge_per_kg_paise: 2000, after_cut_percent: { min: 60, max: 65 } },
        { code: "curry_cut", surcharge_per_kg_paise: 2000, after_cut_percent: { min: 70, max: 75 } },
      ],
    });
    await page.reload();
    await expect(page.getByText("About 750 g to 800 g after cutting, about 10 to 12 pieces")).toBeVisible();
  });

  await test.step("the same in Hindi", async () => {
    await context.addCookies([{ name: "maach.lang", value: "hi", url: WEB }]);
    await page.goto(`/orders/${orderId}`);
    await expect(page.getByText("काटने के बाद लगभग 750 ग्राम से 800 ग्राम, लगभग 10 से 12 टुकड़े")).toBeVisible();
  });

  await test.step("no console errors", async () => {
    expect(errors.filter((e) => !/401|Failed to load resource/.test(e))).toEqual([]);
  });
});
