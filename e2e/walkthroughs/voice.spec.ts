// Voice search on Explore. Headless Chromium has no working speech
// recogniser, so the browser's SpeechRecognition is replaced by a stand-in
// that says what each check tells it to. This checks MAACH's side of the
// conversation: the button, the field, the search that follows and the wording
// of each failure. It does not check a real microphone or a real recogniser.
import type { BrowserContext, Page } from "@playwright/test";
import { PHONE, WEB } from "../support/env";
import { expect, test } from "../support/fixtures";
import { consoleErrors, offers } from "../support/page";

interface Script {
  say?: string[];
  error?: string;
}
interface Standing {
  __started: string[];
  __speech?: Script;
  /** When the sentence now being "spoken" would end, if nobody stopped it. */
  __until: number;
}

// The stand-in. window.__speech decides what the next start() leads to:
//   { say: ["show me", "show me some ilish fish"] }  interim results, then the end
//   { error: "not-allowed" }                          an error, then the end
// abort() ends it with the "aborted" error, as a real one does.
const STAND_IN = () => {
  const w = window as unknown as Standing;
  w.__started = [];
  w.__until = 0;
  type Heard = { resultIndex: number; results: unknown[] };
  class FakeRecognition extends EventTarget {
    lang = "";
    timers: ReturnType<typeof setTimeout>[] = [];
    onresult?: (e: Heard) => void;
    onerror?: (e: { error: string }) => void;
    onend?: () => void;
    start() {
      w.__started.push(this.lang);
      const script = w.__speech ?? {};
      this.timers = [];
      const later = (ms: number, fn: () => void) => this.timers.push(setTimeout(fn, ms));
      if (script.error) {
        const error = script.error;
        later(150, () => this.onerror?.({ error }));
        later(200, () => this.onend?.());
        return;
      }
      const say = script.say ?? [];
      w.__until = Date.now() + 250 * (say.length + 1);
      say.forEach((words, i, all) => {
        later(250 * (i + 1), () => {
          const result = Object.assign([{ transcript: words }], { isFinal: i === all.length - 1 });
          this.onresult?.({ resultIndex: 0, results: [result] });
        });
      });
      later(250 * (say.length + 1), () => this.onend?.());
    }
    abort() {
      this.timers.forEach(clearTimeout);
      setTimeout(() => {
        this.onerror?.({ error: "aborted" });
        this.onend?.();
      }, 20);
    }
  }
  Object.defineProperty(window, "webkitSpeechRecognition", { value: FakeRecognition, configurable: true });
  Object.defineProperty(window, "SpeechRecognition", { value: undefined, configurable: true });
};

const NO_RECOGNISER = () => {
  Object.defineProperty(window, "webkitSpeechRecognition", { value: undefined, configurable: true });
  Object.defineProperty(window, "SpeechRecognition", { value: undefined, configurable: true });
};

/** Opens Explore for Gariahat in a browser prepared by init. */
async function openExplore(context: BrowserContext, init: () => void, errors: string[]): Promise<Page> {
  await context.addInitScript(init);
  const page = await context.newPage();
  consoleErrors(page, errors);
  await page.goto("/");
  await page.getByRole("button", { name: "Gariahat", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Fish shops delivering to Gariahat" })).toBeVisible();
  await page.goto("/explore");
  await expect(offers(page).first()).toBeVisible();
  return page;
}

const speak = (page: Page, script: Script) => page.evaluate((s) => void ((window as unknown as Standing).__speech = s), script);
const searchBox = (page: Page) => page.evaluate(() => (document.getElementById("explore-search") as HTMLInputElement).value);

test("a fish can be searched for by saying its name", async ({ context, browser }) => {
  const errors: string[] = [];
  const page = await openExplore(context, STAND_IN, errors);
  const rows = offers(page);
  const box = page.getByLabel("Search for a fish");
  const mic = page.getByRole("button", { name: "Search by voice" });
  const stop = page.getByRole("button", { name: "Stop listening" });

  await test.step("where the browser can listen, the search field has a microphone", async () => {
    await expect(mic).toHaveAttribute("aria-pressed", "false");
    // The microphone sits inside the field and does not cover what is typed.
    const [fieldBox, micBox] = [(await box.boundingBox())!, (await mic.boundingBox())!];
    expect(micBox.x >= fieldBox.x && micBox.x + micBox.width <= fieldBox.x + fieldBox.width, "the microphone is inside the field").toBe(true);
    expect(parseFloat(await box.evaluate((el) => getComputedStyle(el).paddingRight)), "typed text stops short of it").toBeGreaterThanOrEqual(micBox.width);
  });

  await test.step("a spoken sentence shows as it is heard, then searches for the fish in it", async () => {
    const everything = await rows.count();
    await speak(page, { say: ["show me", "show me some ilish", "Show me some ilish fish, please."] });
    await mic.click();
    await expect(stop).toHaveAttribute("aria-pressed", "true");
    await expect(page.getByText("Listening. Say the name of a fish.")).toBeVisible();
    await expect.poll(() => searchBox(page)).toBe("show me some ilish");
    // Half a sentence is shown, not searched.
    expect(await rows.count(), "the list waits for the end of the sentence").toBe(everything);
    expect(page.url(), "and so does the address bar").not.toContain("q=");
    await expect(page.getByRole("heading", { name: "2 fresh choices" })).toBeVisible();
    await expect(box).toHaveValue("ilish");
    await expect(page).toHaveURL(/[?&]q=ilish$/);
    await expect(mic).toBeVisible();
    expect(await page.evaluate(() => (window as unknown as Standing).__started)).toEqual(["en-IN"]);
    expect((await rows.allInnerTexts()).every((t) => /Ilish/.test(t))).toBe(true);
  });

  await test.step("speaking again replaces the search, and typing still works", async () => {
    // What was said replaces what was there; the box can still be typed in after.
    await speak(page, { say: ["golda chingri"] });
    await mic.click();
    await page.waitForURL(/[?&]q=golda\+chingri$/);
    await expect(box).toHaveValue("golda chingri");
    // The best match leads; the other prawns the words also fit come after it.
    await expect(rows.first()).toContainText("Golda Chingri");
    await box.fill("rohu");
    await expect(page.getByRole("heading", { name: "2 fresh choices" })).toBeVisible();
  });

  await test.step("tapping again while listening stops it and leaves the search as it was", async () => {
    await speak(page, { say: ["pab", "pabda", "pabda", "pabda", "pabda", "pabda"] });
    await mic.click();
    await expect(stop).toBeVisible();
    await expect.poll(() => searchBox(page)).toBe("pab");
    await stop.click();
    await expect(mic).toBeVisible();
    await expect(box, "the field goes back to what was typed").toHaveValue("rohu");
    await expect(page.getByText(/did not catch|switched off|No microphone|needs a connection/i)).toHaveCount(0);
  });

  await test.step("each way listening can fail has its own plain sentence, which goes when the person types", async () => {
    for (const [error, sentence] of [
      ["not-allowed", /microphone is switched off for MAACH/],
      ["service-not-allowed", /microphone is switched off for MAACH/],
      ["audio-capture", /No microphone was found/],
      ["no-speech", /did not catch that/i],
      ["network", /needs a connection/],
    ] as const) {
      await speak(page, { error });
      await mic.click();
      await expect(page.getByText(sentence)).toBeVisible();
      await expect(box, error + " left the search alone").toHaveValue("rohu");
      await expect(mic).toBeVisible();
    }
    // Typing clears the sentence.
    await box.fill("katla");
    await expect(page.locator("body")).not.toContainText("needs a connection");
  });

  await test.step("silence is answered, not left hanging", async () => {
    // Nothing said at all ends the same way as "no-speech".
    await speak(page, { say: [] });
    await mic.click();
    await expect(page.getByText(/did not catch that/i)).toBeVisible();
  });

  await test.step("leaving Explore while it listens stops it", async () => {
    await speak(page, { say: ["a", "b", "c", "d", "e", "f", "g", "h"] });
    await mic.click();
    await expect(stop).toBeVisible();
    await page.getByRole("link", { name: "Home", exact: true }).first().click();
    await page.waitForURL(WEB + "/");
    // Had the recogniser been left running, its last word would have come by
    // now and the search that follows would have pulled the person back.
    await page.waitForFunction(() => Date.now() > (window as unknown as { __until: number }).__until + 500);
    expect(page.url(), "a late result pulled the person back").not.toContain("explore");
  });

  await test.step("a browser with no speech recognition is offered no microphone, and search works as before", async () => {
    const without = await browser.newContext(PHONE);
    const plain = await openExplore(without, NO_RECOGNISER, errors);
    await plain.getByLabel("Search for a fish").fill("ilish");
    await expect(plain.getByRole("heading", { name: "2 fresh choices" })).toBeVisible();
    // The search has run, so the screen has long since decided whether to offer a microphone.
    await expect(plain.getByRole("button", { name: "Search by voice" })).toHaveCount(0);
    await without.close();
  });

  await test.step("no console errors", async () => {
    expect(errors.filter((e) => !/401|Failed to load resource/.test(e))).toEqual([]);
  });
});
