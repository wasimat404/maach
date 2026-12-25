// A shop registering itself. Two new numbers each register a shop; the seed
// admin approves one and turns the other down through the API.
import { call, tokenFor } from "../support/api";
import { ADMIN_PHONE, DELHI, WEB } from "../support/env";
import { expect, test } from "../support/fixtures";
import { consoleErrors, noOverflow, signIn } from "../support/page";

// The stall, a few steps from the middle of Gariahat.
const STALL = { latitude: 22.5186, longitude: 88.3659 };

test.use({ permissions: ["geolocation"], geolocation: DELHI });

test("a shop registers, sends its documents, and is approved or turned down", async ({ page, context, newPerson }) => {
  const first = newPerson();
  const other = newPerson();
  const admin = await tokenFor(ADMIN_PHONE, "customer");
  const errors = consoleErrors(page);

  await test.step("a number with no shop is offered the form, which starts from that number and says what is missing", async () => {
    await page.goto("/vendor/login");
    await signIn(page, first.national);
    await expect(page.getByRole("heading", { name: "No shop on this number yet" })).toBeVisible();
    await page.getByRole("link", { name: "Register your shop" }).click();
    await page.waitForURL("**/vendor/register");
    await expect(page.getByText("Tell MAACH about your shop.", { exact: false })).toBeVisible();
    await expect(page.getByLabel("Your shop's mobile number"), "the number that signed in is offered as the shop's").toHaveValue(first.national);
    await expect(page.getByLabel("City")).toHaveValue("Kolkata");
    // Sent empty: each thing missing is said beside where it goes, and nothing is sent.
    await page.getByRole("button", { name: "Send to MAACH" }).click();
    for (const problem of ["Give your shop's name: 3 letters at least.", "Give your shop's address.", "A PIN code has 6 digits.", "Set where your shop is."]) {
      await expect(page.getByText(problem)).toBeVisible();
    }
    await noOverflow(page, "registration form");
  });

  let owner = "";
  let shop: { id: string; name: string; status: string; pincode: string; delivery_radius_m: number; description: string; location: { lat: number; lng: number } };
  await test.step("a shop pinned outside the cities MAACH serves is refused in plain words; pinned at its stall it is sent for checking", async () => {
    await page.getByLabel("Your shop's name").fill("Rashbehari Fish Corner");
    await page.getByLabel("A line about your shop (optional)").fill("River fish every morning, cut the way you ask.");
    await page.getByLabel("Address", { exact: true }).fill("Stall 22, Rashbehari Avenue");
    await page.getByLabel("PIN code").fill("700029");
    await page.getByLabel("You will deliver within").selectOption("3000");
    // The phone is in Delhi: the shop is pinned there, and MAACH does not serve it.
    await page.getByRole("button", { name: "Use where I am now" }).click();
    await expect(page.getByText("Your shop's spot is set.")).toBeVisible();
    await page.getByRole("button", { name: "Send to MAACH" }).click();
    await expect(page.getByRole("alert").filter({ hasText: /Kolkata, Howrah, Salt Lake and New Town/ })).toBeVisible();
    // At the stall in Gariahat it goes through.
    await context.setGeolocation(STALL);
    await page.getByRole("button", { name: "Set it again" }).click();
    await expect(page.getByRole("button", { name: "Set it again" })).toBeVisible();
    await page.getByRole("button", { name: "Send to MAACH" }).click();
    await expect(page.getByText("Your shop's details are with MAACH. Now add your documents.")).toBeVisible();
    owner = await tokenFor(first.e164, "vendor");
    shop = await call(owner, "GET", "/v1/vendor/profile");
    expect([shop.name, shop.status, shop.pincode, shop.delivery_radius_m, shop.description]).toEqual(["Rashbehari Fish Corner", "pending_review", "700029", 3000, "River fish every morning, cut the way you ask."]);
    expect(Math.abs(shop.location.lat - STALL.latitude) < 1e-6 && Math.abs(shop.location.lng - STALL.longitude) < 1e-6, "pinned where the phone stood").toBe(true);
  });

  const rows = page.locator("section[aria-labelledby='documents-heading'] ul > li");
  await test.step("documents go from the phone to the bucket and are listed with where they stand; a file that is not one is refused before it is sent", async () => {
    await expect(page.getByRole("heading", { name: "Your documents" })).toBeVisible();
    await expect(rows).toHaveCount(5);
    await expect(rows.filter({ hasText: "Not sent yet" })).toHaveCount(5);
    const uploads: (string | undefined)[] = [];
    page.on("request", (req) => {
      if (req.method() === "PUT" && req.url().includes("/uploads/")) uploads.push(req.headers()["content-type"]);
    });
    const licence = rows.filter({ hasText: "Trade licence" });
    await page.locator("input[data-kind='trade_license']").setInputFiles({ name: "licence.pdf", mimeType: "application/pdf", buffer: Buffer.from("%PDF-1.7 trade licence of Rashbehari Fish Corner") });
    await expect(licence.getByText("With MAACH, being checked")).toBeVisible();
    await expect(licence.getByRole("button", { name: "Choose a file: Trade licence" })).toBeVisible();
    await expect(licence.getByRole("button")).toHaveText("Send another");
    // What is not a document is refused on the phone, before anything is sent.
    const fssai = rows.filter({ hasText: "FSSAI licence" });
    await page.locator("input[data-kind='fssai']").setInputFiles({ name: "notes.txt", mimeType: "text/plain", buffer: Buffer.from("not a licence") });
    await expect(fssai.getByText("Send a PDF, a JPEG or a PNG.")).toBeVisible();
    expect(uploads, "the text file went nowhere").toEqual(["application/pdf"]);
    const picture = await page.screenshot({ type: "png" });
    await page.locator("input[data-kind='fssai']").setInputFiles({ name: "fssai.png", mimeType: "image/png", buffer: picture });
    await expect(fssai.getByText("With MAACH, being checked")).toBeVisible();
    expect(uploads).toEqual(["application/pdf", "image/png"]);
    const onFile = (await call(owner, "GET", "/v1/vendor/documents")).items;
    expect(onFile.map((d: { kind: string; status: string }) => [d.kind, d.status])).toEqual([["fssai", "pending"], ["trade_license", "pending"]]);
    await noOverflow(page, "documents");
  });

  await test.step("the shop waits behind a card that leads back to its documents, and once MAACH approves it the shop's own screens open", async () => {
    await page.getByRole("button", { name: "Done for now" }).click();
    await expect(page.getByRole("heading", { name: "Your shop is being checked" })).toBeVisible();
    await page.getByRole("link", { name: "Your details and documents" }).click();
    await expect(page.getByRole("heading", { name: "Your documents" })).toBeVisible();
    await expect(rows.filter({ hasText: "With MAACH, being checked" }), "what was sent is still listed on coming back").toHaveCount(2);
    await call(admin, "POST", `/v1/admin/vendors/${shop.id}/approve`);
    await page.goto("/vendor");
    await expect(page.getByRole("heading", { name: "Rashbehari Fish Corner", level: 1 })).toBeVisible();
    await expect(page.getByRole("navigation", { name: "Shop sections" })).toBeVisible();
    // An approved shop has no business on the registration screen.
    await page.goto("/vendor/register");
    await page.waitForURL(WEB + "/vendor");
  });

  await test.step("a shop that was turned down is told why, corrects its details in the same form and is sent for checking again", async () => {
    await page.goto("/vendor/account");
    await page.getByRole("button", { name: "Sign out" }).click();
    await page.waitForURL("**/vendor/login**");
    const second = await tokenFor(other.e164, "vendor");
    const refused = await call(second, "POST", "/v1/vendor/register", { name: "Fish", phone: other.e164, line1: "Somewhere", city: "Kolkata", pincode: "700029", lat: STALL.latitude, lng: STALL.longitude });
    await call(admin, "POST", `/v1/admin/vendors/${refused.id}/reject`, { reason: "The name and address are not enough to find the shop." });
    await signIn(page, other.national);
    await expect(page.getByRole("heading", { name: "Your shop was not approved" })).toBeVisible();
    await expect(page.getByText("What MAACH said: The name and address are not enough to find the shop.")).toBeVisible();
    await page.getByRole("link", { name: "Correct it and send again" }).click();
    await expect(page.getByText("MAACH could not approve your shop as it was.", { exact: false })).toBeVisible();
    await expect(page.getByLabel("Your shop's name"), "the form opens on what was sent").toHaveValue("Fish");
    await page.getByLabel("Your shop's name").fill("Jodhpur Park Fish Stall");
    await page.getByLabel("Address", { exact: true }).fill("Shop 4, Jodhpur Park Market");
    await page.getByRole("button", { name: "Send to MAACH" }).click();
    await expect(page.getByText("Your shop's details are with MAACH. Now add your documents.")).toBeVisible();
    const again = await call(second, "GET", "/v1/vendor/profile");
    expect([again.id, again.name, again.status]).toEqual([refused.id, "Jodhpur Park Fish Stall", "pending_review"]);
  });

  await test.step("the same in Hindi", async () => {
    await context.addCookies([{ name: "maach.lang", value: "hi", url: WEB }]);
    await page.reload();
    await expect(page.getByRole("heading", { name: "आपके दस्तावेज़" })).toBeVisible();
    await expect(page.getByText("ट्रेड लाइसेंस")).toBeVisible();
    await noOverflow(page, "documents in Hindi");
  });

  await test.step("no console errors", async () => {
    expect(errors.filter((e) => !/401|403|404|409|422|Failed to load resource/.test(e))).toEqual([]);
  });
});
