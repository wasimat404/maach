// What keeps ordering dependable on a bad connection: an order that got no
// answer is sent again and made once; an order page whose live stream cannot
// get through still moves; and the rule for cancelling is said before and
// after it applies.
import { call, HOME_ADDRESS, tokenFor } from "../support/api";
import { OWNER_PHONE } from "../support/env";
import { expect, test } from "../support/fixtures";
import { consoleErrors, shopItems, signIn } from "../support/page";

test("an order survives a connection that drops, and its page a stream that cannot get through", async ({ page, newPerson }) => {
  const person = newPerson();
  const customer = await tokenFor(person.e164, "customer");
  await call(customer, "POST", "/v1/me/addresses", HOME_ADDRESS);
  const owner = await tokenFor(OWNER_PHONE, "vendor");
  const mine = async () => (await call(customer, "GET", "/v1/orders")).items as unknown[];
  const errors = consoleErrors(page);
  const placeOrder = page.getByRole("button", { name: /^Place order · ₹/ });

  // Sign in, and put a kilogram of katla in the cart from the shop's page.
  await page.goto("/login?next=%2Fv%2Fgariahat-fish-centre");
  await signIn(page, person.national);
  await page.waitForURL("**/v/gariahat-fish-centre");
  const fill = async () => {
    await page.goto("/v/gariahat-fish-centre");
    await shopItems(page).filter({ hasText: "Katla" }).first().getByRole("button", { name: /Add to cart/ }).click();
    await page.goto("/cart");
    await expect(placeOrder).toBeVisible();
  };

  await test.step("an order lost twice on the way is sent a third time by itself, under the same key, and is one order", async () => {
    await fill();
    const keys: (string | undefined)[] = [];
    let drop = 2;
    await page.route("**/v1/orders", async (route) => {
      const request = route.request();
      if (request.method() !== "POST") return route.continue();
      keys.push(request.headers()["idempotency-key"]);
      // The first two are lost on the way; nothing comes back.
      if (drop-- > 0) return route.abort("connectionreset");
      return route.continue();
    });
    await placeOrder.click();
    await page.waitForURL(/\/orders\/[0-9a-f-]{36}$/, { timeout: 20_000 });
    expect(keys, "sent three times").toHaveLength(3);
    expect(new Set(keys).size, "under one key").toBe(1);
    expect(await mine(), "and one order was made").toHaveLength(1);
    await page.unroute("**/v1/orders");
  });

  let orderId = "";
  await test.step("when the answer never comes the cart says so plainly, and pressing again lands on the order that was already made", async () => {
    // When it never gets through, the person is told what they are wondering, and pressing again is safe.
    await fill();
    const again: (string | undefined)[] = [];
    let through = false;
    await page.route("**/v1/orders", async (route) => {
      const request = route.request();
      if (request.method() !== "POST") return route.continue();
      again.push(request.headers()["idempotency-key"]);
      if (through) return route.continue();
      // The worst case: the API gets the order and makes it, and the answer is lost.
      if (again.length === 1) {
        await fetch(request.url(), { method: "POST", headers: request.headers(), body: request.postData() });
      }
      return route.abort("connectionreset");
    });
    await placeOrder.click();
    await expect(page.getByText("We could not tell whether your order went through. Press the button again: it will not be placed twice.")).toBeVisible({ timeout: 20_000 });
    expect(again).toHaveLength(3);
    expect(await mine(), "the order was in fact made, once").toHaveLength(2);
    through = true;
    await placeOrder.click();
    await page.waitForURL(/\/orders\/[0-9a-f-]{36}$/);
    expect(new Set(again).size, "every attempt carried the one key").toBe(1);
    expect(await mine(), "pressing again did not order twice").toHaveLength(2);
    await page.unroute("**/v1/orders");
    orderId = page.url().split("/").pop()!;
  });

  await test.step("an order that can still be cancelled says until when", async () => {
    await expect(page.getByRole("button", { name: "Cancel order" })).toBeVisible();
    await expect(page.getByText("You can cancel until the shop starts preparing your fish. You pay nothing if you do.")).toBeVisible();
  });

  await test.step("with the live stream blocked, the order page still follows the shop's steps by asking plainly", async () => {
    await page.route("**/v1/orders/*/events**", (route) => route.abort());
    await page.reload();
    await expect(page.getByRole("button", { name: "Cancel order" })).toBeVisible();
    await call(owner, "POST", `/v1/vendor/orders/${orderId}/accept`);
    await expect(page.getByRole("heading", { name: "Accepted" })).toBeVisible({ timeout: 45_000 });
    await call(owner, "POST", `/v1/vendor/orders/${orderId}/preparing`);
    await expect(page.getByRole("heading", { name: "Being prepared" })).toBeVisible({ timeout: 45_000 });
  });

  await test.step("once the shop has started, the order says it can no longer be cancelled, and what to do", async () => {
    await expect(page.getByRole("button", { name: "Cancel order" })).toHaveCount(0);
    await expect(
      page.getByText("Gariahat Fish Centre has started on your fish, so this order can no longer be cancelled here. Call the shop if something is wrong."),
    ).toBeVisible();
  });

  await test.step("when the stream can be reached again the page goes back to it", async () => {
    await page.unroute("**/v1/orders/*/events**");
    await page.waitForRequest((r) => r.url().includes(`/v1/orders/${orderId}/events`), { timeout: 30_000 });
    await call(owner, "POST", `/v1/vendor/orders/${orderId}/ready`);
    await expect(page.getByRole("heading", { name: "Ready" })).toBeVisible({ timeout: 20_000 });
  });

  await test.step("a delivered order says nothing of cancelling", async () => {
    for (const step of ["out-for-delivery", "delivered"]) await call(owner, "POST", `/v1/vendor/orders/${orderId}/${step}`);
    await expect(page.getByRole("heading", { name: "Delivered" })).toBeVisible({ timeout: 20_000 });
    await expect(page.getByText(/can no longer be cancelled/)).toHaveCount(0);
  });

  await test.step("no console errors beyond the failures this check caused on purpose", async () => {
    expect(errors.filter((e) => !/401|Failed to load resource|net::ERR|Failed to fetch/.test(e))).toEqual([]);
  });
});
