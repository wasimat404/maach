// The customer's screens in Bengali and in Hindi.
//
// For each language a browser set to it visits every customer screen, and the
// check fails if a screen still has an English word on it that is not
// something a person typed (a shop's name and description, an address) or a
// proper noun the app keeps in Latin letters. It also checks that the choice
// is remembered, reaches the server, and changes the words without a reload.
import type { Page } from "@playwright/test";
import { browse, call, placeOrder, tokenFor } from "../support/api";
import { AT_GARIAHAT, OWNER_PHONE, WEB } from "../support/env";
import { expect, test } from "../support/fixtures";
import { codeFor, forgetCodes } from "../support/mail";
import { consoleErrors, offers, shopItems } from "../support/page";

const LANGUAGES = [
  { code: "bn", locale: "bn-IN", own: /[ঀ-৿]/, gariahat: "গড়িয়াহাট", ilish: "ইলিশ", name: "বাংলা" },
  { code: "hi", locale: "hi-IN", own: /[ऀ-ॿ]/, gariahat: "गड़ियाहाट", ilish: "हिल्सा", name: "हिन्दी" },
];

// The app's own name; the three languages as each names itself; and the am/pm
// the browser's own date formatting writes in Latin for Bengali.
const KEPT = ["MAACH", "maach", "English", "AM", "PM", "am", "pm"];

/** What a person typed, which no language setting translates. */
async function typedByPeople(): Promise<Set<string>> {
  const typed = new Set(["12 Rashbehari Avenue", "Kolkata", "700029", "Ring twice"]);
  for (const shop of (await browse(`/v1/vendors?${AT_GARIAHAT}`)).items) {
    typed.add(shop.name);
    if (shop.description) typed.add(shop.description);
    const page = await browse(`/v1/vendors/${shop.slug}`);
    for (const part of [page.shop.line1, page.shop.line2, page.shop.city]) if (part) typed.add(part);
  }
  return typed;
}

/** Every English word left on the screen, with the text it was found in. */
async function englishLeft(page: Page, typed: Set<string>): Promise<string[]> {
  const texts = await page.evaluate(() => {
    const found: string[] = [];
    const visible = (el: Element) => {
      const style = getComputedStyle(el);
      return style.display !== "none" && style.visibility !== "hidden";
    };
    const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
    for (let node = walker.nextNode(); node; node = walker.nextNode()) {
      const parent = node.parentElement;
      if (!parent || ["SCRIPT", "STYLE", "NOSCRIPT"].includes(parent.tagName) || !visible(parent)) continue;
      // A fish's English name is shown on purpose, as its second name, and says so.
      // What is hidden from a screen reader is decoration: a shop's initials in place of its picture.
      if (parent.closest("[lang='en'], [aria-hidden='true']")) continue;
      if (node.textContent!.trim()) found.push(node.textContent!.trim());
    }
    for (const el of document.querySelectorAll("[aria-label], [placeholder], [alt], [title]")) {
      if (el.closest("[lang='en']")) continue;
      for (const name of ["aria-label", "placeholder", "alt", "title"]) {
        const value = el.getAttribute(name);
        if (value && value.trim()) found.push(value.trim());
      }
    }
    return found;
  });
  const left: string[] = [];
  for (const text of texts) {
    let rest = text;
    for (const phrase of [...typed].sort((a, b) => b.length - a.length)) rest = rest.split(phrase).join(" ");
    // Order numbers ("MA-000123"), and a mobile number's "+91".
    rest = rest.replace(/\b[A-Z]{1,4}-\d+\b/g, " ");
    const words = (rest.match(/[A-Za-z][A-Za-z'’]+/g) ?? []).filter((w) => !KEPT.includes(w));
    if (words.length > 0) left.push(`${words.join(" ")}  ←  "${text.slice(0, 90)}"`);
  }
  return left;
}

/**
 * Waits until the screen has stopped changing: its words are the same on
 * three looks in a row. A list that is still loading, or a sheet still
 * sliding in, has not been judged yet.
 */
async function settled(page: Page): Promise<void> {
  let last = "";
  let same = 0;
  await expect(async () => {
    const now = await page.evaluate(() => document.body.innerText);
    same = now === last ? same + 1 : 0;
    last = now;
    expect(same, "the screen is still changing").toBeGreaterThanOrEqual(2);
  }).toPass({ intervals: [250], timeout: 20_000 });
}

for (const lang of LANGUAGES) {
  test.describe(lang.name, () => {
    test.use({ locale: lang.locale });

    test(`every customer screen reads in ${lang.code}`, async ({ page, context, newPerson }) => {
      const person = newPerson();
      const typed = await typedByPeople();

      // An address, an order on its way and something saved, so that no screen is empty.
      const customer = await tokenFor(person.e164, "customer");
      const home = await call(customer, "POST", "/v1/me/addresses", { label: "Ring twice", line1: "12 Rashbehari Avenue", city: "Kolkata", pincode: "700029", lat: 22.5177, lng: 88.3653 });
      const shopPage = await browse(`/v1/vendors/gariahat-fish-centre?${AT_GARIAHAT}`);
      const listing = (slug: string) => shopPage.items.find((i: { fish: { slug: string } }) => i.fish.slug === slug);
      const order = await placeOrder(customer, { vendor_id: shopPage.shop.id, address_id: home.id, items: [{ vendor_item_id: listing("rohu").id, cut_code: "whole", quantity_grams: 1000 }] });
      const owner = await tokenFor(OWNER_PHONE, "vendor");
      await call(owner, "POST", `/v1/vendor/orders/${order.id}/accept`);
      await call(customer, "PUT", `/v1/me/saved/fish/${listing("pabda").fish.id}`);
      await call(customer, "PUT", `/v1/me/saved/shops/${shopPage.shop.id}`);

      const errors = consoleErrors(page);
      const screens: string[] = [];
      /** Checks the screen showing now. */
      const check = async (name: string) => {
        await settled(page);
        expect(await page.evaluate(() => document.documentElement.lang), `${name}: <html lang>`).toBe(lang.code);
        expect(await englishLeft(page, typed), `${lang.code} ${name}: English left on the screen`).toEqual([]);
        expect(await page.evaluate(() => document.body.innerText), `${lang.code} ${name}: nothing in ${lang.name}`).toMatch(lang.own);
        const extra = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
        expect(extra, `${lang.code} ${name}: page is ${extra}px wider than the phone`).toBe(0);
        screens.push(name);
      };

      await test.step(`a browser set to ${lang.name} gets the first visit and the home screen in it`, async () => {
        // Asked for outside the page, so the header is given by hand: it is what a browser set to the language sends.
        const first = await fetch(WEB + "/", { headers: { "Accept-Language": `${lang.locale},${lang.code};q=0.9,en;q=0.8` } });
        expect((await first.text()).match(/<html lang="([a-z]+)"/)?.[1], "the server answers in the browser's language").toBe(lang.code);
        await page.goto("/");
        await expect(page.getByRole("radio", { name: lang.name })).toHaveAttribute("aria-checked", "true");
        await check("first-visit");
        await page.getByRole("button", { name: lang.gariahat, exact: true }).click();
        await expect(page.locator("section[aria-labelledby='nearby-heading'] li").first()).toBeVisible();
        await expect(page.locator("section[aria-labelledby='deals-heading'] li").first()).toBeVisible();
        await check("home");
        await expect(page.locator("section[aria-labelledby='nearby-heading'] h2"), "the area is named in the language").toContainText(lang.gariahat);
      });

      await test.step(`Explore, its filters, and a search typed in ${lang.name}`, async () => {
        await page.goto("/explore");
        const rows = offers(page);
        await expect(rows.first()).toBeVisible();
        await check("explore");
        await expect(rows.filter({ hasText: lang.ilish }).first(), "fish are named in the language").toBeVisible();
        await page.locator("section[aria-labelledby='choices-heading'] button").first().click();
        await expect(page.getByRole("dialog")).toBeVisible();
        await check("filter-sheet");
        await page.keyboard.press("Escape");
        await expect(page.getByRole("dialog")).toHaveCount(0);
        await page.locator("#explore-search").fill(lang.ilish);
        await expect(rows).toHaveCount(2);
        await check("search");
      });

      await test.step("a shop's page with its hours, and the cart", async () => {
        await page.goto("/v/gariahat-fish-centre");
        const items = shopItems(page);
        await expect(items.first()).toBeVisible();
        await page.locator("details summary").first().click();
        await check("shop");
        await items.filter({ hasText: lang.ilish }).first().locator("button").last().click();
        await page.goto("/cart");
        await expect(page.getByText(lang.ilish).first()).toBeVisible();
        await check("cart-signed-out");
      });

      await test.step("signing in with a code, and the priced cart", async () => {
        await page.goto("/login?next=%2Fcart");
        await expect(page.locator("input[type='tel']").first()).toBeVisible();
        await check("sign-in");
        await forgetCodes(person.e164);
        await page.locator("input[type='tel']").first().fill(person.national);
        await page.locator("form button[type='submit']").first().click();
        await expect(page.locator("[role='group'] input").first()).toBeVisible();
        await check("sign-in-code");
        await page.locator("[role='group'] input").first().click();
        await page.keyboard.type(await codeFor(person.e164));
        await page.waitForURL("**/cart");
        // The address is an option of a dropdown, which is in the page without being "visible".
        await expect(page.locator("select option").first()).toBeAttached();
        await expect(page.getByText(/₹\s?9\d\d/).first()).toBeVisible();
        await check("cart");
      });

      await test.step("account, addresses and the address form with its messages, saved, orders, an order, notifications", async () => {
        for (const [name, path, ready] of [
          ["account", "/account", "main ul li a"],
          ["addresses", "/account/addresses", "main li"],
          ["saved", "/account/saved", "section[aria-labelledby='saved-fish-heading'] li"],
          ["orders", "/orders", `a[href='/orders/${order.id}']`],
          ["order", `/orders/${order.id}`, "main h1"],
          ["notifications", "/notifications", "main li"],
        ] as const) {
          await page.goto(path);
          await expect(page.locator(ready).first()).toBeVisible();
          await check(name);
        }
        // The address form, opened from the book.
        await page.goto("/account/addresses");
        await page.locator("main button").last().click();
        await expect(page.getByRole("dialog")).toBeVisible();
        await page.getByRole("dialog").locator("button[type='submit']").click();
        await check("address-form");
        await page.keyboard.press("Escape");
      });

      await test.step("the title in the tab, which the server writes, is in the language", async () => {
        await page.goto("/orders");
        expect(await page.title(), "the tab's title").toMatch(lang.own);
      });

      await test.step("switching to English and back is immediate, and outlasts a reload", async () => {
        await page.goto("/account");
        const heading = page.getByRole("heading", { level: 1 });
        const inLanguage = await heading.innerText();
        await page.getByRole("radio", { name: "English" }).click();
        await page.waitForFunction(() => document.documentElement.lang === "en");
        await expect(heading).toHaveText("Your account");
        await page.reload();
        await expect(page.getByRole("heading", { level: 1, name: "Your account" })).toBeVisible();
        const cookie = (await context.cookies()).find((c) => c.name === "maach.lang");
        expect(cookie?.value).toBe("en");
        const asEnglish = await fetch(WEB + "/", { headers: { "Accept-Language": lang.locale, Cookie: "maach.lang=en" } });
        expect((await asEnglish.text()).match(/<html lang="([a-z]+)"/)?.[1], "the choice outranks what the browser asks for").toBe("en");
        await page.getByRole("radio", { name: lang.name }).click();
        await page.waitForFunction((code) => document.documentElement.lang === code, lang.code);
        await expect(heading).toHaveText(inLanguage);
      });

      await test.step("every screen was looked at, and none wrote an error to the console", async () => {
        expect(screens).toEqual([
          "first-visit", "home", "explore", "filter-sheet", "search", "shop", "cart-signed-out", "sign-in", "sign-in-code",
          "cart", "account", "addresses", "saved", "orders", "order", "notifications", "address-form",
        ]);
        expect(errors.filter((e) => !/401|Failed to load resource/.test(e)), `${lang.code}: console errors`).toEqual([]);
      });
    });
  });
}

test.describe("voice search", () => {
  test.use({ locale: "bn-IN", deviceScaleFactor: 1 });

  test("voice search listens in Bengali when the app is in Bengali", async ({ page, context }) => {
    await context.addInitScript(() => {
      const w = window as unknown as { __started: string[] };
      w.__started = [];
      class Fake extends EventTarget {
        lang = "";
        onend?: () => void;
        start() {
          w.__started.push(this.lang);
          setTimeout(() => this.onend?.(), 50);
        }
        abort() {}
      }
      Object.defineProperty(window, "webkitSpeechRecognition", { value: Fake, configurable: true });
      Object.defineProperty(window, "SpeechRecognition", { value: undefined, configurable: true });
    });
    await page.goto("/");
    await page.getByRole("button", { name: "গড়িয়াহাট", exact: true }).click();
    await page.goto("/explore");
    await page.locator("#explore-search + button, #explore-search ~ button").first().click();
    await expect.poll(() => page.evaluate(() => (window as unknown as { __started: string[] }).__started)).toEqual(["bn-IN"]);
  });
});
