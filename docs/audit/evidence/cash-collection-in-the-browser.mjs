// Browser check of recording cash, against a stack of the cash-and-ledger
// branch on its own ports. A customer places two cash orders through the API;
// the shop's owner takes them to the door in the browser and records the cash:
// one in full, one short. The customer then looks at both.
import { chromium } from "playwright";
import assert from "node:assert/strict";

const WEB = process.env.WEB ?? "http://localhost:3480";
const API = process.env.API ?? "http://localhost:8480";
const MAIL = "http://localhost:8025";
const OWNER = "9000000002";
const CUSTOMER = "98123" + String(Math.floor(Math.random() * 90000) + 10000);
const out = process.argv[2];
const ok = (name) => console.log("ok  " + name);

// The mail catcher is shared with other runs on this machine, so a code is
// found by who it was sent to and when, and nothing is ever deleted from it.
async function codeFor(national, since) {
  for (let i = 0; i < 60; i++) {
    const found = await (await fetch(`${MAIL}/api/v1/search?query=${encodeURIComponent(`to:91${national}@sms.maach.local`)}`)).json();
    const fresh = (found.messages ?? []).filter((m) => new Date(m.Created).getTime() >= since - 1000);
    if (fresh.length > 0) {
      const msg = await (await fetch(`${MAIL}/api/v1/message/${fresh[0].ID}`)).json();
      return msg.Text.match(/\b(\d{6})\b/)[1];
    }
    await new Promise((r) => setTimeout(r, 250));
  }
  throw new Error("no code arrived for " + national);
}
async function tokenFor(national, role) {
  const phone = "+91" + national;
  const since = Date.now();
  const asked = await fetch(API + "/v1/auth/otp/request", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ phone }) });
  assert.equal(asked.status, 200, "otp request for " + phone);
  const { challenge } = await asked.json();
  const res = await fetch(API + "/v1/auth/otp/verify", {
    method: "POST", headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ phone, challenge, code: await codeFor(national, since), role }),
  });
  assert.equal(res.status, 200, "otp verify for " + phone);
  return (await res.json()).access;
}
const call = async (token, method, path, body, headers = {}) => {
  const res = await fetch(API + path, { method, headers: { Authorization: "Bearer " + token, "Content-Type": "application/json", ...headers }, body: body ? JSON.stringify(body) : undefined });
  const text = await res.text();
  assert.ok(res.ok, `${method} ${path}: ${res.status} ${text}`);
  return text ? JSON.parse(text) : null;
};
const inr = (paise) => "₹" + (paise / 100).toLocaleString("en-IN");

// --- two orders, placed through the API ------------------------------------------------------------
const shop = await (await fetch(`${API}/v1/vendors/gariahat-fish-centre?lat=22.5177&lng=88.3653&limit=100`)).json();
const item = shop.items[0];
assert.ok(item, "the demo shop has something on sale (is it within its hours?)");
const customer = await tokenFor(CUSTOMER, "customer");
const address = await call(customer, "POST", "/v1/me/addresses", {
  label: "Home", line1: "12 Hindustan Park", city: "Kolkata", pincode: "700029", lat: 22.5177, lng: 88.3653,
});
const place = () => call(customer, "POST", "/v1/orders", {
  vendor_id: shop.shop.id, address_id: address.id, payment_method: "cod",
  items: [{ vendor_item_id: item.id, cut_code: item.cuts[0].code, quantity_grams: item.min_order_grams }],
}, { "Idempotency-Key": crypto.randomUUID() });
// The shop's balance before this run, to measure what the run adds to it.
const ownerBefore = await tokenFor(OWNER, "vendor");
const before = await call(ownerBefore, "GET", "/v1/vendor/stats");
const owedBefore = before.balance_paise;
const toRecordBefore = before.cash_to_record_count;
const first = await place();
const second = await place();
assert.equal(first.payment_status, "cod_due");
ok(`two cash orders placed: ${first.number} and ${second.number}, ${inr(first.total_paise)} each`);

const browser = await chromium.launch();
const errors = [];
const context = await browser.newContext({ viewport: { width: 360, height: 760 }, deviceScaleFactor: 2 });
const page = await context.newPage();
page.on("console", (m) => { if (m.type() === "error") errors.push(m.text()); });
page.on("pageerror", (e) => errors.push(String(e)));
const snap = async (name, opts = {}) => { await page.waitForTimeout(500); await page.screenshot({ path: `${out}/${name}.png`, ...opts }); };
async function noOverflow(where) {
  const extra = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
  assert.equal(extra, 0, `${where}: page is ${extra}px wider than the phone`);
}
async function signIn(national) {
  const since = Date.now();
  await page.getByLabel("Mobile number").fill(national);
  await page.getByRole("button", { name: "Send code" }).click();
  await page.getByLabel("Digit 1").click();
  await page.keyboard.type(await codeFor(national, since));
}

// --- the shop takes the first order to the door ----------------------------------------------------
await page.goto(`${WEB}/vendor/orders/${first.id}`);
await page.waitForURL("**/vendor/login**");
await signIn(OWNER);
await page.waitForURL(`**/vendor/orders/${first.id}`);
await page.getByRole("heading", { name: `Order ${first.number}` }).waitFor();
await page.getByText(`Collect ${inr(first.total_paise)} in cash at the door.`).waitFor();
assert.equal(await page.getByRole("heading", { name: "Cash at the door" }).count(), 0, "no cash desk before delivery");
for (const step of ["Accept", "Start preparing", "Packed", "Out for delivery", "Delivered"]) {
  await page.getByRole("button", { name: step, exact: true }).click();
}
await page.getByRole("heading", { name: "Cash at the door" }).waitFor();
await page.getByText(`The order came to ${inr(first.total_paise)}. How much did the customer pay?`).waitFor();
await page.getByText("Cash not recorded yet").waitFor();
await noOverflow("delivered, cash to record");
await snap("cash-01-asked");
ok("a delivered order is not shown as paid; the shop is asked what the customer paid");

// --- in full: one press ---
await page.getByRole("button", { name: `Took ${inr(first.total_paise)}` }).click();
await page.getByText(new RegExp(`^${inr(first.total_paise).replace("₹", "₹")} taken in cash, recorded `)).waitFor();
await page.getByText(`${inr(first.total_paise)} collected in cash.`).waitFor();
assert.equal(await page.getByRole("button", { name: /^Took / }).count(), 0, "nothing more to press once recorded");
await snap("cash-02-recorded");
ok("the whole bill is recorded with one press, and the desk becomes the record");

// --- the second order: short, which needs a reason -------------------------------------------------
const owner = await tokenFor(OWNER, "vendor");
for (const step of ["accept", "preparing", "ready", "out-for-delivery", "delivered"]) {
  await call(owner, "POST", `/v1/vendor/orders/${second.id}/${step}`);
}
await page.goto(`${WEB}/vendor`);
await page.getByText(`Taken today`).waitFor();
// What the shop owes is everything it has ever recorded, earlier runs
// included, so the figure is read from the API and its growth checked.
const stats = await call(owner, "GET", "/v1/vendor/stats");
const commission = Math.floor(((first.subtotal_paise + first.cutting_paise) * 1000 + 5000) / 10000);
assert.equal(stats.balance_paise, owedBefore - commission, "the first collection added its commission and nothing else");
await page.getByText(`You owe MAACH ${inr(-stats.balance_paise)} in commission.`).waitFor();
// The second order is delivered and unrecorded; a run that stopped half-way
// may have left others, so the count is the API's and must include this one.
assert.ok(stats.cash_to_record_count >= 1 && stats.cash_to_record_count === toRecordBefore + 1, "one more delivery to record than before");
const toRecord = stats.cash_to_record_count === 1 ? "1 delivery with cash to record" : `${stats.cash_to_record_count} deliveries with cash to record`;
await page.getByText(toRecord).waitFor();
await noOverflow("shop home");
await snap("cash-03-home");
ok("the shop's home counts the delivery still to record, and says what it owes in commission");

await page.getByRole("link", { name: new RegExp(toRecord) }).click();
await page.waitForURL("**/vendor/orders?pile=cash");
await page.getByRole("radio", { name: "Cash" }).waitFor();
assert.equal(await page.getByRole("radio", { name: "Cash" }).getAttribute("aria-checked"), "true");
await page.getByRole("heading", { name: second.number }).waitFor();
assert.equal(await page.getByRole("heading", { name: first.number }).count(), 0, "the recorded order is not in the cash pile");
await noOverflow("cash pile");
await snap("cash-04-pile");
await page.locator("article", { hasText: second.number }).getByRole("link", { name: /Cash not recorded yet/ }).click();
await page.waitForURL(`**/vendor/orders/${second.id}**`);
ok("the cash pile holds the delivery whose cash is not recorded, not the one that is, and leads to it");

await page.getByRole("button", { name: "A different amount" }).click();
await page.getByRole("button", { name: "Record it" }).click();
await page.getByRole("alert").filter({ hasText: "Enter the amount in rupees" }).waitFor();
const short = first.total_paise - 2000;
await page.getByLabel("Cash taken, in rupees").fill(String(first.total_paise / 100 + 5));
await page.getByRole("button", { name: "Record it" }).click();
await page.getByRole("alert").filter({ hasText: "That is more than the order came to" }).waitFor();
await page.getByLabel("Cash taken, in rupees").fill(String(short / 100));
await page.getByRole("button", { name: "Record it" }).click();
await page.getByRole("alert").filter({ hasText: "Say why less than the bill was taken." }).waitFor();
await snap("cash-05-needs-reason");
await page.getByLabel("Why less than the bill?").fill("Said the fish was under weight");
await page.getByRole("button", { name: "Record it" }).click();
await page.getByText(`${inr(short)} taken of ${inr(second.total_paise)}. MAACH support will settle the difference.`).waitFor();
await page.getByText("Reason given: Said the fish was under weight").waitFor();
await noOverflow("short collection");
await snap("cash-06-short");
ok("a slip, too much, and less with no reason are each stopped; less with its reason is recorded as short");

// --- the customer sees what was recorded -----------------------------------------------------------
const seen = await call(customer, "GET", `/v1/orders/${second.id}`);
assert.equal(seen.payment_status, "cod_short");
assert.equal(seen.cash.collected_paise, short);
const inbox = await call(customer, "GET", "/v1/me/notifications");
const told = inbox.items.filter((n) => n.kind === "cash_recorded");
assert.equal(told.length, 2, "one notice per collection");
assert.ok(told.some((n) => n.body.includes(inr(short)) && n.body.includes("report a problem")), "the short one says both figures");

const mine = await browser.newContext({ viewport: { width: 360, height: 760 }, deviceScaleFactor: 2 });
const mypage = await mine.newPage();
mypage.on("console", (m) => { if (m.type() === "error") errors.push(m.text()); });
await mypage.goto(`${WEB}/login?next=${encodeURIComponent("/orders/" + second.id)}`);
{
  const since = Date.now();
  await mypage.getByLabel("Mobile number").fill(CUSTOMER);
  await mypage.getByRole("button", { name: "Send code" }).click();
  await mypage.getByLabel("Digit 1").click();
  await mypage.keyboard.type(await codeFor(CUSTOMER, since));
}
await mypage.waitForURL(`**/orders/${second.id}`);
await mypage.getByText(`The shop recorded ${inr(short)} in cash of ${inr(second.total_paise)}. If that is not what you paid, report a problem.`).waitFor();
await mypage.screenshot({ path: `${out}/cash-07-customer-short.png`, fullPage: true });
await mypage.goto(`${WEB}/orders/${first.id}`);
await mypage.getByText(`The shop recorded ${inr(first.total_paise)} in cash.`).waitFor();
await mypage.goto(`${WEB}/orders/${first.id}/receipt`);
await mypage.getByText(/Cash on delivery · Paid/).waitFor();
await mypage.goto(`${WEB}/orders/${second.id}/receipt`);
await mypage.getByText(new RegExp(`Cash on delivery · ${inr(short).replace("₹", "₹")} paid`)).waitFor();
ok("the customer's order and receipt show what the shop recorded, for both orders");

const real = errors.filter((e) => !/401|403|404|409|422|Failed to load resource/.test(e));
assert.deepEqual(real, [], "console errors");
ok("no console errors");
await browser.close();
