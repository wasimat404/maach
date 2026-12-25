// Ordering, from the cart to the door: a customer fills a cart at Gariahat
// Fish Centre and orders; the shop's part is played through the API while the
// customer's page follows it live; then cancelling, a decline, the order
// history, a signed-out visitor's cart, and the admin's view of the order.
import { call, tokenFor } from "../support/api";
import { ADMIN_PHONE, GARIAHAT, OWNER_PHONE, PHONE } from "../support/env";
import { expect, test } from "../support/fixtures";
import { asShown, noOverflow, shopItems, signIn } from "../support/page";

test.use({ permissions: ["geolocation"], geolocation: GARIAHAT });

test("an order is placed, followed live, cancelled, declined and found again", async ({ page, browser, newPerson }) => {
  const customer = newPerson();
  const vendor = await tokenFor(OWNER_PHONE, "vendor");
  const storeDoes = (orderId: string, action: string, body?: unknown) => call(vendor, "POST", `/v1/vendor/orders/${orderId}/${action}`, body);
  const dialog = page.getByRole("dialog");
  const item = (name: string) => shopItems(page).filter({ has: page.getByRole("heading", { name, exact: true }) });
  const orderOnScreen = async () => {
    await page.waitForURL(/\/orders\/[0-9a-f-]{36}$/);
    const id = page.url().split("/").pop()!;
    await expect(page.locator("header")).toContainText(/Order FC-\d+/, asShown);
    const number = (await page.locator("header").innerText()).match(/FC-\d+/)![0];
    return { id, number };
  };

  await test.step("a new customer signs in and saves a home address", async () => {
    await page.goto("/account/addresses");
    await page.waitForURL(/\/login/);
    await signIn(page, customer.national);
    await page.waitForURL("**/account/addresses");
    await page.getByRole("button", { name: "Add an address" }).click();
    await dialog.getByLabel("Flat or house, and street").fill("12 Hindustan Park");
    await dialog.getByLabel("PIN code").fill("700029");
    await dialog.getByRole("button", { name: "Pin where I am now" }).click();
    await expect(dialog.getByText("Pinned to where you are now.")).toBeVisible();
    await dialog.getByRole("button", { name: "Save address" }).click();
    await expect(dialog).toHaveCount(0);
  });

  await test.step("cut and weight are chosen on the shop page, and the cart bar counts the lines", async () => {
    await page.goto("/");
    await expect(page.getByRole("heading", { name: "Fish shops delivering to Home" })).toBeVisible();
    await page.locator("section[aria-labelledby='nearby-heading']").getByRole("link", { name: /Gariahat Fish Centre/ }).click();
    await expect(page.getByRole("heading", { name: "Gariahat Fish Centre", level: 1 })).toBeVisible();
    await expect(page.getByRole("link", { name: /View cart/ }), "no cart bar while the cart is empty").toHaveCount(0);

    const rohu = item("Rohu");
    await rohu.getByRole("radio", { name: /Bengali cut/ }).click();
    await rohu.getByRole("button", { name: "More Rohu" }).click(); // 500 g -> 750 g
    await expect(rohu.getByRole("status")).toHaveText("750 g");
    await expect(rohu.getByRole("button", { name: "Less Rohu" })).toBeEnabled();
    await rohu.getByRole("button", { name: "Add to cart" }).click();
    await expect(rohu.getByText("750 g in your cart")).toBeVisible();
    const ilish = item("Ilish");
    await expect(ilish.getByRole("button", { name: "Less Ilish" }), "cannot go below the minimum").toBeDisabled();
    await ilish.getByRole("button", { name: "Add to cart" }).click();
    await expect(page.getByRole("link", { name: /2 items from Gariahat Fish Centre/ })).toBeVisible();
    await noOverflow(page, "shop page with cart bar");
  });

  await test.step("adding from a second shop asks before emptying the cart", async () => {
    await page.goto("/v/lake-market-machher-dokan");
    await expect(page.getByRole("heading", { name: "Lake Market Machher Dokan", level: 1 })).toBeVisible();
    await item("Rohu").getByRole("button", { name: "Add to cart" }).click();
    await expect(dialog.getByRole("heading", { name: "Start a new cart?" })).toBeVisible();
    await expect(dialog).toContainText("fish from Gariahat Fish Centre", asShown);
    await dialog.getByRole("button", { name: "Keep my cart" }).click();
    await expect(page.getByRole("link", { name: /2 items from Gariahat Fish Centre/ })).toBeVisible();
  });

  await test.step("the cart shows the server's prices: fish, cutting, delivery and total", async () => {
    await page.getByRole("link", { name: /items? from Gariahat Fish Centre/ }).click();
    await page.waitForURL("**/cart");
    // 750 g rohu at 320 + 20 cutting = 240 + 15; 500 g whole ilish at 1800 = 900.
    await expect(page.getByRole("button", { name: "Place order · ₹1,155" })).toBeVisible();
    const totals = page.locator("dl");
    await expect(totals).toContainText(/Fish\s+₹1,140/, asShown);
    await expect(totals).toContainText(/Cutting\s+₹15/, asShown);
    await expect(totals).toContainText(/Delivery\s+Free/, asShown);
    await expect(page.getByLabel("Deliver to")).not.toHaveValue("");
    await noOverflow(page, "cart");
  });

  await test.step("changing a weight reprices the cart", async () => {
    await page.getByRole("button", { name: "More Rohu" }).click(); // 1 kg: 320 + 20
    await expect(page.getByRole("button", { name: "Place order · ₹1,240" })).toBeVisible();
  });

  await test.step("asking for more than the shop has is explained on the line, and blocks the order", async () => {
    for (let i = 0; i < 23; i++) await page.getByRole("button", { name: "More Ilish" }).click(); // 6.25 kg of the 6 kg in stock
    await expect(page.getByText(/Ilish has only .* left\./)).toBeVisible();
    await expect(page.getByRole("button", { name: /Place order/ })).toBeDisabled();
    for (let i = 0; i < 23; i++) await page.getByRole("button", { name: "Less Ilish" }).click();
    await expect(page.getByRole("button", { name: "Place order · ₹1,240" })).toBeVisible();
  });

  let first: { id: string; number: string };
  await test.step("placing the order lands on its page: waiting for the shop, cash due, cart emptied", async () => {
    await page.getByLabel("Note for the shop (optional)").fill("Medium pieces, please");
    await page.getByRole("button", { name: "Place order · ₹1,240" }).click();
    first = await orderOnScreen();
    await expect(page.getByRole("heading", { name: "Waiting for the shop", level: 2 })).toBeVisible();
    await expect(page.getByText("Pay ₹1,240 in cash when it arrives.")).toBeVisible();
    await expect(page.locator("main")).toContainText(/Rohu, 1 kg · Bengali cut[\s\S]*Ilish, 500 g · Whole/, asShown);
    expect(await page.evaluate(() => window.localStorage.getItem("maach.cart")), "the cart is emptied by ordering").toBeNull();
    await noOverflow(page, "order page");
  });

  await test.step("each step the store takes shows on the open page within moments, through to delivered and paid", async () => {
    const steps = [["accept", "Accepted"], ["preparing", "Being prepared"], ["ready", "Ready"], ["out-for-delivery", "On its way"]] as const;
    for (const [action, heading] of steps) {
      await storeDoes(first.id, action);
      await expect(page.getByRole("heading", { name: heading, level: 2 })).toBeVisible({ timeout: 5000 });
    }
    await expect(page.getByRole("button", { name: "Cancel order" }), "too late to cancel once it is being prepared").toHaveCount(0);
    await storeDoes(first.id, "delivered");
    await expect(page.getByRole("heading", { name: "Delivered", level: 2 })).toBeVisible({ timeout: 5000 });
    await expect(page.getByText("Paid in cash on delivery.")).toBeVisible();
    await expect(page.locator("ol > li[aria-current='step']")).toContainText("Delivered", asShown);
  });

  let second: { id: string; number: string };
  await test.step("a customer can cancel an order the shop has not started on", async () => {
    await page.goto("/v/gariahat-fish-centre");
    await item("Katla").getByRole("button", { name: "Add to cart" }).click();
    await page.getByRole("link", { name: /items? from Gariahat Fish Centre/ }).click();
    await page.getByRole("button", { name: /Place order · / }).click();
    second = await orderOnScreen();
    await page.getByRole("button", { name: "Cancel order" }).click();
    await dialog.getByRole("button", { name: "Cancel order" }).click();
    await expect(page.getByRole("heading", { name: "Cancelled", level: 2 })).toBeVisible();
    await expect(page.getByText("You cancelled this order. You have not been charged.")).toBeVisible();
  });

  let third: { id: string; number: string };
  await test.step("a decline shows at once, with the shop's reason", async () => {
    await page.goto("/v/gariahat-fish-centre");
    await item("Katla").getByRole("button", { name: "Add to cart" }).click();
    await page.getByRole("link", { name: /items? from Gariahat Fish Centre/ }).click();
    await page.getByRole("button", { name: /Place order · / }).click();
    third = await orderOnScreen();
    await expect(page.getByRole("heading", { name: "Waiting for the shop", level: 2 })).toBeVisible();
    await storeDoes(third.id, "decline", { reason: "The katla did not come in today" });
    await expect(page.getByRole("heading", { name: "Declined", level: 2 })).toBeVisible({ timeout: 5000 });
    await expect(page.getByText("The shop could not take this order: The katla did not come in today. You have not been charged.")).toBeVisible();
  });

  await test.step("the order list shows all three, newest first, each with its status", async () => {
    await page.goto("/orders");
    const rows = page.locator("main ul > li");
    await expect(rows).toHaveCount(3);
    await expect(rows.nth(0)).toContainText(/declined/i, asShown);
    await expect(rows.nth(1)).toContainText(/cancelled/i, asShown);
    await expect(rows.nth(2)).toContainText(/delivered[\s\S]*Rohu \+ Ilish[\s\S]*2 items • ₹1,240/i, asShown);
    await expect(page.getByText("3 orders")).toBeVisible();
    await noOverflow(page, "order list");
    await page.getByRole("radio", { name: "Delivered" }).click();
    await expect(page.getByText("1 order", { exact: true })).toBeVisible();
    await page.getByRole("radio", { name: "Ongoing" }).click();
    await expect(page.getByText("No ongoing orders.")).toBeVisible();
    await page.getByRole("radio", { name: "All Orders" }).click();
    await expect(page.getByText("3 orders")).toBeVisible();
    await page.getByLabel("Search your orders").fill("ilish");
    await expect(page.getByText("1 order", { exact: true })).toBeVisible();
    await expect(rows.first()).toContainText("Rohu + Ilish", asShown);
    await page.getByLabel("Search your orders").fill("shark");
    await expect(page.getByText("No order matches “shark”.")).toBeVisible();
    await page.getByLabel("Search your orders").fill("");
    await expect(page.getByText("3 orders")).toBeVisible();
  });

  await test.step("a visitor can fill a cart and is asked to sign in to order it", async () => {
    const visitor = await browser.newContext({ ...PHONE, permissions: [], geolocation: undefined });
    const p2 = await visitor.newPage();
    await p2.goto("/");
    await p2.getByRole("button", { name: "Gariahat", exact: true }).click();
    await p2.locator("section[aria-labelledby='nearby-heading']").getByRole("link", { name: /Gariahat Fish Centre/ }).click();
    await shopItems(p2).first().getByRole("button", { name: "Add to cart" }).click();
    await p2.getByRole("link", { name: /items? from Gariahat Fish Centre/ }).click();
    await expect(p2.getByRole("link", { name: "Sign in to order" })).toBeVisible();
    await expect(p2.getByRole("button", { name: /Place order/ })).toHaveCount(0);
    await visitor.close();
  });

  await test.step("the admin sees every order, filters by status, and reads an order's history", async () => {
    const desk = await browser.newContext({ viewport: { width: 1280, height: 900 }, deviceScaleFactor: 2, permissions: [], geolocation: undefined });
    const p3 = await desk.newPage();
    await p3.goto("/admin/orders");
    await p3.waitForURL(/\/login/);
    await signIn(p3, ADMIN_PHONE.slice(3));
    await p3.waitForURL("**/admin/orders");
    await expect(p3.getByRole("heading", { name: "Orders", level: 1 })).toBeVisible();
    await expect(p3.getByRole("link", { name: "Orders" })).toHaveAttribute("aria-current", "page");
    const rows = p3.locator("tbody tr");
    await expect(rows.filter({ hasText: third.number })).toBeVisible();
    await p3.getByRole("button", { name: "Delivered", exact: true }).click();
    // Of this customer's three orders, the one that was delivered is left.
    await expect(rows.filter({ hasText: third.number })).toHaveCount(0);
    await expect(rows.filter({ hasText: second.number })).toHaveCount(0);
    const delivered = rows.filter({ hasText: first.number });
    await expect(delivered).toContainText("Delivered", asShown);
    await delivered.getByRole("button").click();
    const detail = p3.getByRole("dialog");
    await expect(detail.getByText("Medium pieces, please")).toBeVisible();
    await expect(detail).toContainText(/History[\s\S]*Waiting for the shop · by customer[\s\S]*Delivered · by vendor/, asShown);
    await expect(detail.getByLabel("Cancel this order"), "a delivered order cannot be cancelled").toHaveCount(0);
    await desk.close();
  });
});
