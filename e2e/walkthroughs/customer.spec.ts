// The customer's screens before any order: choosing where to deliver, the list
// of shops, a shop's page, search and Explore's filters, and the address book.
import { DELHI, GARIAHAT, PHONE, SALT_LAKE } from "../support/env";
import { expect, test } from "../support/fixtures";
import { asShown, changePlace, noOverflow, offers as offersOn, shopItems, signIn } from "../support/page";

test.use({ permissions: ["geolocation"], geolocation: DELHI });

test("a customer finds shops, searches, and keeps an address book", async ({ page, context, browser, newPerson }) => {
  const customer = newPerson();
  const shopCards = page.locator("section[aria-labelledby='nearby-heading'] li a[href^='/v/']");

  await test.step("a first visit asks where to deliver", async () => {
    await page.goto("/");
    await expect(page.getByRole("heading", { name: "Fresh fish from shops near you" })).toBeVisible();
    await expect(page.getByRole("button", { name: "Use my current location" })).toBeVisible();
    await expect(page.getByRole("button", { name: /Deliver to/ })).toHaveCount(0);
    await noOverflow(page, "first visit");
  });

  await test.step("picking Gariahat lists the two shops that deliver there, nearest first, with distance", async () => {
    await page.getByRole("button", { name: "Gariahat", exact: true }).click();
    await expect(page.getByRole("heading", { name: "Fish shops delivering to Gariahat" })).toBeVisible();
    await expect(shopCards.locator("h3")).toHaveText(["Gariahat Fish Centre", "Lake Market Machher Dokan"]);
    const lake = shopCards.nth(1);
    await expect(lake).toContainText("1.8 km", asShown);
    await expect(lake).toContainText("Open", asShown);
    await noOverflow(page, "nearby list");
  });

  await test.step("the chosen place survives a reload", async () => {
    await page.reload();
    await expect(page.getByRole("heading", { name: "Fish shops delivering to Gariahat" })).toBeVisible();
  });

  await test.step("a shop on holiday is listed as closed without a reopening time", async () => {
    await changePlace(page, "New Town");
    await expect(page.getByRole("heading", { name: "Fish shops delivering to New Town" })).toBeVisible();
    const holiday = shopCards.filter({ hasText: "New Town Fish Point" });
    await expect(holiday).toContainText("Closed", asShown);
    await expect(holiday).toContainText("Not taking orders at the moment", asShown);
  });

  await test.step("a served area nobody reaches says so", async () => {
    await changePlace(page, "Behala");
    await expect(page.getByRole("heading", { name: "No fish shops deliver here yet" })).toBeVisible();
  });

  await test.step("a device in Delhi is told MAACH is not there yet", async () => {
    await page.getByRole("button", { name: /Deliver to/ }).click();
    await page.getByRole("button", { name: "Use my current location" }).click();
    await expect(page.getByRole("heading", { name: "We are not there yet" })).toBeVisible();
    await expect(page.getByRole("button", { name: /Deliver to/ })).toContainText("Current location", asShown);
  });

  const items = shopItems(page);
  await test.step("the shop page shows its fish with Bengali names, prices per kg, cuts and hours", async () => {
    await changePlace(page, "Gariahat");
    await shopCards.first().click();
    await page.waitForURL("**/v/gariahat-fish-centre");
    await expect(page.getByRole("heading", { name: "Gariahat Fish Centre", level: 1 })).toBeVisible();
    await expect(items).toHaveCount(12);
    const ilish = items.filter({ hasText: "Ilish" }).first();
    await expect(ilish).toContainText("ইলিশ", asShown);
    await expect(ilish).toContainText(/₹1,800\s*\/kg/, asShown);
    await page.evaluate(() => document.fonts.ready);
    expect(
      await page.evaluate(() => [...document.fonts].some((f) => /bengali/i.test(f.family) && f.status === "loaded")),
      "Bengali font loaded",
    ).toBe(true);
    await page.getByText("Opening hours").click();
    await expect(page.locator("details table")).toContainText(/Sunday\s+\d+:\d+ [ap]m to/, asShown);
    await expect(page.getByRole("note"), "no does-not-deliver banner for a shop that delivers here").toHaveCount(0);
    await noOverflow(page, "shop page");
  });

  await test.step("a shop that does not reach the customer says so on its page", async () => {
    await page.goto("/v/howrah-machher-aarat");
    await expect(page.getByRole("heading", { name: "Howrah Machher Aarat", level: 1 })).toBeVisible();
    await expect(page.getByRole("note")).toContainText("does not deliver to Gariahat", asShown);
    await page.getByText("Opening hours").click();
    await expect(page.locator("details table")).toContainText(/Sunday\s+Closed/, asShown);
  });

  await test.step("an unknown shop link gets a plain not-found message", async () => {
    await page.goto("/v/no-such-shop");
    await expect(page.getByRole("heading", { name: "This shop is not on MAACH" })).toBeVisible();
  });

  const box = page.getByLabel("Search for a fish");
  const offers = offersOn(page);
  await test.step("one character is not searched", async () => {
    await page.goto("/");
    await page.getByRole("link", { name: /Search rohu/ }).click();
    await page.waitForURL("**/explore");
    await expect(offers.first()).toBeVisible();
    const everything = await offers.count();
    expect(everything, "explore opens on everything on sale").toBeGreaterThan(2);
    // The list follows the box a quarter of a second behind. A search for
    // one letter would be on its way well inside a second and a half.
    const searched = page
      .waitForRequest((r) => r.url().includes("/v1/search") && /[?&]q=/.test(r.url()), { timeout: 1500 })
      .then(() => true, () => false);
    await box.fill("h");
    expect(await searched, "one letter was sent to the API as a search").toBe(false);
    await expect(offers, "one letter leaves the list as it was").toHaveCount(everything);
    expect(page.url(), "one letter is not put in the address bar").not.toContain("q=");
  });

  await test.step("searching hilsha finds ilish at both shops in reach, each with its own price", async () => {
    await box.fill("hilsha");
    await expect(page.getByRole("heading", { name: "2 fresh choices" })).toBeVisible();
    await expect(offers).toHaveCount(2);
    await expect(offers.nth(0)).toContainText(/Ilish[\s\S]*Whole • 500 g[\s\S]*Gariahat Fish Centre[\s\S]*₹900/, asShown);
    await expect(offers.nth(1)).toContainText(/Ilish[\s\S]*Whole • 500 g[\s\S]*Lake Market Machher Dokan[\s\S]*₹855/, asShown);
    await expect(page).toHaveURL(/\/explore\?q=hilsha$/);
    await noOverflow(page, "explore");
  });

  await test.step("a search with no match says so", async () => {
    await box.fill("zzzz");
    await expect(page.getByText("No shop delivering to Gariahat has “zzzz” today.")).toBeVisible();
  });

  await test.step("explore narrows by water, kind and price, sorts by price, and the home screen links into each", async () => {
    await box.fill("");
    await page.getByRole("radio", { name: "River fish" }).click();
    await page.waitForURL("**/explore?habitat=river");
    await expect(page.getByRole("button", { name: "Remove River fish" })).toBeVisible();
    // The list is asked for again when the filter changes; it is right once every row is a river fish.
    await expect(async () => {
      // A row may open with its one label; the name is the first line that is not one.
      const riverFish = (await offers.allInnerTexts()).map((t) => t.split("\n").find((l) => !/^(best price|fresh today|new|\d+% off)$/i.test(l.trim())));
      expect(riverFish.length).toBeGreaterThan(0);
      expect(riverFish.filter((name) => !/^(Ilish|Pabda|Tangra|Aar|Boal|Chitol|Folui|Kajri|Bele)$/.test(name ?? "")), "only river fish").toEqual([]);
    }).toPass();

    // The sheet: prawns, cheapest first.
    await page.getByRole("button", { name: /open filters and sorting/ }).click();
    const sheet = page.getByRole("dialog");
    await sheet.getByRole("radio", { name: "Any", exact: true }).first().click();
    await sheet.getByRole("radio", { name: "Prawns" }).click();
    await sheet.getByLabel("Sort by").selectOption("price_asc");
    await sheet.getByRole("button", { name: "Show 2 fish" }).click();
    await expect(sheet).toHaveCount(0);
    await expect(page.getByRole("heading", { name: "2 fresh choices" })).toBeVisible();
    expect((await offers.allInnerTexts()).join(" | ")).toMatch(/Tiger Prawn[\s\S]*\|[\s\S]*Golda Chingri/);
    await expect(page).toHaveURL(/\/explore\?kind=prawn&sort=price_asc$/);
    await page.getByRole("button", { name: "Remove Prawns" }).click();
    await page.waitForURL("**/explore?sort=price_asc");
    await expect(offers.first()).toContainText(/best price[\s\S]*Rohu[\s\S]*₹304\/kg/i, asShown);

    // A price range, set from the keyboard: the top thumb down to ₹500.
    await page.getByRole("button", { name: /open filters and sorting/ }).click();
    await sheet.getByLabel("Highest price per kilogram").focus();
    for (let i = 0; i < 50; i++) await page.keyboard.press("ArrowLeft");
    await expect(sheet.getByText("₹100 – ₹500")).toBeVisible();
    await sheet.getByRole("button", { name: /^Show \d+ fish$/ }).click();
    await expect(sheet).toHaveCount(0);
    await page.waitForURL("**/explore?min=100&max=500&sort=price_asc");
    await expect(page.getByRole("button", { name: "Remove ₹100 – ₹500" })).toBeVisible();
    await expect(async () => {
      const perKg = (await offers.allInnerTexts()).map((t) => Number(t.match(/₹([\d,.]+)\/kg/)?.[1]?.replace(/,/g, "")));
      expect(perKg.length).toBeGreaterThan(0);
      expect(perKg.every((price, i) => price <= 500 && (i === 0 || price >= perKg[i - 1]!)), "within ₹500 and cheapest first: " + perKg).toBe(true);
    }).toPass();
    await page.getByRole("button", { name: "Clear all" }).click();

    await page.goto("/");
    await page.getByRole("link", { name: "Crab", exact: true }).click();
    await page.waitForURL("**/explore?kind=crab");
    await expect(page.getByRole("button", { name: "Remove Crab" })).toBeVisible();
    await page.goto("/");
    await page.getByRole("link", { name: "See all sea fish" }).click();
    await page.waitForURL("**/explore?habitat=sea");
    await expect(page.getByRole("radio", { name: "Sea fish" })).toHaveAttribute("aria-checked", "true");
  });

  await test.step("the address book asks for sign-in and comes back", async () => {
    await page.goto("/account/addresses");
    await page.waitForURL(/\/login\?next=%2Faccount%2Faddresses$/);
    await signIn(page, customer.national);
    await page.waitForURL("**/account/addresses");
    await expect(page.getByText("You have not saved an address yet")).toBeVisible();
  });

  const dialog = page.getByRole("dialog");
  const cards = page.locator("main ul > li");
  await test.step("the form checks its fields, and a pin in Delhi is refused by the API in plain words", async () => {
    await page.getByRole("button", { name: "Add an address" }).click();
    await dialog.getByRole("button", { name: "Save address" }).click();
    await expect(dialog.getByText("A flat or house number and street are required.")).toBeVisible();
    await expect(dialog.getByText("A PIN code is six digits.")).toBeVisible();
    await expect(dialog.getByText("Pin the address so the rider can find it.")).toBeVisible();
    await dialog.getByLabel("Flat or house, and street").fill("12 Rashbehari Avenue");
    await expect(dialog.getByText("A PIN code is six digits."), "editing clears the old messages").toHaveCount(0);
    await dialog.getByLabel("PIN code").fill("700019");
    await dialog.getByRole("button", { name: "Pin where I am now" }).click(); // the device is still in Delhi
    await expect(dialog.getByText("Pinned to where you are now.")).toBeVisible();
    await dialog.getByRole("button", { name: "Save address" }).click();
    await expect(dialog.getByText("MAACH does not deliver there yet.")).toBeVisible();
  });

  await test.step("the first address is saved and becomes the default", async () => {
    await context.setGeolocation(GARIAHAT);
    await dialog.getByRole("button", { name: "Pin again from here" }).click();
    await dialog.getByRole("button", { name: "Save address" }).click();
    await expect(dialog).toHaveCount(0);
    await expect(cards.filter({ hasText: "12 Rashbehari Avenue" })).toBeVisible();
    await expect(cards.first()).toContainText(/Home[\s\S]*Default/, asShown);
  });

  await test.step("a second address is added without taking the default", async () => {
    await context.setGeolocation(SALT_LAKE);
    await page.getByRole("button", { name: "Add an address" }).click();
    await dialog.getByLabel("Name").fill("Office");
    await dialog.getByLabel("Flat or house, and street").fill("DN 10, Sector V");
    await dialog.getByLabel("Landmark (optional)").fill("Opposite the bus stand");
    await dialog.getByLabel("PIN code").fill("700091");
    await dialog.getByRole("button", { name: "Pin where I am now" }).click();
    await expect(dialog.getByText("Pinned to where you are now.")).toBeVisible();
    await dialog.getByRole("button", { name: "Save address" }).click();
    await expect(dialog).toHaveCount(0);
    await expect(cards.filter({ hasText: "Office" })).toBeVisible();
    await expect(page.getByText("Default", { exact: true })).toHaveCount(1);
    expect(await cards.filter({ hasText: "Office" }).innerText()).not.toMatch(/Default\n/);
    await noOverflow(page, "address book");
  });

  await test.step("make default moves the default", async () => {
    await cards.filter({ hasText: "Office" }).getByRole("button", { name: "Make default" }).click();
    await expect(cards.filter({ hasText: "Office" }).getByText("Default", { exact: true })).toBeVisible();
    await expect(page.getByText("Default", { exact: true })).toHaveCount(1);
  });

  await test.step("an address can be renamed without pinning again", async () => {
    await cards.filter({ hasText: "Office" }).getByRole("button", { name: "Edit" }).click();
    await expect(dialog.getByText("This address already has a pin.")).toBeVisible();
    await dialog.getByLabel("Name").fill("Work");
    await dialog.getByRole("button", { name: "Save changes" }).click();
    await expect(dialog).toHaveCount(0);
    await expect(cards.filter({ hasText: "Work" })).toBeVisible();
  });

  await test.step("a signed-in customer with no place chosen starts from their default address, and the picker offers their addresses", async () => {
    await page.evaluate(() => window.localStorage.clear());
    await page.goto("/");
    await expect(page.getByRole("heading", { name: "Fish shops delivering to Work" })).toBeVisible();
    await expect(shopCards.locator("h3").filter({ hasText: "CK Market Fresh Fish" })).toBeVisible();
    await page.getByRole("button", { name: /Deliver to/ }).click();
    await expect(page.getByRole("dialog").getByRole("button", { name: /Home/ })).toBeVisible();
    await page.keyboard.press("Escape");
  });

  await test.step("removing the default promotes the other address and clears the place that pointed at it", async () => {
    await page.goto("/account/addresses");
    await cards.filter({ hasText: "Work" }).getByRole("button", { name: "Remove" }).click();
    await expect(dialog.getByRole("heading", { name: "Remove Work?" })).toBeVisible();
    await dialog.getByRole("button", { name: "Remove", exact: true }).click();
    await expect(dialog).toHaveCount(0);
    await expect(cards.filter({ hasText: "Work" })).toHaveCount(0);
    await expect(cards.first()).toContainText(/Home[\s\S]*Default/, asShown);
    expect(await page.evaluate(() => window.localStorage.getItem("maach.place"))).toBeNull();
  });

  await test.step("a refused location permission is explained, and the areas are still there to pick", async () => {
    const denied = await browser.newContext({ ...PHONE, permissions: [], geolocation: undefined });
    const p2 = await denied.newPage();
    await p2.goto("/");
    await p2.getByRole("button", { name: "Use my current location" }).click();
    await expect(p2.getByRole("alert").filter({ hasText: "Location access was turned down" })).toBeVisible();
    await denied.close();
  });
});
