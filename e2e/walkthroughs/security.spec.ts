// What keeps an account and a page safe: a sign-in link cannot lead off the
// site, signing out leaves nothing of the person behind, the page's content
// policy refuses injected script and being framed, and the API refuses the
// requests another website could send on a visitor's behalf.
import { API, GARIAHAT, WEB } from "../support/env";
import { expect, test } from "../support/fixtures";
import { codeFor, codesSentTo, forgetCodes } from "../support/mail";
import { shopItems, signIn, stored } from "../support/page";

test.use({ deviceScaleFactor: 1, permissions: ["geolocation"], geolocation: GARIAHAT });

test("sign-in links, sign-out, the content policy and cross-site requests", async ({ page, context, newPerson }) => {
  const customer = newPerson();
  const violations: string[] = [];
  page.on("console", (m) => {
    if (/Content Security Policy/i.test(m.text())) violations.push(m.text());
  });
  const dialog = page.getByRole("dialog");
  const json = { "Content-Type": "application/json" };

  await test.step("signing in through a link whose next resolves to another site lands on our own home page", async () => {
    // %09 is a tab. "/\t/example.com" starts with a slash, and a browser resolves it to https://example.com.
    await page.goto("/login?next=/%09/example.com/steal");
    await signIn(page, customer.national);
    await expect(page.getByRole("heading", { name: "Fresh fish from shops near you" })).toBeVisible();
    expect(new URL(page.url()).origin).toBe(WEB);
    expect(new URL(page.url()).pathname).toBe("/");
  });

  await test.step("already signed in, the same kinds of link still stay on the site", async () => {
    for (const next of ["//example.com", "/%5Cexample.com", "https:%2F%2Fexample.com", "/%0A/example.com"]) {
      await page.goto("/login?next=" + next);
      await page.waitForURL((u) => !u.pathname.startsWith("/login"));
      expect(new URL(page.url()).origin, next).toBe(WEB);
    }
  });

  const other = await context.newPage();
  await test.step("when the API cannot be told, sign-out says so and the person stays signed in", async () => {
    await page.goto("/account/addresses");
    await page.getByRole("button", { name: "Add an address" }).click();
    await dialog.getByLabel("Flat or house, and street").fill("12 Hindustan Park");
    await dialog.getByLabel("PIN code").fill("700029");
    await dialog.getByRole("button", { name: "Pin where I am now" }).click();
    await expect(dialog.getByText("Pinned to where you are now.")).toBeVisible();
    await dialog.getByRole("button", { name: "Save address" }).click();
    await expect(dialog).toHaveCount(0);
    await page.goto("/");
    await expect(page.getByRole("heading", { name: "Fish shops delivering to Home" })).toBeVisible();
    await page.goto("/v/gariahat-fish-centre");
    await shopItems(page).filter({ has: page.getByRole("heading", { name: "Rohu", exact: true }) }).getByRole("button", { name: "Add to cart" }).click();
    await expect(page.getByRole("link", { name: /1 item from Gariahat Fish Centre/ })).toBeVisible();
    let kept = await stored(page);
    expect(kept["maach.cart"] && kept["maach.place"] && kept["maach.signed-in"], "a signed-in customer has a cart and a place").toBeTruthy();
    expect(kept["maach.place"]).toMatch(/addressId/);

    // A second tab of the same browser, signed in through the shared cookie.
    await other.goto("/account");
    await expect(other.getByRole("button", { name: "Sign out" })).toBeVisible();

    // Signing out while the API cannot be reached must not pretend to have worked.
    await page.goto("/account");
    await page.route("**/v1/auth/logout", (route) => route.abort());
    await page.getByRole("button", { name: "Sign out" }).click();
    await expect(page.getByText("Could not sign you out. Check your connection and try again.")).toBeVisible();
    expect(new URL(page.url()).pathname).toBe("/account");
    await expect(page.getByRole("button", { name: "Sign out" })).toBeVisible();
    kept = await stored(page);
    expect(kept["maach.cart"] && kept["maach.signed-in"], "a failed sign-out leaves the session and the cart alone").toBeTruthy();
    await page.reload();
    await expect(page.getByText(/Signed in as/)).toBeVisible();
  });

  await test.step("a server error on sign-out is not taken for success either", async () => {
    await page.unroute("**/v1/auth/logout");
    await page.route("**/v1/auth/logout", (route) => route.fulfill({ status: 500, contentType: "application/json", body: '{"error":{"code":"internal","message":"x"}}' }));
    await page.getByRole("button", { name: "Sign out" }).click();
    await expect(page.getByText("Could not sign you out. Check your connection and try again.")).toBeVisible();
    await page.unroute("**/v1/auth/logout");
  });

  await test.step("signing out removes the cart, the saved address and the marker from the browser", async () => {
    await page.getByRole("button", { name: "Sign out" }).click();
    await expect(page.getByRole("heading", { name: "Fresh fish from shops near you" })).toBeVisible();
    const kept = await stored(page);
    expect(kept["maach.cart"], "the cart went with the person").toBeUndefined();
    expect(kept["maach.place"], "so did the address they were browsing from").toBeUndefined();
    expect(kept["maach.signed-in"]).toBeUndefined();
    await expect(page.getByRole("link", { name: /from Gariahat Fish Centre/ }), "no cart bar").toHaveCount(0);
  });

  await test.step("the other tab of the same browser is signed out at the same moment", async () => {
    // The other tab never called the API again; it was told.
    await expect(other.getByRole("heading", { name: "Sign in" })).toBeVisible({ timeout: 5000 });
  });

  await test.step("a reload does not bring the session back", async () => {
    await page.reload();
    await expect(page.getByRole("heading", { name: "Fresh fish from shops near you" })).toBeVisible();
    await page.goto("/account");
    await page.waitForURL(/\/login/);
  });

  await test.step("markup injected into a page cannot run script by a handler, a javascript: link or a frame, and cannot call another site", async () => {
    // A place that is only a neighbourhood is nobody's, and stays.
    await page.goto("/");
    await page.getByRole("button", { name: "Gariahat", exact: true }).click();
    await expect(page.getByRole("heading", { name: "Fish shops delivering to Gariahat" })).toBeVisible();
    expect((await stored(page))["maach.place"]).toMatch(/Gariahat/);

    // Markup that reaches a page from somewhere it should not, in the three
    // forms that run script without a <script> tag of ours: an event handler
    // in an attribute, a javascript: link, and a document inside a frame.
    const refusedBefore = violations.length;
    await page.evaluate(() => {
      const holder = document.createElement("div");
      holder.innerHTML =
        '<img src="/nothing-here.png" onerror="window.__handler = true">' +
        '<a id="js-link" href="javascript:window.__link = true">x</a>' +
        '<iframe srcdoc="<script>parent.__framed = true</scr' + 'ipt>"></iframe>';
      document.body.appendChild(holder);
      document.getElementById("js-link")!.click();
    });
    // The browser reports each refusal on the console. Once it has reported all three, none of them can still run.
    await expect.poll(() => violations.length - refusedBefore, "the browser reported the refusals").toBeGreaterThanOrEqual(3);
    const injected = await page.evaluate(async () => {
      let reached = true;
      try {
        await fetch("https://example.com/");
      } catch {
        reached = false;
      }
      const w = window as unknown as Record<string, unknown>;
      return { handler: w.__handler === true, link: w.__link === true, framed: w.__framed === true, reached };
    });
    expect(injected).toEqual({ handler: false, link: false, framed: false, reached: false });
  });

  await test.step("another page cannot show the app inside a frame", async () => {
    const framer = await context.newPage();
    const answered = framer.waitForResponse((r) => r.url() === `${WEB}/cart`);
    await framer.setContent(`<iframe id="f" src="${WEB}/cart" width="390" height="800"></iframe>`);
    // The app answers, and says in its headers that it must not be framed.
    const headers = (await answered).headers();
    expect(`${headers["content-security-policy"] ?? ""} ${headers["x-frame-options"] ?? ""}`).toMatch(/frame-ancestors|DENY|SAMEORIGIN/i);
    await framer.waitForLoadState("load");
    const inside = framer.frames().find((f) => f !== framer.mainFrame());
    const framedText = inside ? await inside.evaluate(() => document.body?.innerText ?? "").catch(() => "") : "";
    expect(framedText, "the app rendered inside another page's frame").not.toMatch(/cart|MAACH|Sign in/i);
    await framer.close();
  });

  const stranger = newPerson();
  await test.step("a cross-site form post cannot make the API send anyone a code", async () => {
    // What a form or a no-cors fetch on any site can send without asking: a
    // body that parses as JSON under a content type that is not JSON.
    const cross = await fetch(`${API}/v1/auth/otp/request`, {
      method: "POST",
      headers: { "Content-Type": "text/plain", Origin: "https://evil.example" },
      body: JSON.stringify({ phone: stranger.e164 }),
    });
    expect(cross.status).toBe(415);
    expect(await codesSentTo(stranger.e164)).toBe(0);
  });

  await test.step("and the preflight a JSON post needs is answered for no origin but the app's", async () => {
    const preflight = await fetch(`${API}/v1/auth/otp/request`, {
      method: "OPTIONS",
      headers: { Origin: "https://evil.example", "Access-Control-Request-Method": "POST", "Access-Control-Request-Headers": "content-type" },
    });
    expect(preflight.headers.get("access-control-allow-origin")).toBeNull();
  });

  await test.step("six wrong guesses from someone without the challenge leave the owner's code working", async () => {
    // A stranger who knows a number cannot use up its owner's code.
    await forgetCodes(customer.e164);
    const asked = await fetch(`${API}/v1/auth/otp/request`, { method: "POST", headers: json, body: JSON.stringify({ phone: customer.e164 }) });
    const { challenge } = (await asked.json()) as { challenge: string };
    const code = await codeFor(customer.e164);
    for (let i = 0; i < 6; i++) {
      const guess = await fetch(`${API}/v1/auth/otp/verify`, {
        method: "POST",
        headers: json,
        body: JSON.stringify({ phone: customer.e164, challenge: "AAAAAAAAAAAAAAAAAAAAAA", code: code === "000000" ? "000001" : "000000" }),
      });
      expect(guess.status).toBe(401);
    }
    const mine = await fetch(`${API}/v1/auth/otp/verify`, { method: "POST", headers: json, body: JSON.stringify({ phone: customer.e164, challenge, code }) });
    expect(mine.status).toBe(200);
  });

  await test.step("text the database cannot hold is a bad request, not a server error", async () => {
    for (const path of ["/v1/fish?q=ro%00hu", "/v1/search?lat=22.5177&lng=88.3653&q=%ff%fe"]) {
      expect((await fetch(API + path)).status, path).toBe(400);
    }
  });
});
