// An order's receipt. A customer orders rohu in a Bengali cut and pomfret
// through the API and the demo shop's owner delivers it.
import { browse, call, HOME_ADDRESS, placeOrder, shopTakes, tokenFor } from "../support/api";
import { AT_GARIAHAT, OWNER_PHONE, WEB } from "../support/env";
import { expect, test } from "../support/fixtures";
import { consoleErrors, noOverflow, signIn } from "../support/page";

const inr = (paise: number) => "₹" + (paise / 100).toLocaleString("en-IN");

test("a delivered order has a receipt that can be printed", async ({ page, context, newPerson }) => {
  const person = newPerson();
  const customer = await tokenFor(person.e164, "customer");
  const home = await call(customer, "POST", "/v1/me/addresses", HOME_ADDRESS);
  const shop = await browse(`/v1/vendors/gariahat-fish-centre?${AT_GARIAHAT}`);
  const listing = (slug: string) => shop.items.find((i: { fish: { slug: string } }) => i.fish.slug === slug);
  const placed = await placeOrder(customer, {
    vendor_id: shop.shop.id,
    address_id: home.id,
    items: [
      { vendor_item_id: listing("rohu").id, cut_code: "bengali_cut", quantity_grams: 1500 },
      { vendor_item_id: listing("pomfret").id, cut_code: "whole", quantity_grams: 500 },
    ],
  });
  const owner = await tokenFor(OWNER_PHONE, "vendor");

  // Printing is the browser's own dialog; here it is only counted.
  await context.addInitScript(() => {
    const w = window as unknown as { printed: number };
    w.printed = 0;
    window.print = () => {
      w.printed += 1;
    };
  });
  const errors = consoleErrors(page);

  await test.step("an order the shop has not taken on yet has no receipt", async () => {
    await page.goto(`/login?next=%2Forders%2F${placed.id}`);
    await signIn(page, person.national);
    await page.waitForURL(`**/orders/${placed.id}`);
    await expect(page.getByRole("heading", { name: "What you ordered" })).toBeVisible();
    await expect(page.getByRole("link", { name: "Receipt" })).toHaveCount(0);
  });

  const receipt = page.getByRole("article");
  let order: { number: string; items: { line_total_paise: number }[]; subtotal_paise: number; cutting_paise: number; delivery_fee_paise: number; discount_paise: number; total_paise: number };
  await test.step("the receipt gives both parties, each line with its weight, rate and amount, and the order's own totals, and says it is not a tax invoice", async () => {
    await shopTakes(owner, placed.id);
    order = await call(customer, "GET", `/v1/orders/${placed.id}`);
    await expect(page.getByRole("heading", { name: "Delivered" })).toBeVisible();
    await page.getByRole("link", { name: "Receipt" }).click();
    await page.waitForURL(`**/orders/${placed.id}/receipt`);

    await expect(receipt.getByRole("heading", { name: `Order ${order.number}` })).toBeVisible();
    await expect(receipt.getByText(/^Placed /)).toBeVisible();
    await expect(receipt.getByText(/^Delivered \d/)).toBeVisible();
    await expect(receipt.getByText("Delivered to", { exact: true })).toBeVisible();
    await expect(receipt.getByText("Gariahat Fish Centre")).toBeVisible();
    await expect(receipt.getByText("12 Rashbehari Avenue")).toBeVisible();
    await expect(receipt.getByText("Kolkata 700029")).toBeVisible();
    const rows = receipt.locator("tbody tr");
    await expect(rows).toHaveCount(2);
    const first = await rows.nth(0).innerText();
    expect(first).toMatch(/Rohu · Bengali cut/);
    expect(first).toMatch(/₹320\/kg \+ ₹20\/kg cutting/);
    expect(first).toMatch(/1\.5 kg/);
    expect(first).toContain(inr(order.items[0]!.line_total_paise));
    const second = await rows.nth(1).innerText();
    expect(second).toMatch(/Pomfret · Whole/);
    expect(second).toMatch(/500 g/);
    expect(second).toContain(inr(order.items[1]!.line_total_paise));
    expect(second, "a whole fish has no cutting rate").not.toMatch(/cutting/);
    // The totals are the order's own, to the rupee.
    const totals = await receipt.locator("dl").last().innerText();
    for (const [label, paise] of [["Fish", order.subtotal_paise], ["Cutting", order.cutting_paise], ["Total", order.total_paise]] as const) {
      expect(totals, `${label} ${inr(paise)}`).toMatch(new RegExp(`${label}\\s+${inr(paise)}`));
    }
    expect(order.subtotal_paise + order.cutting_paise + order.delivery_fee_paise - order.discount_paise).toBe(order.total_paise);
    expect(order.cutting_paise).toBe(3000);
    expect(totals).toMatch(/Delivery\s+Free/);
    expect(totals).toMatch(/Cash on delivery · Paid/);
    expect(totals, "no discount line when there was none").not.toMatch(/Discount/);
    await expect(receipt.getByText("It is not a tax invoice.", { exact: false })).toBeVisible();
    expect((await receipt.innerText()).replace("It is not a tax invoice.", ""), "no tax is claimed or itemised").not.toMatch(/GST|tax\b(?! invoice)/i);
    await noOverflow(page, "receipt");
  });

  await test.step("the button asks the browser to print, and on paper there is the receipt and nothing round it", async () => {
    await page.getByRole("button", { name: "Print or save as PDF" }).click();
    expect(await page.evaluate(() => (window as unknown as { printed: number }).printed)).toBe(1);
    await page.emulateMedia({ media: "print" });
    await expect(receipt).toBeVisible();
    await expect(page.getByRole("button", { name: "Print or save as PDF" }), "the button is not printed").toBeHidden();
    await expect(page.getByRole("link", { name: "Home" }).first(), "the tab bar is not printed").toBeHidden();
    await expect(page.getByRole("link", { name: "The order" }), "the top bar is not printed").toBeHidden();
    await page.emulateMedia({ media: "screen" });
  });

  await test.step("the receipt reads in Bengali, and an order that is not the customer's has none", async () => {
    await context.addCookies([{ name: "maach.lang", value: "bn", url: WEB }]);
    await page.reload();
    await expect(page.getByRole("article").getByRole("heading", { name: `অর্ডার ${order.number}` })).toBeVisible();
    await expect(page.getByRole("article").getByText("এটি ট্যাক্স ইনভয়েস নয়।", { exact: false })).toBeVisible();
    await expect(page.getByRole("article").getByText(/রুই · বেঙ্গলি কাট|রুই/).first()).toBeVisible();
    await noOverflow(page, "receipt in Bengali");
    await context.addCookies([{ name: "maach.lang", value: "en", url: WEB }]);
    await page.goto(`/orders/${crypto.randomUUID()}/receipt`);
    await expect(page.getByText("This order could not be found.")).toBeVisible();
  });

  await test.step("no console errors", async () => {
    expect(errors.filter((e) => !/401|404|Failed to load resource/.test(e))).toEqual([]);
  });
});
