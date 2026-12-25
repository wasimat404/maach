// Regular orders, with the worker running. A customer sets one up from the
// cart, pauses and changes it, and the worker places it: the check moves its
// time of day to the present minute in the database and waits for the worker,
// once for a day that is placed and once for one that is skipped.
import { call, HOME_ADDRESS, tokenFor } from "../support/api";
import { sql } from "../support/db";
import { WEB } from "../support/env";
import { expect, test } from "../support/fixtures";
import { consoleErrors, noOverflow, shopItems, signIn } from "../support/page";

test("a regular order is set up, changed, placed by the worker, skipped when too dear, and ended", async ({ page, context, newPerson }) => {
  const person = newPerson();
  const customer = await tokenFor(person.e164, "customer");
  await call(customer, "POST", "/v1/me/addresses", HOME_ADDRESS);
  const mine = async () => (await call(customer, "GET", "/v1/me/regular-orders")).items;

  /** Makes the regular order due this minute and waits for the worker to deal with it. */
  async function dueNow(id: string, days: number) {
    await sql(
      `UPDATE regular_orders
          SET place_at_minute = (extract(hour FROM now() AT TIME ZONE 'Asia/Kolkata') * 60 + extract(minute FROM now() AT TIME ZONE 'Asia/Kolkata'))::smallint,
              starts_on = (now() AT TIME ZONE 'Asia/Kolkata')::date
        WHERE id = $1`,
      [id],
    );
    // The worker looks for regular orders that are due once a minute.
    await expect
      .poll(async () => (await call(customer, "GET", `/v1/me/regular-orders/${id}`)).runs.length, {
        message: "the worker did not deal with the regular order in two minutes. Is it running (`make worker`)?",
        intervals: [1000],
        timeout: 130_000,
      })
      .toBe(days);
    return call(customer, "GET", `/v1/me/regular-orders/${id}`);
  }

  const errors = consoleErrors(page);
  await page.goto("/login?next=%2Fv%2Fgariahat-fish-centre");
  await signIn(page, person.national);
  await page.waitForURL("**/v/gariahat-fish-centre");
  await shopItems(page).filter({ hasText: "Rohu" }).first().getByRole("button", { name: /Add to cart/ }).click();
  await page.goto("/cart");
  await expect(page.getByRole("button", { name: "Place order · ₹160" })).toBeVisible();

  const dialog = page.getByRole("dialog");
  const days = ["Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"];
  let regular: { id: string; weekdays: number[]; place_at: string; max_total_paise: number | null; items: { quantity_grams: number }[]; next_on: string };
  let firstSaid = "";
  await test.step("the cart offers it; the sheet asks for days, a time and a price limit, and says when the first order will be placed", async () => {
    await page.getByRole("button", { name: "Get this regularly" }).click();
    await expect(dialog.getByRole("heading", { name: "A regular order" })).toBeVisible();
    await expect(dialog.getByText(/We will place this order with Gariahat Fish Centre for you/)).toBeVisible();
    for (const day of days) {
      await expect(dialog.getByRole("button", { name: day, exact: true }), day + " starts chosen").toHaveAttribute("aria-pressed", "true");
    }
    // A fifth above today's ₹160, up to the next ten: ₹200.
    await expect(dialog.getByLabel("Skip a day that would cost more than")).toHaveValue("200");
    await expect(dialog.getByText("Today it comes to ₹160. Prices change from day to day.")).toBeAttached();
    // No days, no regular order.
    for (const day of days) await dialog.getByRole("button", { name: day, exact: true }).click();
    await expect(dialog.getByText("Choose at least one day.")).toBeVisible();
    await expect(dialog.getByRole("button", { name: "Start regular order" })).toBeDisabled();
    for (const day of days.slice(0, 5)) await dialog.getByRole("button", { name: day, exact: true }).click();
    await dialog.getByLabel("Order it at").selectOption("08:30");
    await noOverflow(page, "set-up sheet");
    await dialog.getByRole("button", { name: "Start regular order" }).click();
    await expect(dialog.getByRole("heading", { name: "Your regular order is set up" })).toBeVisible();
    [regular] = await mine();
    expect(regular.weekdays).toEqual([1, 2, 3, 4, 5]);
    expect(regular.place_at).toBe("08:30");
    expect(regular.max_total_paise).toBe(20000);
    expect(regular.items[0]!.quantity_grams).toBe(500);
    const first = new Date(regular.next_on + "T12:00:00+05:30");
    firstSaid = `${first.toLocaleDateString("en-IN", { weekday: "short", timeZone: "Asia/Kolkata" })}, ${first.toLocaleDateString("en-IN", { day: "numeric", month: "short", timeZone: "Asia/Kolkata" })}`;
    await expect(dialog.getByText(`The first order will be placed on ${firstSaid} at 8:30 am. We will tell you each day.`)).toBeVisible();
  });

  const item = page.getByRole("listitem").filter({ hasText: "Rohu, 500 g" }).first();
  await test.step("the list shows what, when, from where and to where; it can be paused, started again and its days, time and limit changed", async () => {
    await dialog.getByRole("link", { name: "See your regular orders" }).click();
    await page.waitForURL("**/account/regular");
    await expect(item.getByText("Mon, Tue, Wed, Thu, Fri at 8:30 am")).toBeVisible();
    await expect(item.getByText(`Next order: ${firstSaid}`)).toBeVisible();
    await expect(item.getByRole("link", { name: "From Gariahat Fish Centre" })).toBeVisible();
    await expect(item.getByText("To Home: 12 Rashbehari Avenue")).toBeVisible();
    await expect(item.getByText("Skips a day that costs more than ₹200")).toBeVisible();
    await noOverflow(page, "regular orders");
    // The cart is as it was: setting one up did not order anything or empty it.
    expect((await call(customer, "GET", "/v1/orders")).items).toHaveLength(0);

    await item.getByRole("button", { name: "Pause" }).click();
    await expect(item.getByText("Paused")).toBeVisible();
    await expect(item.getByText(/Next order/)).toHaveCount(0);
    await item.getByRole("button", { name: "Start again" }).click();
    await expect(item.getByText(/Next order/)).toBeVisible();
    await expect(item.getByText("Paused")).toHaveCount(0);

    await item.getByRole("button", { name: "Change days or time" }).click();
    const change = page.getByRole("dialog");
    await expect(change.getByRole("button", { name: "Saturday", exact: true })).toHaveAttribute("aria-pressed", "false");
    await change.getByRole("button", { name: "Saturday", exact: true }).click();
    await change.getByRole("button", { name: "Sunday", exact: true }).click();
    await change.getByLabel("Order it at").selectOption("07:00");
    await change.getByLabel("Skip a day that would cost more than").fill("");
    await change.getByRole("button", { name: "Save" }).click();
    await expect(change).toHaveCount(0);
    await expect(item.getByText("Every day at 7:00 am")).toBeVisible();
    await expect(item.getByText(/Skips a day/)).toHaveCount(0);
    [regular] = await mine();
    expect(regular.weekdays).toEqual([0, 1, 2, 3, 4, 5, 6]);
    expect(regular.max_total_paise).toBeNull();
  });

  let number = "";
  await test.step("at its time the worker places the order; the customer is told, and the day on the list leads to the order", async () => {
    const after = await dueNow(regular.id, 1);
    expect(after.runs[0].outcome).toBe("placed");
    number = after.runs[0].order_number;
    const placed = (await call(customer, "GET", "/v1/orders")).items;
    expect(placed).toHaveLength(1);
    expect(placed[0].number).toBe(number);
    expect(placed[0].total_paise).toBe(16000);
    expect(placed[0].payment_method).toBe("cod");
    await page.reload();
    await expect(item.getByRole("heading", { name: "Recent days" })).toBeVisible();
    await expect(item.getByRole("link", { name: `Order ${number}` })).toBeVisible();
    await page.goto("/notifications");
    const told = page.getByRole("listitem").filter({ hasText: "Your regular order is placed" });
    await expect(told.getByText(`Order ${number} from Gariahat Fish Centre: ₹160, to pay in cash when it arrives.`)).toBeVisible();
    await told.getByRole("link").click();
    await page.waitForURL(`**/orders/${placed[0].id}`);
    await expect(page.getByRole("heading", { name: "Waiting for the shop" })).toBeVisible();
  });

  await test.step("a day that would cost more than the limit is not ordered; the customer is told why, and the notice leads to the regular orders", async () => {
    // The day's record is wiped so that today can come due again, this time with a
    // limit of ₹100 on a cart of ₹160. (Set in the database like the time of day:
    // the API would not keep a time that is off the half hour.)
    await sql("DELETE FROM regular_order_runs WHERE regular_order_id = $1", [regular.id]);
    // The day's order exists, and a day whose order exists is always written up as
    // placed. To have the same day over again its order is filed under another
    // key, as if it had been another day's.
    await sql("UPDATE orders SET idempotency_key = idempotency_key || '-before' WHERE idempotency_key LIKE 'regular-' || $1 || '-%'", [regular.id]);
    await sql("UPDATE regular_orders SET max_total_paise = 10000 WHERE id = $1", [regular.id]);
    const after = await dueNow(regular.id, 1);
    expect(after.runs[0].outcome).toBe("skipped");
    expect(after.runs[0].reason).toBe("price_above_limit");
    expect((await call(customer, "GET", "/v1/orders")).items, "nothing more was ordered").toHaveLength(1);
    await page.goto("/account/regular");
    await expect(item.getByText("Not placed: it cost more than your limit")).toBeVisible();
    await page.goto("/notifications");
    const skippedNotice = page.getByRole("listitem").filter({ hasText: "Today's regular order was not placed" });
    await expect(skippedNotice.getByText("It would have cost ₹160, above your limit of ₹100.")).toBeVisible();
    await skippedNotice.getByRole("link").click();
    await page.waitForURL("**/account/regular");
  });

  await test.step("the same in Bengali, notices included", async () => {
    await context.addCookies([{ name: "maach.lang", value: "bn", url: WEB }]);
    await page.goto("/notifications");
    await expect(page.getByRole("listitem").filter({ hasText: "আজকের নিয়মিত অর্ডার দেওয়া হয়নি" }).getByText("কারণ: দাম আপনার সীমার বেশি ছিল।")).toBeVisible();
    await expect(page.getByRole("listitem").filter({ hasText: "আপনার নিয়মিত অর্ডার দেওয়া হয়েছে" }).getByText(new RegExp(`অর্ডার ${number}`))).toBeVisible();
    await page.goto("/account/regular");
    await expect(page.getByRole("heading", { name: "নিয়মিত অর্ডার" }).first()).toBeVisible();
    await expect(page.getByText("দেওয়া হয়নি: দাম আপনার সীমার বেশি ছিল")).toBeVisible();
    await expect(page.getByText(/^প্রতিদিন, /)).toBeVisible();
    await noOverflow(page, "regular orders in Bengali");
    await context.addCookies([{ name: "maach.lang", value: "en", url: WEB }]);
  });

  await test.step("it can be ended, after being asked once; the account screen has a row for regular orders", async () => {
    await page.goto("/account/regular");
    await item.getByRole("button", { name: "End", exact: true }).click();
    const ending = page.getByRole("dialog");
    await expect(ending.getByRole("heading", { name: "End this regular order?" })).toBeVisible();
    await ending.getByRole("button", { name: "Keep it" }).click();
    await expect(ending).toHaveCount(0);
    await expect(item).toBeVisible();
    await item.getByRole("button", { name: "End", exact: true }).click();
    await page.getByRole("dialog").getByRole("button", { name: "End it" }).click();
    await expect(page.getByText(/No regular orders yet/)).toBeVisible();
    expect(await mine()).toHaveLength(0);
    // The account screen leads here.
    await page.goto("/account");
    await page.getByRole("link", { name: /Regular orders/ }).click();
    await page.waitForURL("**/account/regular");
  });

  await test.step("no console errors", async () => {
    expect(errors.filter((e) => !/401|Failed to load resource/.test(e))).toEqual([]);
  });
});
