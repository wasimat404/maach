// What makes MAACH feel quick and dependable: a screen seen before comes back
// at once, a list survives a refresh that fails, a dropped connection gets a
// page of our own, the app can go on a home screen, and pictures travel in a
// modern format.
import { WEB } from "../support/env";
import { expect, test } from "../support/fixtures";
import { consoleErrors, offers, shopItems, signIn } from "../support/page";

test("screens come back at once, survive a failed refresh, and work as an installed app", async ({ page, context, newPerson }) => {
  const errors = consoleErrors(page);
  const tiles = page.locator("section[aria-labelledby='picks-heading'] li");
  const shops = page.locator("section[aria-labelledby='nearby-heading'] li");
  const rows = offers(page);
  const items = shopItems(page);
  // A skeleton, or the line a screen reader is given while one shows, is on the page.
  const waiting = () => page.evaluate(() => document.querySelectorAll(".skeleton").length > 0);
  /** Lets the page draw whatever it was about to. */
  const painted = () => page.evaluate(() => new Promise<void>((done) => requestAnimationFrame(() => requestAnimationFrame(() => done()))));

  let tilesFirst = 0;
  await test.step("the home screen comes back at once, with what it showed before, and is refreshed behind it", async () => {
    await page.goto("/");
    await page.getByRole("button", { name: "Gariahat", exact: true }).click();
    await expect(tiles.first()).toBeVisible();
    await expect(shops.first()).toBeVisible();
    tilesFirst = await tiles.count();

    // Into a shop by a link on the page (a client-side move, as a tap is), then back.
    await shops.first().locator("a").click();
    await page.waitForURL("**/v/gariahat-fish-centre");
    await expect(items.first()).toBeVisible();
    const asked = page.waitForRequest((r) => r.url().includes("/v1/search?"), { timeout: 5000 });
    await page.goBack();
    // At once: no grey boxes, the tiles and the shops already there.
    await page.waitForFunction(() => location.pathname === "/");
    expect(await waiting(), "the home screen came back with a skeleton").toBe(false);
    expect(await tiles.count()).toBe(tilesFirst);
    expect(await shops.count()).toBeGreaterThan(0);
    // And it was still asked for again, behind what is shown.
    await asked;
  });

  await test.step("so does a shop that was opened before", async () => {
    await shops.first().locator("a").click();
    await page.waitForURL("**/v/gariahat-fish-centre");
    expect(await waiting(), "a shop seen a moment ago opened on a skeleton").toBe(false);
    expect(await items.count()).toBeGreaterThanOrEqual(12);
  });

  await test.step("a filter chosen before shows its list at once", async () => {
    // By the tab bar, as a person would: a typed address is a new page, and a new page remembers nothing.
    await page.goBack();
    await page.getByRole("link", { name: "Explore", exact: true }).click();
    await page.waitForURL("**/explore");
    await expect(rows.first()).toBeVisible();
    const everything = await rows.count();
    await page.getByRole("radio", { name: "River fish" }).click();
    await expect.poll(() => rows.count()).toBeLessThan(everything);
    // The list for "all fish" was seen a moment ago. With the API held off, it can only come from memory.
    await page.route("**/v1/search?**", (route) => route.abort());
    await page.getByRole("radio", { name: "All fish" }).click();
    await expect(rows).toHaveCount(everything, { timeout: 2000 });
    expect(await waiting()).toBe(false);
    await page.unroute("**/v1/search?**");
  });

  await test.step("with the API out of reach, a screen seen before keeps what it had and shows no error", async () => {
    await page.route("**/v1/search?**", (route) => route.abort());
    await page.route("**/v1/vendors?**", (route) => route.abort());
    // Both lists of the home screen are asked for again when it is opened, and both attempts fail.
    const failed = Promise.all([
      page.waitForEvent("requestfailed", (r) => r.url().includes("/v1/search?")),
      page.waitForEvent("requestfailed", (r) => r.url().includes("/v1/vendors?")),
    ]);
    await page.getByRole("link", { name: "Home", exact: true }).first().click();
    await page.waitForURL(WEB + "/");
    await failed;
    await painted();
    expect(await tiles.count(), "the tiles went when the API could not be reached").toBe(tilesFirst);
    expect(await shops.count(), "the shops went when the API could not be reached").toBeGreaterThan(0);
    // Within the screen itself: Next keeps an announcer of its own, outside it, that is also an "alert".
    expect(await page.locator("main [role='alert']").count(), "an error took the place of a list that was there").toBe(0);
    await page.unroute("**/v1/search?**");
    await page.unroute("**/v1/vendors?**");
  });

  await test.step("a screen never seen before still says when it cannot be loaded", async () => {
    // A place never looked at has nothing to fall back on, and says so honestly.
    await page.route("**/v1/search?**", (route) => route.abort());
    await page.getByRole("button", { name: /Deliver to/ }).click();
    await page.getByRole("dialog").getByRole("button", { name: "Howrah", exact: true }).click();
    await expect(page.locator("main [role='alert']").first()).toBeVisible();
    await page.unroute("**/v1/search?**");
  });

  await test.step("with no connection a page of our own says so in three languages, and Try again brings the app back", async () => {
    await page.goto("/");
    await page.evaluate(async () => {
      await navigator.serviceWorker.ready;
    });
    // The worker takes over pages opened after it is ready; this is the next one.
    await page.goto("/explore");
    expect(await page.evaluate(() => navigator.serviceWorker.controller !== null), "the service worker is in charge of the page").toBe(true);
    await context.setOffline(true);
    await page.goto("/orders").catch(() => undefined);
    await expect(page.getByRole("heading", { name: "You are offline" })).toBeVisible();
    await expect(page.locator("body")).toContainText("অফলাইনে");
    await expect(page.locator("body")).toContainText("ऑफ़लाइन");
    await context.setOffline(false);
    await page.getByRole("link", { name: /Try again/ }).click();
    await page.waitForURL(WEB + "/");
    await expect(page.getByRole("button", { name: /Deliver to/ })).toBeVisible();
  });

  await test.step("the app has a manifest, icons in the sizes a phone asks for, and a maskable one", async () => {
    const manifest = (await (await fetch(WEB + "/manifest.webmanifest")).json()) as { display: string; start_url: string; icons: { sizes: string; purpose?: string; src: string }[] };
    expect(manifest.display).toBe("standalone");
    expect(manifest.start_url).toBe("/");
    expect(manifest.icons.some((i) => i.sizes === "192x192") && manifest.icons.some((i) => i.sizes === "512x512") && manifest.icons.some((i) => i.purpose === "maskable")).toBe(true);
    for (const icon of manifest.icons) {
      const res = await fetch(WEB + icon.src);
      expect(res.status, icon.src).toBe(200);
      expect(res.headers.get("content-type")).toBe("image/png");
    }
    await expect(page.locator("link[rel='manifest']")).toHaveCount(1);
    await expect(page.locator("link[rel='apple-touch-icon']")).toHaveCount(1);
  });

  await test.step("the account screen offers to add MAACH to the home screen while the browser will, once", async () => {
    // The install card shows only while the browser is offering, and takes the offer up.
    const customer = newPerson();
    await page.goto("/login?next=%2Faccount");
    await signIn(page, customer.national);
    await page.waitForURL("**/account");
    await expect(page.getByRole("heading", { name: "Language" })).toBeVisible();
    await expect(page.getByRole("button", { name: "Add to home screen" }), "no offer, no card").toHaveCount(0);
    type Offered = { __prompted: number; __defaultPrevented: boolean };
    await page.evaluate(() => {
      const w = window as unknown as Offered;
      w.__prompted = 0;
      const offer = new Event("beforeinstallprompt", { cancelable: true }) as Event & { prompt: () => Promise<void>; userChoice: Promise<{ outcome: string }> };
      offer.prompt = async () => {
        w.__prompted++;
      };
      offer.userChoice = Promise.resolve({ outcome: "accepted" });
      window.dispatchEvent(offer);
      w.__defaultPrevented = offer.defaultPrevented;
    });
    const add = page.getByRole("button", { name: "Add to home screen" });
    await expect(add).toBeVisible();
    expect(await page.evaluate(() => (window as unknown as Offered).__defaultPrevented), "the browser's own banner was held back").toBe(true);
    await add.click();
    await expect(add).toHaveCount(0);
    expect(await page.evaluate(() => (window as unknown as Offered).__prompted)).toBe(1);
  });

  await test.step("pictures arrive as AVIF or WebP, none wider than a phone can show", async () => {
    const pictures: { type: string | undefined; url: string }[] = [];
    page.on("response", (r) => {
      if (r.url().includes("/_next/image")) pictures.push({ type: r.headers()["content-type"], url: r.url() });
    });
    await page.goto("/explore");
    await expect(rows.first()).toBeVisible();
    await expect.poll(() => pictures.length, "the list has pictures").toBeGreaterThan(0);
    // Every picture the screen asked for has arrived once nothing is on its way.
    await page.waitForLoadState("networkidle");
    expect(pictures.filter((p) => p.type !== "image/avif" && p.type !== "image/webp").map((p) => p.type)).toEqual([]);
    const widest = Math.max(...pictures.map((p) => Number(new URL(p.url).searchParams.get("w"))));
    expect(widest, "no picture wider than a phone can show was asked for").toBeLessThanOrEqual(1344);
  });

  await test.step("no console errors", async () => {
    // While this check has the network switched off, Next's attempts to fetch ahead the pages its links
    // lead to fail, and it says so on the console. That is the network being off, not a fault.
    expect(errors.filter((e) => !/401|Failed to load resource|net::ERR|Failed to fetch RSC payload/.test(e))).toEqual([]);
  });
});
