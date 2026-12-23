import { expect, guideCase, manualCase, peopleTest } from "../src/fixtures.ts";

// Test guide group "People, sources and links".
// People and links need a second server (the share host) in the scenario;
// they stay fixme until those screens exist.

guideCase("pl-shared", "Shared with you", ["library", "artifact", "people"], async ({ app }) => {
  await app.gotoLibrary();
  await expect(app.heading("Shared with you")).toBeVisible();
  await app.row(/Onboarding flow v2/).click();
  await expect(app.page.getByText(/Shared with you by Mai Tran · .* · read-only/)).toBeVisible();
  await app.button("Remove from my library").click();
  await app.undo();
  await expect(app.crumbs).toContainText("Onboarding flow v2");
});

guideCase("pl-notify", "Someone shares with you", ["library", "people"], async ({ app }) => {
  await app.gotoLibrary();
  await expect(app.toast(/Mai Tran shared “Pricing page draft” with you/)).toBeVisible({ timeout: 20_000 });
  await app
    .toast(/Mai Tran shared/)
    .getByRole("button", { name: "Open" })
    .click();
  await expect(app.crumbs).toContainText("Pricing page draft");
});

peopleTest("share request actions fit their labels on a phone", async ({ app, page }) => {
  await app.gotoLibrary();
  const accept = page.getByRole("button", { name: "Accept this time" });
  await expect(accept).toBeVisible();
  await page.evaluate(() => document.fonts.ready);
  for (const width of [360, 411]) {
    await page.setViewportSize({ width, height: 800 });
    const lines = await accept.evaluate((button) => {
      const range = document.createRange();
      range.selectNodeContents(button);
      return range.getClientRects().length;
    });
    expect(lines, `at ${width}`).toBe(1);
  }
});

guideCase(
  "pl-consent",
  "Share request from someone new",
  ["library", "artifact", "people"],
  async ({ app, page }) => {
    await app.gotoLibrary();
    // A Public server where Alex Le sent you a canvas (seed-people.ts).
    const card = page.getByRole("region", { name: "Share requests" }).getByRole("listitem").filter({ hasText: "Alex Le" });
    await expect(card).not.toContainText("Launch checklist");
    await card.getByRole("button", { name: "Show title" }).click();
    await expect(card).toContainText("Launch checklist");
    await card.getByRole("button", { name: "Decline" }).click();
    await expect(app.toast(/isn't told/)).toBeVisible();
    await app.undo();
    await card.getByRole("button", { name: "Always accept" }).click();
    await app.settings("people");
    await expect(page.getByRole("listitem").filter({ hasText: "Alex Le" })).toBeVisible();
  },
  peopleTest,
);

guideCase("pl-people", "Who can send to you, and filter by person", ["settings", "library", "people"], async ({ app, page }) => {
  await app.settings("people");
  const who = page.getByRole("radiogroup", { name: "Who can send to you" });
  for (const r of await who.getByRole("radio").all()) {
    await r.check();
    await expect(app.toast(/./)).toBeVisible();
  }
  await app.gotoLibrary();
  await app.filter.click();
  await expect(app.menu.getByRole("menuitemradio", { name: "Mai Tran" })).toBeHidden();
  await app.pickFilter("Shared with you");
  await app.pickFilter("Mai Tran");
  await expect(app.resultLine).toContainText("Mai Tran");
});

guideCase("pl-send", "Send to a person", ["artifact", "canvas", "people"], async ({ app }) => {
  await app.open("u1");
  await app.moreMenu("Share");
  const dialog = app.dialog(/^Share/);
  await dialog.getByRole("textbox", { name: "Email or @handle" }).fill("@alex");
  await dialog.getByRole("button", { name: "Send" }).click();
  await expect(dialog).toContainText(/Alex Le.*just now/);
  await dialog.getByRole("textbox", { name: "Email or @handle" }).fill("someone@unknown.example");
  await dialog.getByRole("button", { name: "Send" }).click();
  await expect(dialog).toContainText(/expires in 14 days/);
  const alex = dialog.getByRole("list", { name: "Copies people have" }).getByRole("listitem").filter({ hasText: "Alex Le" });
  await alex.getByRole("button", { name: "Remove copy" }).click();
  await alex.getByRole("button", { name: "Remove copy" }).click();
  await expect(app.toast(/may have seen it/)).toBeVisible();
  await app.undo();
});

guideCase("pl-link", "Open a link", ["library", "artifact", "people"], async ({ app, page }) => {
  await app.gotoLibrary();
  const link = `${new URL(page.url()).origin}/a/${app.id("a1")}`;
  await app.add("Open a link");
  const dialog = app.dialog("Open a link");
  await dialog.getByRole("textbox", { name: "Link" }).fill("https://example.com/p/x");
  await dialog.getByRole("button", { name: "Open", exact: true }).click();
  await expect(dialog.getByRole("alert")).toHaveText("example.com isn't one of your sources.");
  await dialog.getByRole("textbox", { name: "Link" }).fill(link);
  await dialog.getByRole("button", { name: "Open", exact: true }).click();
  await expect(page).toHaveURL(link);
  await expect(dialog).toBeHidden();
  await app.gotoLibrary();
  await app.search.fill("example.com/p/x");
  await app.button("Add example.com as a source").click();
  await expect(app.dialog("Add a source").getByRole("textbox", { name: "Address" })).toHaveValue("example.com");
  await page.keyboard.press("Escape");
  await app.search.fill(link);
  await app.button("Open this link").click();
  await expect(page).toHaveURL(link);
});

guideCase("pl-signin", "Sources: sign in and out", ["settings", "library", "people", "sources"], async ({ app }) => {
  await app.settings("sources");
  await app.button("Sign out").first().click();
  await app.gotoLibrary();
  await expect(app.heading("Shared with you")).toBeHidden();
  await app.search.fill("cadenza.mutex.solutions/s/onboarding-flow-v2");
  await expect(app.button(/Sign in/).first()).toBeVisible();
});

guideCase("acct", "Finding sign-in", ["library", "sources"], async ({ app }) => {
  await app.gotoLibrary();
  await app.more.click();
  await expect(app.menu).toContainText(/Home/);
  await expect(app.menu).toContainText(/Mutex/);
  await app.page.keyboard.press("Escape");
  await expect(app.library).toContainText(/Sign in to .* to see what people shared with you|Shared with you/);
});

guideCase("pl-mode", "Server mode", ["settings", "publicMode"], async ({ app, page }) => {
  await app.settings("server-mode");
  const mode = page.getByRole("radiogroup", { name: "Server mode" });
  await expect(mode.getByRole("radio", { name: /Local/ })).toBeChecked();
  await expect(page.getByText(/no login/i)).toBeVisible();
  await mode.getByRole("radio", { name: /Public/ }).check();
  await expect(page.getByRole("button", { name: "Invite" })).toBeVisible();
  await mode.getByRole("radio", { name: /Local/ }).check();
});

guideCase("au-sso", "Company SSO", ["settings", "publicMode"], async ({ page }) => {
  // Company SSO is a server setting: it lives in /admin → Sign-up and sign-in (v0.2.7).
  await page.goto("/admin/signin");
  await page.getByRole("button", { name: /Company SSO/ }).click();
  const issuer = page.getByRole("textbox", { name: /Issuer/ });
  await issuer.fill("http://sso.acme.dev");
  // The address is checked when you save.
  await page.getByRole("button", { name: "Save" }).click();
  await expect(page.getByText(/https/).first()).toBeVisible();
  await issuer.fill("https://sso.acme.dev/realms/acme");
  await page.getByRole("switch", { name: "SSO only" }).click();
  await page.getByRole("button", { name: "Save" }).click();
  await expect(page.getByText(/SSO only/)).toBeVisible();
});

guideCase("au-devices", "Signed-in devices and security log", ["settings", "publicMode"], async ({ app, page }) => {
  await app.settings("sign-in");
  await page.getByRole("button", { name: "Sign out everywhere else" }).click();
  await expect(app.toast(/./)).toContainText(/Undo/);
  await app.undo();
  await page.getByRole("button", { name: "Security log" }).click();
  await expect(app.dialog()).toContainText(/sign-in/i);
});

guideCase("au-page", "Sign-in page", ["publicMode"], async ({ page }) => {
  await page.context().clearCookies();
  await page.goto("/signin");
  const options = page.getByRole("button");
  await expect(options.first()).toContainText(/passkey/i);
  await page.getByRole("textbox", { name: /email/i }).fill("nobody@example.com");
  await page.getByRole("button", { name: /email/i }).click();
  const reply = await page.getByRole("status").textContent();
  await page.getByRole("textbox", { name: /email/i }).fill("long@example.com");
  await page.getByRole("button", { name: /email/i }).click();
  await expect(page.getByRole("status")).toHaveText(reply!);
});

guideCase("perm-person", "Review one person", ["settings", "people"], async ({ app, page }) => {
  await app.settings("people");
  await page.getByRole("button", { name: /Mai Tran/ }).click();
  const person = app.dialog(/Mai Tran/);
  await expect(person).toContainText("Checkout copy rules");
  await person.getByRole("button", { name: /Remove Checkout copy rules/ }).click();
  await app.undo();
  await person.getByRole("switch", { name: "Always accept from Mai Tran" }).click();
  await person.getByRole("button", { name: "Block" }).click();
  await app.undo();
});

guideCase("perm-all", "Review all permissions", ["settings"], async ({ app, page }) => {
  const revoke = await app.grant("a1", "macbook");
  await app.settings("access");
  await page.getByRole("button", { name: "Review all permissions" }).click();
  const dialog = app.dialog("All permissions");
  await expect(dialog.getByRole("heading", { name: /macbook/ })).toBeVisible();
  await dialog.getByRole("button", { name: /^Remove .* from Checkout redesign$/ }).click();
  await expect(app.toast("“Checkout redesign” follows the level again")).toBeVisible();
  await app.undo();
  await expect(dialog.getByRole("link", { name: "Checkout redesign" })).toBeVisible();
  await revoke();
});

guideCase("file-export", "Export as a file", ["artifact", "files"], async ({ app, page }) => {
  await app.open("a1");
  await app.moreMenu("Export as a file");
  const dialog = app.dialog("Export as a file");
  await expect(dialog).toContainText("checkout-redesign.cadenza");
  await expect(dialog).toContainText(/pass it on/);
  const download = page.waitForEvent("download");
  await dialog.getByRole("button", { name: "Save file" }).click();
  expect((await download).suggestedFilename()).toBe("checkout-redesign.cadenza");
});

guideCase("file-open", "Open a .cadenza file", ["library", "files", "people"], async ({ app, page }) => {
  // A real signed file from someone new: the share host's owner exports one.
  const file = await app.fileFromSomeoneElse("Roadmap, Q1", "Mai Tran");
  await app.gotoLibrary();
  await app.add("Open a .cadenza file");
  const sheet = app.dialog("Open a .cadenza file");
  const chooser = page.waitForEvent("filechooser");
  await sheet.getByText("Choose a file").click();
  await (await chooser).setFiles({ name: file.name, mimeType: "application/octet-stream", buffer: file.buffer });
  await expect(sheet).toContainText(/Mai Tran .* is new to you/);
  await sheet.getByRole("button", { name: "Open it" }).click();
  await expect(page.getByText(/From a file · Mai Tran · read-only/)).toBeVisible();
});

manualCase("pl-applinks", "Links open the app", "App Links need the native app on a phone; covered by the phone app's e2e flow");
