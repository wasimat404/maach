// The core journey on a cheap phone with a poor signal: open the home screen,
// search for a fish, open a shop, add to the cart, place a cash order and see
// it on the order screen. The processor is slowed four times and the network
// held to what slow 3G gives.
//
// It asserts that the journey can be completed and that nothing errors on the
// way. It measures how long two waits take and writes them down; it does not
// judge them. What is acceptable is for people to decide from the numbers.
import { mkdirSync, writeFileSync } from "node:fs";
import path from "node:path";
import { call, HOME_ADDRESS, tokenFor } from "../support/api";
import { expect, test } from "../support/fixtures";
import { consoleErrors, offers, shopItems, signIn } from "../support/page";

const CPU_SLOWDOWN = 4;
// Slow 3G as browsers' own developer tools define it.
const NETWORK = { offline: false, latency: 400, downloadThroughput: (400 * 1000) / 8, uploadThroughput: (400 * 1000) / 8 };

const TIMINGS_FILE = path.join(import.meta.dirname, "..", "results", "low-end-timings.json");

test("a customer on a slow phone and a slow network can find a fish and order it", async ({ page, context, newPerson }, testInfo) => {
  const person = newPerson();
  // The address is saved beforehand, off the phone: typing one in is not part of this journey.
  const customer = await tokenFor(person.e164, "customer");
  await call(customer, "POST", "/v1/me/addresses", HOME_ADDRESS);

  const device = await context.newCDPSession(page);
  await device.send("Network.enable");
  await device.send("Network.emulateNetworkConditions", NETWORK);
  await device.send("Emulation.setCPUThrottlingRate", { rate: CPU_SLOWDOWN });

  const errors = consoleErrors(page);
  const timings: Record<string, number> = {};
  const since = (start: number) => Date.now() - start;

  await test.step("the home screen opens and shows fish", async () => {
    const opened = Date.now();
    await page.goto("/");
    await page.getByRole("button", { name: "Gariahat", exact: true }).click();
    timings.open_home_to_area_chosen_ms = since(opened);
    await expect(page.locator("section[aria-labelledby='picks-heading'] li").first()).toBeVisible();
    timings.open_home_to_first_fish_tile_ms = since(opened);
    timings.area_chosen_to_first_fish_tile_ms = timings.open_home_to_first_fish_tile_ms - timings.open_home_to_area_chosen_ms;
  });

  await test.step("a search for rohu finds it at the shops in reach", async () => {
    await page.getByRole("link", { name: /Search rohu/ }).click();
    await page.waitForURL("**/explore");
    const typed = Date.now();
    await page.getByLabel("Search for a fish").fill("rohu");
    await expect(page.getByRole("heading", { name: "2 fresh choices" })).toBeVisible();
    timings.search_typed_to_results_ms = since(typed);
  });

  await test.step("the shop's page opens from the search, and its rohu goes into the cart", async () => {
    await offers(page).filter({ hasText: "Gariahat Fish Centre" }).first().getByRole("link").first().click();
    await page.waitForURL("**/v/gariahat-fish-centre");
    await expect(page.getByRole("heading", { name: "Gariahat Fish Centre", level: 1 })).toBeVisible();
    const rohu = shopItems(page).filter({ has: page.getByRole("heading", { name: "Rohu", exact: true }) });
    await rohu.getByRole("button", { name: "Add to cart" }).click();
    await page.getByRole("link", { name: /1 item from Gariahat Fish Centre/ }).click();
    await page.waitForURL("**/cart");
  });

  await test.step("the cart asks for sign-in, then prices the order", async () => {
    await page.getByRole("link", { name: "Sign in to order" }).click();
    await signIn(page, person.national);
    await page.waitForURL("**/cart");
    await expect(page.getByRole("button", { name: "Place order · ₹160" })).toBeVisible();
  });

  await test.step("a cash order is placed and is on the order screen", async () => {
    const pressed = Date.now();
    await page.getByRole("button", { name: "Place order · ₹160" }).click();
    await page.waitForURL(/\/orders\/[0-9a-f-]{36}$/);
    timings.place_order_to_order_screen_ms = since(pressed);
    await expect(page.getByRole("heading", { name: "Waiting for the shop", level: 2 })).toBeVisible();
    timings.place_order_to_confirmation_ms = since(pressed);
    await expect(page.getByText("Pay ₹160 in cash when it arrives.")).toBeVisible();
    await expect(page.locator("main")).toContainText("Rohu, 500 g · Whole");
  });

  await test.step("nothing errored on the way", async () => {
    // A visitor who is not signed in is told so by the API with a 401, which the browser logs.
    expect(errors.filter((e) => !/401|Failed to load resource/.test(e))).toEqual([]);
  });

  const record = {
    measured_at: new Date().toISOString(),
    device: { viewport: page.viewportSize(), cpu_slowdown: CPU_SLOWDOWN, network: { latency_ms: NETWORK.latency, download_kbit_s: 400, upload_kbit_s: 400 } },
    timings_ms: timings,
  };
  mkdirSync(path.dirname(TIMINGS_FILE), { recursive: true });
  writeFileSync(TIMINGS_FILE, JSON.stringify(record, null, 2) + "\n");
  await testInfo.attach("low-end-timings.json", { path: TIMINGS_FILE, contentType: "application/json" });
});
