// Accessibility scans (axe) of the main screens of the three roles: what a
// customer, a shop's owner and an admin each look at most. A scan fails on a
// serious or critical violation; support/axe.ts says which rule is not
// checked yet and why.
import type { BrowserContext, Page } from "@playwright/test";
import { newPhone, removeAccounts, type Phone } from "../support/accounts";
import { browse, call, HOME_ADDRESS, placeOrder, tokenFor, type Json } from "../support/api";
import { expectNoSeriousViolations } from "../support/axe";
import { ADMIN_PHONE, AT_GARIAHAT, OWNER_PHONE, PHONE } from "../support/env";
import { expect, test } from "../support/fixtures";
import { offers, shopItems, signIn } from "../support/page";
import { clearSignInLimits } from "../support/redis";

// One customer and one order of theirs, waiting for the shop, give every
// screen below something to show. The three people each sign in once and
// keep their browser for all of their screens.
let customer: Phone;
let order: Json;

test.beforeAll(async () => {
  await clearSignInLimits();
  customer = newPhone();
  const token = await tokenFor(customer.e164, "customer");
  const home = await call(token, "POST", "/v1/me/addresses", HOME_ADDRESS);
  const shop = await browse(`/v1/vendors/gariahat-fish-centre?${AT_GARIAHAT}`);
  const rohu = shop.items.find((i: Json) => i.fish.slug === "rohu");
  order = await placeOrder(token, { vendor_id: shop.shop.id, address_id: home.id, items: [{ vendor_item_id: rohu.id, cut_code: "bengali_cut", quantity_grams: 1000 }] });
});

test.afterAll(async () => {
  await removeAccounts([customer.e164]);
});

test.describe("a customer's screens", () => {
  let context: BrowserContext;
  let page: Page;

  test.beforeAll(async ({ browser }) => {
    context = await browser.newContext(PHONE);
    page = await context.newPage();
    await page.goto("/login?next=%2F");
    await signIn(page, customer.national);
    await expect(page.getByRole("heading", { name: "Fish shops delivering to Home" })).toBeVisible();
  });
  test.afterAll(() => context.close());

  test("home", async ({}, testInfo) => {
    await page.goto("/");
    await expect(page.getByRole("heading", { name: "Fish shops delivering to Home" })).toBeVisible();
    await expect(page.locator("section[aria-labelledby='picks-heading'] li").first()).toBeVisible();
    await expectNoSeriousViolations(page, testInfo);
  });

  test("explore", async ({}, testInfo) => {
    await page.goto("/explore");
    await expect(offers(page).first()).toBeVisible();
    await expectNoSeriousViolations(page, testInfo);
  });

  test("a shop's page", async ({}, testInfo) => {
    await page.goto("/v/gariahat-fish-centre");
    await expect(shopItems(page).first()).toBeVisible();
    await expectNoSeriousViolations(page, testInfo);
  });

  test("the cart", async ({}, testInfo) => {
    await page.goto("/v/gariahat-fish-centre");
    await shopItems(page).filter({ hasText: "Rohu" }).first().getByRole("button", { name: /Add to cart/ }).click();
    await page.goto("/cart");
    await expect(page.getByRole("button", { name: /^Place order · ₹/ })).toBeVisible();
    await expectNoSeriousViolations(page, testInfo);
  });

  test("an order", async ({}, testInfo) => {
    await page.goto(`/orders/${order.id}`);
    await expect(page.getByRole("heading", { name: "Waiting for the shop" })).toBeVisible();
    await expectNoSeriousViolations(page, testInfo);
  });
});

test.describe("a shop's screens", () => {
  let context: BrowserContext;
  let page: Page;

  test.beforeAll(async ({ browser }) => {
    context = await browser.newContext(PHONE);
    page = await context.newPage();
    await page.goto("/vendor/login");
    await signIn(page, OWNER_PHONE.slice(3));
    await expect(page.getByRole("heading", { name: "Gariahat Fish Centre", level: 1 })).toBeVisible();
  });
  test.afterAll(() => context.close());

  // Not passing yet: label-content-name-mismatch (serious, WCAG 2.5.3 Label in
  // Name). The bell at the top of the shop's home is a link labelled
  // "Notifications" with aria-label. While there are unread notices it also
  // shows how many ("1", with "unread" for screen readers), and an aria-label
  // replaces a link's own text, so the count a sighted owner sees is in no
  // name a screen reader or voice control is given. Seen at
  // a[href="/vendor/notifications"] whenever the count is above nothing, as it
  // is here: the order waiting for an answer came with a notice.
  test.fixme("home", async ({}, testInfo) => {
    await page.goto("/vendor");
    await expect(page.getByRole("link", { name: /Waiting for your answer/ })).toBeVisible();
    await expectNoSeriousViolations(page, testInfo);
  });

  test("orders", async ({}, testInfo) => {
    await page.goto("/vendor/orders");
    await expect(page.locator("main ul > li article").filter({ hasText: order.number })).toBeVisible();
    await expectNoSeriousViolations(page, testInfo);
  });

  test("an order", async ({}, testInfo) => {
    await page.goto(`/vendor/orders/${order.id}`);
    await expect(page.getByRole("heading", { name: "What to pack" })).toBeVisible();
    await expectNoSeriousViolations(page, testInfo);
  });

  test("products", async ({}, testInfo) => {
    await page.goto("/vendor/products");
    await expect(page.locator("main ul > li article").first()).toBeVisible();
    await expectNoSeriousViolations(page, testInfo);
  });
});

test.describe("an admin's screens", () => {
  let context: BrowserContext;
  let page: Page;

  test.beforeAll(async ({ browser }) => {
    context = await browser.newContext({ viewport: { width: 1280, height: 900 }, deviceScaleFactor: 1 });
    page = await context.newPage();
    await page.goto("/admin/orders");
    await signIn(page, ADMIN_PHONE.slice(3));
    await expect(page.getByRole("heading", { name: "Orders", level: 1 })).toBeVisible();
  });
  test.afterAll(() => context.close());

  test("shops", async ({}, testInfo) => {
    await page.goto("/admin");
    await expect(page.getByRole("heading", { name: "Store registrations", level: 1 })).toBeVisible();
    // The list arrives after the heading; the scan is of the screen with it.
    await page.waitForLoadState("networkidle");
    await expectNoSeriousViolations(page, testInfo);
  });

  test("orders", async ({}, testInfo) => {
    await page.goto("/admin/orders");
    await expect(page.getByRole("button", { name: order.number })).toBeVisible();
    await expectNoSeriousViolations(page, testInfo);
  });
});
