// The shop's own app, signed in as the demo shop's owner. It adds a listing
// (tuna, which the demo shop does not sell), changes it and removes it; takes
// two orders a customer places through the API, one all the way to the door
// and one declined; and changes the shop's settings.
import { browse, call, HOME_ADDRESS, placeOrder, tokenFor, type Json } from "../support/api";
import { GARIAHAT_FISH_CENTRE, removeListing } from "../support/demo";
import { AT_GARIAHAT, OWNER_PHONE, WEB } from "../support/env";
import { expect, test } from "../support/fixtures";
import { asShown, consoleErrors, noOverflow, signIn } from "../support/page";

const OWNER = OWNER_PHONE.slice(3);
const inr = (paise: number) => "₹" + (paise / 100).toLocaleString("en-IN");
const shopFront = () => browse(`/v1/vendors/gariahat-fish-centre?${AT_GARIAHAT}&limit=100`);
const selling = async (slug: string) => ((await shopFront()).items as Json[]).find((i) => i.fish.slug === slug);
// The API drops its copy of the shop's public page just after it has answered
// the owner. "At once" for a customer is therefore a moment later: the page
// is asked until it shows the change, for five seconds and not for the half
// minute a copy is otherwise kept.
const AT_ONCE = { timeout: 5000 };

test.afterEach(() => removeListing(GARIAHAT_FISH_CENTRE, "tuna"));

test("a shop's owner manages listings, takes orders to the door and changes the shop's settings", async ({ page, context, newPerson }) => {
  const person = newPerson();
  const noShop = newPerson();
  const errors = consoleErrors(page);
  const cards = page.locator("main ul > li article");
  const chips = page.getByRole("radiogroup", { name: "Which listings" });

  await test.step("the shop's screens ask for sign-in and come back to the one that was asked for", async () => {
    await page.goto("/vendor/products");
    await page.waitForURL("**/vendor/login?next=%2Fvendor%2Fproducts");
    await expect(page.getByRole("heading", { name: "Sign in to your shop" })).toBeVisible();
    await noOverflow(page, "shop sign-in");
    await signIn(page, OWNER);
    await page.waitForURL("**/vendor/products");
  });

  let before = 0;
  await test.step("My Products lists the shop's fish with search, a count on each chip and a choice of order", async () => {
    await expect(page.getByRole("heading", { name: "My Products", level: 1 })).toBeVisible();
    await expect(cards.first()).toBeVisible();
    before = await cards.count();
    await expect(chips.getByRole("radio", { name: `All ${before}` })).toBeVisible();
    const front = await shopFront();
    expect(before, "the shop's own list holds at least what its customers see").toBeGreaterThanOrEqual(front.items.length);
    // One card, to the frame: photograph, name, cut and unit, price, stock, pencil.
    const rohu = cards.filter({ hasText: "Rohu" }).first();
    await expect(rohu).toContainText(/Rohu\s+3 cuts • ₹\/kg\s+₹320\s+\d+(\.\d+)? kg in stock/, asShown);
    await expect(rohu.getByRole("link", { name: "Edit Rohu" })).toBeVisible();
    await expect(rohu.getByRole("img", { name: "Rohu on ice" })).toHaveCount(1);
    // Search by name, in either script, and by nothing that is there.
    await page.getByLabel("Search your listings").fill("ilis");
    await expect(cards).toHaveCount(1);
    await page.getByLabel("Search your listings").fill("ইলিশ");
    await expect(cards).toHaveCount(1);
    await page.getByLabel("Search your listings").fill("salmon");
    await expect(page.getByText("No listing matches that.")).toBeVisible();
    await page.getByLabel("Search your listings").fill("");
    // The order of the list.
    await page.getByLabel("Sort").selectOption("price");
    await expect(async () => {
      const prices = (await cards.locator("p.text-xl").allTextContents()).map((p) => Number(p.replace(/[^0-9]/g, "")));
      expect(prices).toHaveLength(before);
      expect(prices, "by price, cheapest first").toEqual([...prices].sort((a, b) => a - b));
    }).toPass();
    await page.getByLabel("Sort").selectOption("recent");
    await noOverflow(page, "my products");
  });

  const tuna = cards.filter({ hasText: "Tuna" }).first();
  await test.step("a new listing is chosen from the catalogue, checked before it is sent, and is on the shop's page at once", async () => {
    await page.getByRole("link", { name: "Add a listing" }).click();
    await page.waitForURL("**/vendor/products/new");
    await expect(page.getByRole("heading", { name: "Which fish?" })).toBeVisible();
    // A fish the shop sells already cannot be listed twice.
    await page.getByLabel("Search for a fish").fill("rohu");
    const taken = page.getByRole("button", { name: /Rohu/ }).first();
    await expect(taken).toBeDisabled();
    await expect(taken.getByText("Already on your list")).toBeVisible();
    // A spelling of its own finds it, as in the customer's search.
    await page.getByLabel("Search for a fish").fill("toona");
    await page.getByRole("button", { name: /Tuna/ }).click();
    await expect(page.getByRole("button", { name: "Add to my products" })).toBeVisible();
    // Sent empty, it says what is missing and sends nothing.
    await page.getByRole("button", { name: "Add to my products" }).click();
    await expect(page.getByText("Give a price in whole rupees, from ₹1 to ₹50,000.")).toBeVisible();
    await expect(page.getByText("To show it as in stock, there must be at least one smallest order of it.")).toBeVisible();
    await page.getByLabel("Price for a kilogram", { exact: true }).fill("700");
    await page.getByLabel("In stock now").fill("5");
    await page.getByLabel("Steaks", { exact: true }).check();
    await page.getByLabel("Steaks: Cutting charge").fill("40");
    await page.getByLabel("Steaks: It leaves, in per cent of the weight, from").fill("65");
    await page.getByLabel("Steaks: It leaves, in per cent of the weight, to").fill("70");
    await page.getByLabel("Steaks: Pieces in a kilogram, from").fill("6");
    await page.getByLabel("Steaks: Pieces in a kilogram, to").fill("8");
    await page.getByText("A deal").click();
    await page.getByLabel("Deal price for a kilogram").fill("700");
    await page.getByRole("button", { name: "Add to my products" }).click();
    await expect(page.getByText("A deal has to be below the price.")).toBeVisible();
    await page.getByLabel("Deal price for a kilogram").fill("630");
    // At the shop's closing time, which for the length of a run is a minute to midnight.
    await expect(page.getByText(/^It will end .*11:59 pm\.$/)).toBeVisible();
    await noOverflow(page, "new listing");
    await page.getByRole("button", { name: "Add to my products" }).click();
    await page.waitForURL("**/vendor/products");
    await expect(tuna).toContainText(/Tuna\s+2 cuts • ₹\/kg\s+₹700\s+5 kg in stock\s+10% off today/, asShown);
    await expect(chips.getByRole("radio", { name: `All ${before + 1}` })).toBeVisible();
    // And customers see it at once, with what the steaks leave.
    await expect.poll(async () => Boolean(await selling("tuna")), { message: "tuna is on the shop's page", ...AT_ONCE }).toBe(true);
    const listed = await selling("tuna");
    expect(listed.price_per_kg_paise).toBe(70000);
    expect(listed.deal.price_per_kg_paise).toBe(63000);
    const steaks = listed.cuts.find((c: Json) => c.code === "steaks");
    expect([steaks.surcharge_per_kg_paise, steaks.after_cut_percent, steaks.pieces_per_kg]).toEqual([4000, { min: 65, max: 70 }, { min: 6, max: 8 }]);
  });

  await test.step("a listing opens with what was saved, and its changes are checked the same way", async () => {
    await tuna.getByRole("link", { name: "Edit Tuna" }).click();
    await expect(page.getByRole("button", { name: "Save changes" })).toBeVisible();
    await expect(page.getByLabel("Price for a kilogram", { exact: true })).toHaveValue("700");
    await expect(page.getByLabel("In stock now")).toHaveValue("5");
    await expect(page.getByLabel("Steaks: Cutting charge")).toHaveValue("40");
    await expect(page.getByLabel("Deal price for a kilogram")).toHaveValue("630");
    await expect(page.getByLabel("Until")).toHaveValue("keep");
    // Less than one smallest order cannot be shown as in stock.
    await page.getByLabel("In stock now").fill("0.25");
    await page.getByRole("button", { name: "Save changes" }).click();
    await expect(page.getByText("To show it as in stock, there must be at least one smallest order of it.")).toBeVisible();
    await page.getByRole("radio", { name: "Out of stock" }).click();
    await page.getByRole("button", { name: "Save changes" }).click();
    await page.waitForURL("**/vendor/products");
    await chips.getByRole("radio", { name: /^Out of stock \d+$/ }).click();
    await expect(cards.filter({ hasText: "Tuna" }).first().getByText("Out of stock")).toBeVisible();
    await expect.poll(async () => (await selling("tuna"))?.available ?? false, { message: "customers no longer see it as on sale", ...AT_ONCE }).toBe(false);
  });

  await test.step("the list reads in Bengali, and a listing can be removed after being asked once", async () => {
    await context.addCookies([{ name: "maach.lang", value: "bn", url: WEB }]);
    await page.goto("/vendor/products");
    await expect(page.getByRole("heading", { name: "আমার মাছ", level: 1 })).toBeVisible();
    await expect(page.getByRole("navigation", { name: "দোকানের বিভাগ" }).getByRole("link", { name: "অর্ডার" })).toBeVisible();
    await noOverflow(page, "my products in Bengali");
    await context.addCookies([{ name: "maach.lang", value: "en", url: WEB }]);
    await page.goto("/vendor/products");
    await cards.filter({ hasText: "Tuna" }).first().getByRole("link", { name: "Edit Tuna" }).click();
    await page.getByRole("button", { name: "Remove this listing" }).click();
    const asking = page.getByRole("dialog");
    await expect(asking.getByRole("heading", { name: "Remove Tuna?" })).toBeVisible();
    await asking.getByRole("button", { name: "Remove", exact: true }).click();
    await page.waitForURL("**/vendor/products");
    await expect(chips.getByRole("radio", { name: `All ${before}` })).toBeVisible();
    await expect(cards.filter({ hasText: "Tuna" })).toHaveCount(0);
    await expect.poll(() => selling("tuna"), AT_ONCE).toBeUndefined();
  });

  // --- orders ---
  const customer = await tokenFor(person.e164, "customer");
  const home = await call(customer, "POST", "/v1/me/addresses", { ...HOME_ADDRESS, landmark: "Lake Mall" });
  const stall = await shopFront();
  const rohuItem = stall.items.find((i: Json) => i.fish.slug === "rohu");
  const place = (note: string | null) =>
    placeOrder(customer, { vendor_id: stall.shop.id, address_id: home.id, customer_note: note, items: [{ vendor_item_id: rohuItem.id, cut_code: "bengali_cut", quantity_grams: 1000 }] });
  const first = await place("Medium pieces, please");
  const cardOf = (order: Json) => page.locator("main ul > li article").filter({ hasText: order.number });

  await test.step("Home counts the order waiting and leads to it, its bell leads to the notice and on to the order; the card says what, for how much, and how long is left to answer", async () => {
    await page.goto("/vendor");
    await expect(page.getByRole("heading", { name: "Gariahat Fish Centre", level: 1 })).toBeVisible();
    const waitingTile = page.getByRole("link", { name: /Waiting for your answer/ });
    await expect(waitingTile.getByText("1", { exact: true })).toBeVisible();
    await expect(page.getByRole("switch", { name: "Taking orders" })).toHaveAttribute("aria-checked", "true");
    await noOverflow(page, "shop home");
    // The bell counts what the shop has not read, and a notice of a new order opens that order.
    const bell = page.getByRole("link", { name: "Notifications" });
    await expect(bell.locator("span.tabular")).toBeVisible();
    await bell.click();
    await page.waitForURL("**/vendor/notifications");
    await page.getByRole("link").filter({ hasText: `New order ${first.number}` }).click();
    await page.waitForURL(`**/vendor/orders/${first.id}`);
    await expect(page.getByRole("heading", { name: "What to pack" })).toBeVisible();
    await page.goto("/vendor");
    await expect(page.getByRole("heading", { name: "Gariahat Fish Centre", level: 1 })).toBeVisible();
    await expect(page.getByText("1", { exact: true }).first()).toBeVisible();
    await expect(page.getByRole("link", { name: "Notifications" }).locator("span.tabular"), "read once opened").toHaveCount(0);
    await waitingTile.click();
    await page.waitForURL("**/vendor/orders");
    await expect(page.getByRole("radio", { name: "New 1" })).toBeVisible();
    const card = cardOf(first);
    await expect(card).toContainText("Rohu, 1 kg · Bengali cut", asShown);
    await expect(card).toContainText(`${inr(first.total_paise)} in cash`, asShown);
    await expect(card.getByText(/\d+ minutes? left to answer|Under a minute left to answer/)).toBeVisible();
    await noOverflow(page, "shop orders");
  });

  await test.step("the order's page has the lines with what the customer was told, their note, the address and number, and takes it step by step to delivered", async () => {
    // The order's own page: what to pack, where, and whom to ring.
    await cardOf(first).getByRole("link").click();
    await page.waitForURL(`**/vendor/orders/${first.id}`);
    await expect(page.getByRole("heading", { name: "What to pack" })).toBeVisible();
    await expect(page.getByText("The customer was told:")).toBeVisible();
    await expect(page.getByText(/About 750 g to 800 g after cutting/)).toBeVisible();
    await expect(page.getByText("Medium pieces, please")).toBeVisible();
    await expect(page.getByText("12 Rashbehari Avenue")).toBeVisible();
    await expect(page.getByText("Near Lake Mall")).toBeVisible();
    await expect(page.getByRole("link", { name: "Call the customer" })).toHaveAttribute("href", `tel:${person.e164}`);
    await expect(page.getByRole("link", { name: "Open in maps" })).toHaveAttribute("href", /query=22\.5177,88\.3653$/);
    await expect(page.getByText(`Collect ${inr(first.total_paise)} in cash at the door.`)).toBeVisible();
    await noOverflow(page, "shop order");
    // Each press is one step; the customer's own view follows.
    for (const [button, status] of [["Accept", "accepted"], ["Start preparing", "preparing"], ["Packed", "ready_for_pickup"], ["Out for delivery", "out_for_delivery"], ["Delivered", "delivered"]] as const) {
      await page.getByRole("button", { name: button, exact: true }).click();
      await expect(page.getByRole("button", { name: button, exact: true })).toHaveCount(0);
      expect((await call(customer, "GET", `/v1/orders/${first.id}`)).status).toBe(status);
    }
    await expect(page.getByText(`${inr(first.total_paise)} collected in cash.`)).toBeVisible();
    await expect(page.getByRole("button", { name: /Accept|Decline|Delivered/ }), "a delivered order has no next step").toHaveCount(0);
  });

  await test.step("an order is declined with a reason the customer is told; finished orders are under Done, and a reported problem shows on the order", async () => {
    // A second order is declined from its card, with a reason the customer is told.
    const second = await place(null);
    await page.goto("/vendor/orders");
    await cardOf(second).getByRole("button", { name: "Decline" }).click();
    const why = page.getByRole("dialog");
    await expect(why.getByRole("heading", { name: `Decline order ${second.number}?` })).toBeVisible();
    await expect(why.getByRole("button", { name: "Decline order" }), "no reason, no declining").toBeDisabled();
    await why.getByLabel("Why can you not take it?").fill("The rohu sold out this morning.");
    await why.getByRole("button", { name: "Decline order" }).click();
    await expect(why).toHaveCount(0);
    await expect(page.getByText("No new orders. One will appear here the moment it is placed.")).toBeVisible();
    const declined = await call(customer, "GET", `/v1/orders/${second.id}`);
    expect([declined.status, declined.decline_reason]).toEqual(["declined", "The rohu sold out this morning."]);
    await page.getByRole("radio", { name: "Done" }).click();
    await expect(cardOf(first).getByText("Delivered")).toBeVisible();
    await expect(cardOf(second).getByText("Declined")).toBeVisible();
    // The delivered one has no buttons left; a problem the customer reports shows on its page.
    await expect(cardOf(first).getByRole("button")).toHaveCount(0);
    await call(customer, "POST", `/v1/orders/${first.id}/issue`, { kind: "short_weight", note: "It weighed 850 g at home." });
    await cardOf(first).getByRole("link").click();
    await expect(page.getByRole("heading", { name: "The customer reported a problem" })).toBeVisible();
    await expect(page.getByText("Less fish than I paid for")).toBeVisible();
    await expect(page.getByText("It weighed 850 g at home.")).toBeVisible();
    await expect(page.getByText("MAACH is looking into it and may ring you.")).toBeVisible();
  });

  await test.step("the holiday switch, the delivery terms and the hours are saved and are what customers then see", async () => {
    await page.goto("/vendor/account");
    await expect(page.getByRole("heading", { name: "Account", level: 1 })).toBeVisible();
    await expect(page.getByText("Gariahat Fish Centre").first()).toBeVisible();
    // On holiday: closed to customers until it is switched off.
    await page.getByRole("switch", { name: "On holiday" }).click();
    await expect(page.getByRole("switch", { name: "On holiday", checked: true })).toBeVisible();
    await expect.poll(async () => (await shopFront()).shop.open_now, { message: "a shop on holiday is closed to customers", ...AT_ONCE }).toBe(false);
    await page.getByRole("switch", { name: "On holiday" }).click();
    await expect(page.getByRole("switch", { name: "On holiday", checked: false })).toBeVisible();
    // Delivery terms, in rupees.
    const deliveryForm = page.locator("form").filter({ has: page.getByRole("heading", { name: "Delivery" }) });
    await page.getByLabel("Delivery charge").fill("30");
    await page.getByLabel("Free for orders of at least").fill("800");
    await page.getByLabel("Smallest order you take").fill("200");
    await page.getByRole("button", { name: "Save delivery" }).click();
    await expect(deliveryForm.getByText("Saved.")).toBeVisible();
    const terms = async () => {
      const seen = (await shopFront()).shop;
      return [seen.delivery_fee_paise, seen.free_delivery_above_paise, seen.min_order_paise];
    };
    await expect.poll(terms, AT_ONCE).toEqual([3000, 80000, 20000]);
    await page.getByLabel("Delivery charge").fill("");
    await page.getByLabel("Smallest order you take").fill("");
    // "Saved." is still showing from the first time; the second is over when the API has answered it.
    const savedAgain = page.waitForResponse((r) => r.request().method() === "PATCH" && r.url().includes("/v1/vendor/"));
    await page.getByRole("button", { name: "Save delivery" }).click();
    expect((await savedAgain).ok()).toBe(true);
    await expect(deliveryForm.getByText("Saved.")).toBeVisible();
    await expect.poll(terms, { message: "no charge leaves nothing to waive", ...AT_ONCE }).toEqual([0, null, 0]);
    // Hours: a day that closes before it opens cannot be saved; a closed day can.
    await page.getByLabel("Monday: opens at").selectOption("06:00");
    await page.getByLabel("Monday: closes at").selectOption("05:00");
    await expect(page.getByText("On Monday the closing time must be after the opening time.")).toBeVisible();
    await expect(page.getByRole("button", { name: "Save hours" })).toBeDisabled();
    await page.getByLabel("Monday: closes at").selectOption("20:30");
    await page.getByLabel("Open on Sunday").uncheck();
    await page.getByRole("button", { name: "Save hours" }).click();
    await expect(page.locator("form").filter({ has: page.getByRole("heading", { name: "Opening hours" }) }).getByText("Saved.")).toBeVisible();
    const saved = await call(await tokenFor(OWNER_PHONE, "vendor"), "GET", "/v1/vendor/profile");
    expect(saved.hours.find((h: Json) => h.weekday === 1).closes.slice(0, 5)).toBe("20:30");
    expect(saved.hours.find((h: Json) => h.weekday === 0).closed).toBe(true);
    await noOverflow(page, "shop account");
  });

  await test.step("a customer's account and a number with no shop are each told where they stand, and get no shop screens", async () => {
    await page.getByRole("button", { name: "Sign out" }).click();
    await page.waitForURL("**/vendor/login**");
    // Someone signed in as a customer, in the customers' app, who opens the shop's address.
    await page.goto("/login?next=%2Faccount");
    await signIn(page, person.national);
    await page.waitForURL("**/account");
    await page.goto("/vendor");
    await expect(page.getByRole("heading", { name: "This is a customer's account" })).toBeVisible();
    await expect(page.getByRole("navigation"), "no shop tabs for a customer").toHaveCount(0);
    await page.getByRole("button", { name: "Sign out" }).click();
    await page.waitForURL("**/vendor/login**");
    // A number with no shop, signing in at the shop's door.
    await signIn(page, noShop.national);
    await expect(page.getByRole("heading", { name: "No shop on this number yet" })).toBeVisible();
  });

  await test.step("no console errors", async () => {
    expect(errors.filter((e) => !/401|403|404|409|Failed to load resource/.test(e))).toEqual([]);
  });
});
