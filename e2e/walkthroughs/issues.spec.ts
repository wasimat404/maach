// Reporting a problem with a delivered order. A customer orders twice through
// the API and the demo shop's owner delivers both; one delivery is then dated
// a day and an hour back in the database, to stand for an order whose day for
// reporting has passed. The report is made in the browser and answered in the
// admin's screen.
import { browse, call, HOME_ADDRESS, placeOrder, raw, shopTakes, tokenFor } from "../support/api";
import { sql } from "../support/db";
import { ADMIN_PHONE, AT_GARIAHAT, OWNER_PHONE, WEB } from "../support/env";
import { expect, test } from "../support/fixtures";
import { consoleErrors, noOverflow, signIn } from "../support/page";

test("a problem with a delivered order is reported with a photograph and answered by an admin", async ({ page, context, browser, newPerson }) => {
  const person = newPerson();

  // --- two delivered orders, made through the API ---
  const customer = await tokenFor(person.e164, "customer");
  const home = await call(customer, "POST", "/v1/me/addresses", HOME_ADDRESS);
  const shop = await browse(`/v1/vendors/gariahat-fish-centre?${AT_GARIAHAT}`);
  const rohu = shop.items.find((i: { fish: { slug: string } }) => i.fish.slug === "rohu");
  const owner = await tokenFor(OWNER_PHONE, "vendor");
  const delivered = async () => {
    const made = await placeOrder(customer, { vendor_id: shop.shop.id, address_id: home.id, items: [{ vendor_item_id: rohu.id, cut_code: "whole", quantity_grams: 1000 }] });
    await shopTakes(owner, made.id);
    return made;
  };
  const order = await delivered();
  const old = await delivered();
  await sql("UPDATE orders SET delivered_at = now() - interval '25 hours' WHERE id = $1", [old.id]);
  const storeHad = (await call(owner, "GET", "/v1/me/notifications")).items.length as number;

  const errors = consoleErrors(page);
  // A picture to attach, far larger than a photograph may be, the way a phone's camera file is.
  await page.goto("/");
  await page.setViewportSize({ width: 1400, height: 1200 });
  const large = await page.screenshot({ type: "jpeg", quality: 95 });
  await page.setViewportSize({ width: 390, height: 844 });

  await page.goto(`/login?next=%2Forders%2F${order.id}`);
  await signIn(page, person.national);
  await page.waitForURL(`**/orders/${order.id}`);

  const form = page.locator("form").filter({ has: page.getByRole("heading", { name: "What went wrong?" }) });
  const send = form.getByRole("button", { name: "Send report" });
  await test.step("the form asks for what each kind of problem needs: nothing, words, or a photograph", async () => {
    await expect(page.getByText("You can report a problem for a day after delivery.")).toBeVisible();
    await page.getByRole("button", { name: "Something wrong with this order?" }).click();
    await expect(send, "nothing can be sent before a kind is chosen").toBeDisabled();
    await expect(form.getByRole("radio")).toHaveCount(7);

    // A short weight needs nothing more.
    await form.getByRole("radio", { name: "Less fish than I paid for" }).click();
    await expect(form.getByText("A photo helps, if you have one. Up to 3.")).toBeVisible();
    await expect(send).toBeEnabled();
    // Something else needs words.
    await form.getByRole("radio", { name: "Something else" }).click();
    await expect(send, "'something else' cannot be sent without saying what").toBeDisabled();
    await form.getByLabel("Tell us what happened").fill("   ");
    await expect(send, "spaces are not words").toBeDisabled();
    // Fish that was not fresh needs a photograph.
    await form.getByRole("radio", { name: "The fish was not fresh" }).click();
    await expect(form.getByText("Add at least one photo, so we can see what you saw. Up to 3.")).toBeVisible();
    await form.getByLabel("Tell us more (optional)").fill("The gills were brown and it smelt.");
    await expect(send, "fish that was not fresh cannot be reported without a photograph").toBeDisabled();
    await noOverflow(page, "report form");
  });

  await test.step("the report is sent with its photograph and the order shows it, waiting for an answer", async () => {
    const uploads: (string | undefined)[] = [];
    page.on("request", (req) => {
      if (req.method() === "PUT" && req.url().includes("/uploads/issues/")) uploads.push(req.headers()["content-type"]);
    });
    await form.locator("input[type=file]").setInputFiles([{ name: "IMG_3310.jpg", mimeType: "image/jpeg", buffer: large }]);
    await expect(form.getByRole("img", { name: "Photo 1 of your report" })).toBeVisible();
    await expect(send).toBeEnabled();
    await send.click();
    const card = page.locator("div").filter({ has: page.getByRole("heading", { name: "You reported a problem" }) }).last();
    await expect(card).toBeVisible();
    await expect(card.getByText("The fish was not fresh")).toBeVisible();
    await expect(card.getByText("The gills were brown and it smelt.")).toBeVisible();
    await expect(card.getByText("We are looking into it. The answer will appear here and in your notifications.")).toBeVisible();
    await expect(card.getByRole("button", { name: "Open photo 1 of 1" })).toBeVisible();
    expect(uploads, "one photograph went straight to the bucket's folder for reports").toEqual(["image/jpeg"]);
    await expect(page.getByRole("button", { name: "Something wrong with this order?" })).toHaveCount(0);
    await noOverflow(page, "order with a report");
  });

  await test.step("the store's owner is notified, and the order cannot be reported twice", async () => {
    // What was kept is ours: a small JPEG with nothing of the camera in it.
    const mine = await call(customer, "GET", `/v1/orders/${order.id}`);
    expect(mine.issue.status).toBe("open");
    const kept = await fetch(mine.issue.photos[0].url);
    expect(kept.headers.get("content-type")).toBe("image/jpeg");
    expect(Math.max(mine.issue.photos[0].width, mine.issue.photos[0].height), "the photograph was made smaller before it was sent").toBeLessThanOrEqual(1600);
    // The store was told, in general terms.
    const inbox = (await call(owner, "GET", "/v1/me/notifications")).items;
    expect(inbox).toHaveLength(storeHad + 1);
    expect(inbox[0].kind).toBe("issue_reported");
    expect(inbox[0].title).toBe(`Problem reported with order ${order.number}`);
    expect(inbox[0].body, "the notice does not quote the customer").not.toContain("gills");
    // And a second report is refused.
    expect((await raw(customer, "POST", `/v1/orders/${order.id}/issue`, { kind: "missing_item" })).status).toBe(409);
  });

  await test.step("an order delivered more than a day ago says so, and the API refuses a report on it", async () => {
    await page.goto(`/orders/${old.id}`);
    await expect(page.getByText("The day for reporting a problem with this order has passed. You can still call Gariahat Fish Centre.")).toBeVisible();
    await expect(page.getByRole("button", { name: "Something wrong with this order?" })).toHaveCount(0);
    const late = await raw(customer, "POST", `/v1/orders/${old.id}/issue`, { kind: "missing_item" });
    expect(late.status).toBe(409);
    expect(((await late.json()) as { error: { code: string } }).error.code).toBe("issue_window_closed");
  });

  const answer = "We are sorry. The shop will send fresh rohu tomorrow morning at no charge.";
  await test.step("an admin finds it under 'Problems waiting', reads it with its photograph and answers once", async () => {
    const desk = await browser.newContext({ viewport: { width: 1200, height: 900 }, deviceScaleFactor: 1 });
    const admin = await desk.newPage();
    consoleErrors(admin, errors, "admin: ");
    await admin.goto("/admin/orders");
    await signIn(admin, ADMIN_PHONE.slice(3));
    await admin.getByRole("button", { name: "Problems waiting" }).click();
    const rows = admin.locator("tbody tr");
    await expect(admin.getByRole("button", { name: order.number })).toBeVisible();
    // The list is asked for again when it is narrowed; the other order goes once the answer is in.
    await expect(admin.getByRole("button", { name: old.number })).toHaveCount(0);
    await expect(rows, "only the order with a problem waiting is listed").toHaveCount(1);
    await expect(rows.first().getByText("Problem reported")).toBeVisible();
    await admin.getByRole("button", { name: order.number }).click();
    const detail = admin.getByRole("dialog");
    await expect(detail.getByRole("heading", { name: "Problem reported: Not fresh" })).toBeVisible();
    await expect(detail.getByText("The gills were brown and it smelt.")).toBeVisible();
    await expect(detail.getByRole("img", { name: "Photograph 1 of the problem" })).toBeVisible();
    await expect(detail.getByRole("button", { name: "Send answer" })).toBeDisabled();
    await detail.getByLabel("Answer the customer").fill(answer);
    await detail.getByRole("button", { name: "Send answer" }).click();
    await expect(detail.getByText(answer)).toBeVisible();
    await expect(detail.getByText(/Answered .*:/)).toBeVisible();
    await expect(detail.getByLabel("Answer the customer"), "an answered report cannot be answered again").toHaveCount(0);
    await detail.getByRole("button", { name: "Close" }).first().click();
    await expect(rows.first().getByText("Problem reported")).toHaveCount(0);
    await admin.getByRole("button", { name: "All", exact: true }).click();
    await expect(admin.getByRole("button", { name: old.number })).toBeVisible();
    await admin.getByRole("button", { name: "Problems waiting" }).click();
    await expect(admin.getByText("No reported problem is waiting for an answer.")).toBeVisible();
    await desk.close();
  });

  await test.step("the customer reads the answer on the order and in their notifications, word for word", async () => {
    await page.goto(`/orders/${order.id}`);
    await expect(page.getByText("What was decided")).toBeVisible();
    await expect(page.getByText(answer)).toBeVisible();
    await page.goto("/notifications");
    const told = page.getByRole("listitem").filter({ hasText: `About your report on order ${order.number}` });
    await expect(told.getByText(answer)).toBeVisible();
  });

  await test.step("the same in Bengali, with the admin's answer left as it was written", async () => {
    // In Bengali the title is Bengali and the answer is as the admin wrote it.
    await context.addCookies([{ name: "maach.lang", value: "bn", url: WEB }]);
    await page.goto("/notifications");
    const bn = page.getByRole("listitem").filter({ hasText: `অর্ডার ${order.number} নিয়ে আপনার অভিযোগের উত্তর` });
    await expect(bn.getByText(answer)).toBeVisible();
    await page.goto(`/orders/${order.id}`);
    await expect(page.getByRole("heading", { name: "আপনি একটি সমস্যা জানিয়েছেন" })).toBeVisible();
    await expect(page.getByText("মাছ টাটকা ছিল না")).toBeVisible();
    await expect(page.getByText("যা ঠিক হয়েছে")).toBeVisible();
    await noOverflow(page, "order in Bengali");
  });

  await test.step("no console errors", async () => {
    expect(errors.filter((e) => !/401|Failed to load resource/.test(e))).toEqual([]);
  });
});
