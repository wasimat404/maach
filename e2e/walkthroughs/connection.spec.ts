// What the app does without a connection: it says so, stays usable, and asks
// again by itself for what failed once the connection is back. Signed out,
// so it leaves nothing behind.
import { GARIAHAT, WEB } from "../support/env";
import { expect, test } from "../support/fixtures";
import { noOverflow, shopItems } from "../support/page";

test.use({ permissions: ["geolocation"], geolocation: GARIAHAT });

test("the app says when the connection is gone, keeps working, and recovers by itself", async ({ page, context }) => {
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(String(e)));
  const OFFLINE = "No connection. What you see may be out of date.";
  const rohu = shopItems(page).filter({ hasText: "Rohu" }).first();

  await test.step("with a connection, nothing is said about it", async () => {
    await page.goto("/v/gariahat-fish-centre");
    await expect(page.getByRole("heading", { name: "Gariahat Fish Centre" }).first()).toBeVisible();
    await expect(rohu).toBeVisible();
    await expect(page.getByText(OFFLINE)).toHaveCount(0);
    await expect(page.getByText("Back online")).toHaveCount(0);
    // The page that stands in when a screen cannot be fetched is the service
    // worker's to give; the connection is not cut before the worker is in place.
    await page.evaluate(async () => {
      await navigator.serviceWorker.ready;
    });
  });

  await test.step("without a connection the app says so, and what is already on the page still works", async () => {
    await context.setOffline(true);
    await expect(page.getByText(OFFLINE)).toBeVisible();
    await noOverflow(page, "shop page, offline");
    // What is on the page still works under the notice: the cart is kept on the phone.
    await rohu.getByRole("button", { name: "More Rohu" }).click();
    await rohu.getByRole("button", { name: /Add to cart/ }).click();
    await expect(rohu.getByText(/in your cart/)).toBeVisible();
    // The notice takes no presses: the button it lies over still answers.
    const notice = (await page.getByText(OFFLINE).boundingBox())!;
    const under = await page.evaluate(([x, y]) => {
      const hit = document.elementFromPoint(x!, y!);
      return hit ? !hit.closest("[role=status]") : false;
    }, [notice.x + notice.width / 2, notice.y + notice.height / 2]);
    expect(under, "a press on the notice goes to what is under it").toBe(true);
  });

  await test.step("a screen asked for without a connection shows the offline page, which goes to that screen by itself when the connection is back", async () => {
    // The home screen has not been opened in this tab, so there is nothing of it on the phone.
    await page.getByRole("link", { name: "All shops" }).click();
    await expect(page.getByRole("heading", { name: "You are offline" })).toBeVisible();
    await expect(page.getByText("This page tries again by itself.")).toBeVisible();
    expect(new URL(page.url()).pathname, "the offline page stands in at the address that was asked for").toBe("/");
    // The connection returns and nobody presses anything.
    await context.setOffline(false);
    await expect(page.getByRole("heading", { name: "You are offline" })).toHaveCount(0, { timeout: 20_000 });
    expect(new URL(page.url()).pathname).toBe("/");
    // It is the home screen of a first visit, which asks where to deliver.
    await page.getByRole("button", { name: "Gariahat", exact: true }).click();
    await expect(page.getByRole("heading", { name: "Fish shops delivering to Gariahat" })).toBeVisible();
  });

  const retry = page.getByRole("button", { name: "Try again" }).first();
  await test.step("a list asked for without a connection says it could not load, under the notice", async () => {
    // Choosing another area asks for its shops without leaving the screen.
    await context.setOffline(true);
    await expect(page.getByText(OFFLINE)).toBeVisible();
    await page.getByRole("button", { name: /Deliver to/ }).click();
    await page.getByRole("dialog").getByRole("button", { name: "Salt Lake", exact: true }).click();
    await expect(page.getByRole("dialog")).toHaveCount(0);
    await expect(retry).toBeVisible();
  });

  await test.step("when the connection returns the app says so for a moment and the list loads by itself", async () => {
    await context.setOffline(false);
    await expect(page.getByText("Back online")).toBeVisible();
    await expect(page.getByText(OFFLINE)).toHaveCount(0);
    // Nobody presses "Try again": the list asks again by itself.
    await expect(retry).toHaveCount(0);
    await expect(page.getByRole("heading", { name: /Salt Lake/ }).first()).toBeVisible();
    await expect(page.getByRole("button", { name: "Try again" }), "nothing is left waiting to be retried").toHaveCount(0);
    await expect(page.getByText("Back online")).toHaveCount(0);
    await noOverflow(page, "home, back online");
  });

  await test.step("the same in Bengali", async () => {
    await context.addCookies([{ name: "maach.lang", value: "bn", url: WEB }]);
    await page.goto("/v/gariahat-fish-centre");
    await expect(page.getByRole("heading", { name: "Gariahat Fish Centre" }).first()).toBeVisible();
    await context.setOffline(true);
    await expect(page.getByText("ইন্টারনেট সংযোগ নেই। যা দেখছেন তা পুরোনো হতে পারে।")).toBeVisible();
    await noOverflow(page, "shop page offline in Bengali");
    await context.setOffline(false);
    await expect(page.getByText("সংযোগ ফিরে এসেছে")).toBeVisible();
  });

  await test.step("no page errors", async () => {
    expect(errors).toEqual([]);
  });
});
