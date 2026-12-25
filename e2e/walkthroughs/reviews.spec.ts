// Reviews with photographs. A customer's order is delivered through the API;
// the review is written in the browser, shows on the shop's page, and is
// taken down and put back by an admin.
import { browse, call, HOME_ADDRESS, placeOrder, shopTakes, tokenFor } from "../support/api";
import { ADMIN_PHONE, AT_GARIAHAT, OWNER_PHONE, S3, WEB } from "../support/env";
import { expect, test } from "../support/fixtures";
import { asShown, consoleErrors, noOverflow, signIn } from "../support/page";

// The review is hidden, looked for, shown again and looked for again, and
// each look may take as long as the app keeps a shop's page.
test.setTimeout(6 * 60_000);

test("a delivered order is reviewed with photographs, and an admin moderates the review", async ({ page, context, browser, newPerson }) => {
  const person = newPerson();

  // --- a delivered order, made through the API ---
  const customer = await tokenFor(person.e164, "customer");
  const home = await call(customer, "POST", "/v1/me/addresses", HOME_ADDRESS);
  const shop = await browse(`/v1/vendors/gariahat-fish-centre?${AT_GARIAHAT}`);
  const rohu = shop.items.find((i: { fish: { slug: string } }) => i.fish.slug === "rohu");
  const before = { average: shop.shop.rating_avg, count: shop.shop.rating_count as number };
  const order = await placeOrder(customer, { vendor_id: shop.shop.id, address_id: home.id, items: [{ vendor_item_id: rohu.id, cut_code: "whole", quantity_grams: 1000 }] });
  await shopTakes(await tokenFor(OWNER_PHONE, "vendor"), order.id);

  const errors = consoleErrors(page);

  // Two pictures to attach: screenshots of the home page, one of them far larger
  // than a review photograph is allowed to be, the way a phone's camera file is.
  await page.goto("/");
  const small = await page.screenshot({ type: "png" }); // 780 x 1688
  await page.setViewportSize({ width: 1400, height: 1200 });
  const large = await page.screenshot({ type: "jpeg", quality: 95 }); // 2800 x 2400
  await page.setViewportSize({ width: 390, height: 844 });

  const send = page.getByRole("button", { name: "Send review" });
  await test.step("the order as a whole is rated, and the fish and the delivery each on their own", async () => {
    await page.goto(`/login?next=${encodeURIComponent("/orders/" + order.id)}`);
    await signIn(page, person.national);
    await page.waitForURL("**/orders/" + order.id);
    await expect(page.getByRole("heading", { name: "How was your order from Gariahat Fish Centre?" })).toBeVisible();

    await expect(send, "nothing can be sent before the order is rated").toBeDisabled();
    await page.getByRole("radio", { name: "5 out of 5: Excellent" }).click();
    await page.getByRole("radio", { name: "The fish: 5 out of 5" }).click();
    await page.getByRole("radio", { name: "The delivery: 2 out of 5" }).click();
    await page.getByRole("radio", { name: "The delivery: 3 out of 5" }).click();
    await expect(page.getByRole("radio", { name: "The delivery: 3 out of 5" })).toHaveAttribute("aria-checked", "true");
    // A second tap on a chosen star takes that rating back; a third gives it again.
    await page.getByRole("radio", { name: "The fish: 5 out of 5" }).click();
    await expect(page.getByRole("radio", { name: "The fish: 5 out of 5" })).toHaveAttribute("aria-checked", "false");
    await page.getByRole("radio", { name: "The fish: 5 out of 5" }).click();
  });

  await test.step("photographs are made small as they are chosen; a text file is refused; three is the most", async () => {
    const files = page.locator("input[type='file']");
    const photos = page.locator("img[alt^='Photo ']");
    await files.setInputFiles([{ name: "counter.png", mimeType: "image/png", buffer: small }]);
    await expect(page.getByAltText("Photo 1 of your review")).toBeVisible();
    await files.setInputFiles([{ name: "IMG_2041.jpg", mimeType: "image/jpeg", buffer: large }]);
    await expect(page.getByAltText("Photo 2 of your review")).toBeVisible();
    // What is shown is what will be sent: already no longer than 1600 pixels a side.
    // (The file's type and size are checked further down, on the uploads themselves.)
    await expect.poll(() => photos.evaluateAll((imgs) => (imgs as HTMLImageElement[]).every((img) => img.complete && img.naturalWidth > 0))).toBe(true);
    const ready = await photos.evaluateAll((imgs) => (imgs as HTMLImageElement[]).map((img) => ({ width: img.naturalWidth, height: img.naturalHeight })));
    expect(ready).toHaveLength(2);
    expect(ready.every((photo) => Math.max(photo.width, photo.height) <= 1600), JSON.stringify(ready)).toBe(true);
    expect(Math.max(ready[1]!.width, ready[1]!.height), "the large one was brought down to 1600").toBe(1600);

    // Something that is not a picture is refused in words, and nothing is added.
    await files.setInputFiles([{ name: "notes.txt", mimeType: "text/plain", buffer: Buffer.from("not a picture") }]);
    await expect(page.getByText("That file is not a picture we can use.")).toBeVisible();
    await expect(photos).toHaveCount(2);

    // One can be taken off and another put in its place; three is the most.
    await page.getByRole("button", { name: "Remove photo 1" }).click();
    await expect(photos).toHaveCount(1);
    await files.setInputFiles([
      { name: "a.png", mimeType: "image/png", buffer: small },
      { name: "b.png", mimeType: "image/png", buffer: small },
      { name: "c.png", mimeType: "image/png", buffer: small },
    ]);
    await expect(photos).toHaveCount(3);
    await expect(page.getByRole("button", { name: "Add a photo" }), "no room for a fourth").toHaveCount(0);
    await page.getByRole("button", { name: "Remove photo 3" }).click();
    await expect(page.getByRole("button", { name: "Add a photo" })).toBeVisible();
    await noOverflow(page, "review form");
  });

  const thumbs = page.getByRole("button", { name: /^Open photo \d of 2$/ });
  await test.step("the review is sent with its two photographs and shows on the order at once", async () => {
    await page.getByLabel("Anything to add? (optional)").fill("Fresh, and cut the way we asked.");
    const uploads: { type: string | undefined }[] = [];
    page.on("request", (r) => {
      if (r.method() === "PUT" && r.url().startsWith(S3 + "/")) uploads.push({ type: r.headers()["content-type"] });
    });
    const reviewed = page.waitForResponse((r) => r.request().method() === "POST" && r.url().endsWith(`/v1/orders/${order.id}/review`));
    await send.click();
    expect((await reviewed).status()).toBe(201);
    await expect(page.getByRole("heading", { name: "Your review" })).toBeVisible();
    expect(uploads, "each photograph went straight to the bucket").toHaveLength(2);
    // The browser does not show a test the body of a file it uploads. Its type is
    // here; its size and that it is a JPEG were settled by the bucket taking it,
    // since the upload URL accepts exactly the bytes the API was told to expect.
    expect(uploads.every((sent) => sent.type === "image/jpeg")).toBe(true);
    await expect(page.getByText("The fish 5/5 · The delivery 3/5")).toBeVisible();
    await expect(page.getByText("Fresh, and cut the way we asked.")).toBeVisible();
    await expect(thumbs).toHaveCount(2);
    await expect.poll(() => page.locator("button[aria-label^='Open photo'] img").evaluateAll((imgs) => (imgs as HTMLImageElement[]).every((img) => img.complete && img.naturalWidth > 0))).toBe(true);
  });

  await test.step("a photograph opens larger and closes again", async () => {
    await thumbs.first().click();
    const big = page.getByRole("dialog").getByRole("img", { name: "Photo 1 of 2" });
    await expect(big).toBeVisible();
    await expect.poll(() => big.evaluate((img) => (img as HTMLImageElement).complete && (img as HTMLImageElement).naturalWidth > 0)).toBe(true);
    await page.getByRole("dialog").getByRole("button", { name: "Close" }).click();
    await expect(page.getByRole("dialog")).toHaveCount(0);
  });

  let kept: { id: string; photos: { url: string; width: number; height: number }[] };
  await test.step("what is kept is a plain JPEG, served from the bucket by a link", async () => {
    kept = (await call(customer, "GET", `/v1/orders/${order.id}`)).review;
    expect(kept.photos).toHaveLength(2);
    for (const photo of kept.photos) {
      const res = await fetch(photo.url);
      const bytes = Buffer.from(await res.arrayBuffer());
      expect(res.headers.get("content-type")).toBe("image/jpeg");
      expect(bytes[0] === 0xff && bytes[1] === 0xd8, "a JPEG").toBe(true);
      expect(!bytes.includes("Exif") && !bytes.includes("GPS"), "no camera metadata").toBe(true);
      expect(Math.max(photo.width, photo.height)).toBeLessThanOrEqual(1600);
    }
  });

  const said = page.locator("section[aria-labelledby='reviews-heading']");
  await test.step("the shop's page shows the review to everyone, with its photographs and without its author", async () => {
    await page.goto("/v/gariahat-fish-centre");
    await page.getByRole("heading", { name: "What customers say" }).scrollIntoViewIfNeeded();
    await expect(said.getByText("Fresh, and cut the way we asked.")).toBeVisible();
    await expect(said).toContainText(new RegExp(`${before.count + 1} review`), asShown);
    await expect(said).toContainText("The fish 5/5 · The delivery 3/5", asShown);
    await expect(said.getByRole("button", { name: /^Open photo/ })).toHaveCount(2);
    expect(await said.innerText(), "the review does not say who wrote it").not.toMatch(new RegExp(`${person.national}|Rashbehari`));
    await expect.poll(() => said.locator("img").evaluateAll((imgs) => (imgs as HTMLImageElement[]).every((img) => img.complete && img.naturalWidth > 0))).toBe(true);
    await noOverflow(page, "shop page");
  });

  const desk = await browser.newContext({ viewport: { width: 1200, height: 900 }, deviceScaleFactor: 1 });
  const admin = await desk.newPage();
  consoleErrors(admin, errors, "admin: ");
  const detail = admin.getByRole("dialog");
  await test.step("an admin sees the review on its order and takes it down", async () => {
    await admin.goto("/admin/orders");
    await signIn(admin, ADMIN_PHONE.slice(3));
    await admin.getByRole("button", { name: order.number }).click();
    await expect(detail.getByRole("heading", { name: "Review" })).toBeVisible();
    await expect(detail.getByText("5/5 overall · fish 5/5 · delivery 3/5")).toBeVisible();
    await expect(detail.locator("img")).toHaveCount(2);
    await detail.getByRole("button", { name: "Take this review down" }).click();
    await expect(detail.getByText(/Taken down .* Not on the shop's page and not in its rating\./)).toBeVisible();
  });

  await test.step("it is gone from the shop's page and its rating at once; its author still sees it, marked", async () => {
    // The API stops listing it, and counting it, at once.
    const listed = await browse("/v1/vendors/gariahat-fish-centre/reviews");
    expect(listed.items.some((r: { id: string }) => r.id === kept.id), "the public list still has it").toBe(false);
    expect((await browse("/v1/vendors/gariahat-fish-centre")).shop.rating_count, "a review that is down does not count").toBe(before.count);
    // A browser that loaded the list a moment ago may reuse it for half a minute, as with any change to a shop.
    await expect(async () => {
      await page.goto("/v/gariahat-fish-centre");
      await expect(page.getByRole("heading", { name: "What customers say" })).toBeVisible();
      await expect(said.locator("li, p").first()).toBeVisible();
      expect(await said.innerText()).not.toMatch(/cut the way we asked/);
    }).toPass({ timeout: 40_000 });
    await page.goto("/orders/" + order.id);
    await expect(page.getByText("MAACH has taken this review down. Only you can see it.")).toBeVisible();
  });

  await test.step("and it can be put back", async () => {
    await detail.getByRole("button", { name: "Put this review back" }).click();
    await expect(detail.getByText("Shown on the shop's page.")).toBeVisible();
    await expect.poll(async () => (await browse("/v1/vendors/gariahat-fish-centre")).shop.rating_count, { timeout: 40_000 }).toBe(before.count + 1);
  });

  await test.step("the same in Bengali", async () => {
    await context.addCookies([{ name: "maach.lang", value: "bn", url: WEB }]);
    // The review is back for everyone within the half minute a shop's page may be reused for.
    await expect(async () => {
      await page.goto("/v/gariahat-fish-centre");
      await page.getByRole("heading", { name: "ক্রেতারা যা বলছেন" }).scrollIntoViewIfNeeded();
      await expect(page.getByText("মাছ 5/5 · ডেলিভারি 3/5")).toBeVisible({ timeout: 3000 });
    }).toPass({ timeout: 40_000 });
  });

  await test.step("no console errors: the page's policy let the uploads and the pictures through and nothing else was asked of it", async () => {
    expect(errors.filter((e) => !/401|Failed to load resource/.test(e)), "console errors, which would include anything the content policy refused").toEqual([]);
    await desk.close();
  });
});
