import { bareTest, expect, guideCase, manualCase, peopleTest, sourcesTest, type Cadenza } from "../src/fixtures.ts";
import { sendCanvas } from "../src/seed-people.ts";

// Requests must reach page.route, not the service worker.
bareTest.use({ serviceWorkers: "block" });

// Test guide group "People, sources and links". The people cases run on a
// Public server with other accounts, the sources ones with a second source.

/** Answers the share request someone sent you, as the library's card does. */
async function decide({ owner }: Cadenza, from: string, decision: string): Promise<void> {
  const { items } = await owner.client.call("shared", {});
  const item = items.find((it) => it.from.name === from && it.state === "request");
  if (!item) throw new Error(`no share request from ${from}`);
  await owner.client.call("shared-decide", { params: { id: item.id }, body: { decision } });
}

guideCase(
  "pl-shared",
  "Shared with you",
  ["library", "people"],
  async ({ app, page }) => {
    await app.gotoLibrary();
    await app.moreMenu("Shared with you");
    await expect(page.getByRole("heading", { level: 1, name: "Shared with you" })).toBeVisible();
    const row = page.getByRole("list", { name: "Shared with you" }).getByRole("listitem").filter({ hasText: "Onboarding flow v2" });
    await expect(row).toContainText("Copy from Mai Tran");
    await row.getByRole("link").click();
    await expect(page.locator("header").getByRole("heading", { name: "Onboarding flow v2" })).toBeVisible();
    await expect(page.getByText(/Shared with you · read-only/).first()).toBeVisible();
  },
  peopleTest,
);

// The list's box cuts what sticks out of it, and only a browser shows whether it cuts a row's menu.
peopleTest("the last shared copy's menu opens whole on a wide screen", async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 900 });
  await page.goto("/shared");
  await page
    .getByRole("list", { name: "Shared with you" })
    .getByRole("listitem")
    .last()
    .getByRole("button", { name: /^More for/ })
    .click();
  await page.getByRole("menuitem", { name: "Report" }).click({ timeout: 5000 });
  await expect(page.getByRole("dialog", { name: /^Report/ })).toBeVisible();
});

// The copy's own page is drawn by the server and the question by the web app: only a browser sees both.
peopleTest("a copy someone sent you can be reported from its page after you accepted it", async ({ page, cadenza }) => {
  await page.goto("/shared");
  const row = page.getByRole("list", { name: "Shared with you" }).getByRole("listitem").filter({ hasText: "Onboarding flow v2" });
  await expect(row.getByRole("button", { name: "More for Onboarding flow v2" })).toBeVisible();
  await row.getByRole("link").click();
  await page.getByRole("link", { name: "Report this page" }).click();
  const dialog = page.getByRole("dialog", { name: "Report “Onboarding flow v2”?" });
  await dialog.getByRole("textbox").fill("Asks for my password");
  await dialog.getByRole("button", { name: "Report" }).click();
  await expect(dialog).toBeHidden();
  await expect(row).toBeVisible();
  const { reports } = await cadenza.owner.client.call("account-reports");
  const mine = reports.find((r) => r.reason.endsWith("Asks for my password"));
  const seen = await cadenza.owner.client.call("account-report", { params: { id: mine!.id } });
  expect(seen.snapshot).toContain("Onboarding flow v2\nVersion ");
  expect(seen.shown_at).toBeGreaterThan(0);
  expect(seen.seen_version).toBeUndefined();
});

peopleTest("a copy someone sent you can be removed from your library, with Undo", async ({ app, page, cadenza }) => {
  const lan = await cadenza.people!.join("lan", "Lan Do");
  await sendCanvas(lan.client, "Trip notes");
  await decide(cadenza, "Lan Do", "once");
  await app.gotoLibrary();
  await app.rowMenu(/Trip notes/, "Remove from my library");
  await expect(app.toast("Removed “Trip notes” from your library")).toBeVisible();
  await expect(app.row(/Trip notes/)).toBeHidden();
  await app.undo();
  await expect(app.row(/Trip notes/)).toBeVisible();

  // From the copy's own page, which the server draws: the web app asks first.
  await page.goto("/shared");
  const row = page.getByRole("list", { name: "Shared with you" }).getByRole("listitem").filter({ hasText: "Trip notes" });
  await row.getByRole("link").click();
  await page.getByRole("link", { name: "Remove from my library" }).click();
  const dialog = page.getByRole("dialog", { name: "Remove “Trip notes” from your library?" });
  await dialog.getByRole("button", { name: "Remove from my library" }).click();
  await expect(dialog).toBeHidden();
  await expect(row).toBeHidden();
});

guideCase(
  "pl-notify",
  "Someone shares with you",
  ["library", "people"],
  async ({ app, page, cadenza }) => {
    const kim = await cadenza.people!.join("kim", "Kim Ho");
    await sendCanvas(kim.client, "Hello");
    await decide(cadenza, "Kim Ho", "always");
    await app.gotoLibrary();
    await expect(app.row(/Hello/)).toBeVisible();
    await sendCanvas(kim.client, "Ferry timetable");
    const toast = app.toast(/Kim Ho shared “Ferry timetable” with you/);
    await expect(toast).toBeVisible({ timeout: 20_000 });
    await toast.getByRole("button", { name: "Open" }).click();
    await expect(page.locator("header").getByRole("heading", { name: "Ferry timetable" })).toBeVisible();
    await expect(page.getByText(/Shared with you · read-only/).first()).toBeVisible();
  },
  peopleTest,
);

peopleTest("share request actions fit their labels on a phone", async ({ app, page }) => {
  await app.gotoLibrary();
  const accept = page.getByRole("button", { name: "Accept once" });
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

peopleTest.describe("request actions on a touch screen", () => {
  peopleTest.use({ hasTouch: true, viewport: { width: 390, height: 844 } });
  peopleTest("gives every request action a full touch target", async ({ app, page }) => {
    await app.gotoLibrary();
    const actions = page.getByRole("region", { name: "Share requests" }).locator(".share-acts button");
    await expect(actions).toHaveCount(4);
    expect(Math.min(...(await actions.evaluateAll((all) => all.map((b) => b.getBoundingClientRect().height))))).toBeGreaterThanOrEqual(44);
  });
});

peopleTest("at double text the sender rule fits with all three choices", async ({ app, page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await app.settings("people");
  await page.addStyleTag({ content: "html{font-size:32px!important}" });
  const group = page.getByRole("radiogroup", { name: "Who can send to you" });
  await expect(group.getByRole("radio")).toHaveCount(3);
  const only = group.getByRole("radio", { name: "Only people you always accept" });
  // The selected rule changes after the server confirms the save.
  await only.click();
  await expect(only).toBeChecked();
  expect(await group.evaluate((el) => el.scrollWidth - el.clientWidth)).toBe(0);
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
    // Rows of buttons keep a space between them when they wrap.
    const buttons = card.getByRole("button", { name: "Decline" }).locator("..");
    expect(await buttons.evaluate((el) => parseFloat(getComputedStyle(el).rowGap))).toBeGreaterThan(4);
    await card.getByRole("button", { name: "Show title" }).click();
    await expect(card).toContainText("Launch checklist");
    await card.getByRole("button", { name: "Decline" }).click();
    await expect(app.toast(/won't be told/)).toBeVisible();
    await app.undo();
    await card.getByRole("button", { name: "Always accept" }).click();
    await expect(app.toast(/Accepted all requests from Alex Le\. New shares will be accepted automatically\./)).toBeVisible();
    await app.settings("people");
    await expect(page.getByRole("listitem").filter({ hasText: "Alex Le" })).toBeVisible();
  },
  peopleTest,
);

guideCase(
  "pl-people",
  "Who can send to you, and filter by person",
  ["settings", "library", "people"],
  async ({ app, page, cadenza }) => {
    await app.settings("people");
    const who = page.getByRole("combobox", { name: "Who can send to you" });
    for (const choice of ["No one", "Only people you always accept", "Anyone, after you accept"]) {
      // A reload before the server has saved the choice would cut the save off.
      const saved = page.waitForResponse((r) => r.request().method() === "POST" && r.url().endsWith("/api/v1/people"));
      await who.selectOption({ label: choice });
      expect((await saved).ok()).toBe(true);
      await page.reload();
      await expect(who.getByRole("option", { selected: true })).toHaveText(choice);
    }
    // A second sender, so narrowing to Mai Tran leaves something out.
    const nam = await cadenza.people!.join("nam", "Nam Vo");
    await sendCanvas(nam.client, "Data model notes");
    await decide(cadenza, "Nam Vo", "once");
    await app.gotoLibrary();
    await app.pickFilter("Shared with you");
    await page.keyboard.press("Escape");
    await expect(app.resultLine).toContainText("Shared with you");
    await expect(app.row(/Onboarding flow v2/)).toBeVisible();
    await expect(app.row(/Checkout copy rules/)).toBeHidden();
    // One person's: on the Shared with you page.
    await app.moreMenu("Shared with you");
    const shared = page.getByRole("list", { name: "Shared with you" });
    await expect(shared).toContainText("Data model notes");
    await shared.getByRole("button", { name: "More for Onboarding flow v2" }).click();
    await page.getByRole("menuitem", { name: "Only from Mai Tran" }).click();
    await expect(shared).not.toContainText("Data model notes");
    await expect(shared).toContainText("Onboarding flow v2");
    await page.getByRole("button", { name: "Everyone" }).click();
    await expect(shared).toContainText("Data model notes");
  },
  peopleTest,
);

guideCase(
  "pl-send",
  "Send a copy",
  ["artifact", "canvas", "people"],
  async ({ app }) => {
    await app.open("u1");
    await app.moreMenu("Share");
    await app.share.getByRole("radio", { name: "Send a copy" }).click();
    const dialog = app.share;
    const to = dialog.getByRole("combobox", { name: "Email or @name" });
    const copies = dialog.getByRole("list", { name: "Copies people have" }).getByRole("listitem");
    await to.fill("@alex");
    await dialog.getByRole("button", { name: "Send", exact: true }).click();
    // Whether Alex accepts, declines or never answers, it reads the same.
    const alex = copies.filter({ hasText: "alex" });
    const sent = dialog.getByRole("button", { name: /^Copies sent/ });
    await expect(sent).toContainText("To @alex · version 1");
    await to.fill("someone@unknown.example");
    await dialog.getByRole("button", { name: "Send", exact: true }).click();
    await expect(sent).toContainText("To 2 people");
    await sent.click();
    await expect(alex).toContainText("Invited · version 1");
    await expect(copies.filter({ hasText: "someone@unknown.example" })).toContainText("Invited");
    await alex.getByRole("button", { name: "Take back" }).click();
    const ask = alex.getByRole("group", { name: "Take back" });
    await expect(ask).toContainText(/Take the copy back from .*alex/);
    await ask.getByRole("button", { name: "Take back" }).click();
    await expect(alex).toBeHidden();
    await expect(copies).toHaveCount(1);
  },
  peopleTest,
);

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
  await expect(app.dialog("Add server").getByRole("textbox", { name: "Address" })).toHaveValue("example.com");
  await page.keyboard.press("Escape");
  await app.search.fill(link);
  await app.button("Open this link").click();
  await expect(page).toHaveURL(link);
});

guideCase(
  "pl-signin",
  "Sources: sign in and out",
  ["settings", "library", "sources"],
  async ({ app, page, cadenza }) => {
    await app.signInToMutex();
    await app.settings("web-sources");
    await app.button(/^Mutex/).click();
    await app.dialog("Mutex").getByRole("button", { name: "Sign out" }).click();
    await expect(app.toast("Signed out of Mutex")).toBeVisible();
    await app.gotoLibrary();
    await expect(app.band("Mutex")).toContainText("Signed out");
    await expect(app.row(/Nightly build is red/)).toBeHidden();
    // A private link there asks you to sign in, and signing in brings its artifacts back.
    await page.goto(app.mutexPath(cadenza.mutex!.nightly));
    await expect(page.getByText("Sign in to Mutex to open this.")).toBeVisible();
    await app.artifact.getByRole("button", { name: "Sign in again" }).click();
    await app.confirmMutex();
    await expect(app.row(/Nightly build is red/, app.band("Mutex"))).toBeVisible();
  },
  sourcesTest,
);

guideCase(
  "acct",
  "Finding sign-in",
  ["library", "settings", "sources"],
  async ({ app, page }) => {
    await app.gotoLibrary();
    const sources = page.getByRole("navigation", { name: "Sources" });
    await expect(sources.getByRole("button", { name: /^Home/ })).toBeVisible();
    await expect(sources.getByRole("button", { name: /^Mutex/ })).toContainText("Sign in again");
    await expect(app.band("Mutex").getByRole("button", { name: "Sign in" })).toBeVisible();
    await app.settings("web-sources");
    await app.button("Show the welcome again").click();
    const welcome = app.dialog("Welcome to Cadenza");
    // This server's computers are paired already, which the welcome says once it has their list.
    for (const start of [/^Pair another CLI/, /^Connect Cadenza Hosted/, "Add another source"]) {
      await expect(welcome.getByRole("button", { name: start })).toBeVisible();
    }
  },
  sourcesTest,
);

// The line that shows a button works is drawn by the style sheet alone, so only a browser sees it.
for (const motion of ["no-preference", "reduce"] as const) {
  bareTest(`a button that waits for the server shows a line along it, with motion ${motion}`, async ({ page }) => {
    await page.emulateMedia({ reducedMotion: motion });
    let answer: () => void = () => undefined;
    const held = new Promise<void>((done) => (answer = done));
    await page.route("**/api/v1/server/mode", async (route) => {
      if (route.request().method() !== "POST") return route.continue();
      await held;
      await route.abort();
    });
    await page.goto("/admin/server");
    await page.getByRole("radiogroup", { name: "Server mode" }).getByRole("radio", { name: "Public" }).click();
    const button = page.getByRole("dialog", { name: "Switch to Public mode?" }).getByRole("button", { name: "Switch to Public" });
    const line = () =>
      button.evaluate((el) => {
        const busy = el.querySelector(".btn-busy");
        if (!busy) return null;
        // Half way along, whatever the time: nothing here waits for a frame.
        for (const a of busy.getAnimations({ subtree: true })) {
          a.pause();
          a.currentTime = 750;
        }
        const s = getComputedStyle(busy, "::after");
        const at = s.transform === "none" ? 0 : new DOMMatrix(s.transform).m41;
        const [inner, outer] = [busy.getBoundingClientRect(), el.getBoundingClientRect()];
        return {
          seen: s.opacity === "1" && parseFloat(s.height) > 0,
          wide: parseFloat(s.width) / busy.clientWidth,
          moved: at > 0,
          // It has the label's colour, so at the edge it looks like a piece missing from the button.
          inside: inner.left - outer.left > 4 && outer.right - inner.right > 4 && outer.bottom - inner.bottom > 3,
        };
      });
    expect(await line()).toBeNull();
    await button.click();
    await expect(button).toHaveAttribute("aria-busy", "true");
    const shown = await line();
    expect(shown?.seen).toBe(true);
    expect(shown?.inside).toBe(true);
    expect(shown?.moved).toBe(motion === "no-preference");
    if (motion === "reduce") expect(shown?.wide).toBeCloseTo(1, 1);
    else expect(shown?.wide).toBeCloseTo(0.4, 1);
    answer();
  });
}

guideCase(
  "pl-mode",
  "Server mode",
  ["settings", "publicMode"],
  async ({ page }) => {
    await page.goto("/admin/server");
    const mode = page.getByRole("radiogroup", { name: "Server mode" });
    const invite = page.getByRole("button", { name: "Invite", exact: true });
    await expect(mode.getByRole("radio", { name: "Local" })).toBeChecked();
    await expect(page.getByText(/Only you, from this computer and your network/)).toBeVisible();
    await mode.getByRole("radio", { name: "Public" }).click();
    await page.getByRole("dialog", { name: "Switch to Public mode?" }).getByRole("button", { name: "Switch to Public" }).click();
    await expect(mode.getByRole("radio", { name: "Public" })).toBeChecked();
    await expect(page.getByText(/Accounts for several people/)).toBeVisible();
    await expect(page.getByText("http://192.168.1.5:7380")).toBeVisible();
    await page.goto("/admin/users");
    await expect(invite).toBeVisible();
    await page.goto("/admin/server");
    await mode.getByRole("radio", { name: "Local" }).click();
    const ask = page.getByRole("dialog", { name: "Switch to Local mode?" });
    await expect(ask).toContainText("Invites stop");
    await ask.getByRole("button", { name: "Switch to Local" }).click();
    await expect(mode.getByRole("radio", { name: "Local" })).toBeChecked();
    await page.goto("/admin/users");
    await expect(page.getByRole("list", { name: "Users" })).toBeVisible();
    await expect(invite).toBeHidden();
  },
  bareTest,
);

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

guideCase(
  "au-devices",
  "Signed-in devices and security log",
  ["settings", "publicMode"],
  async ({ app, page, cadenza }) => {
    // Three sign-ins to one account: this browser and two others.
    const here = await cadenza.people!.join("dana", "Dana Ito");
    await cadenza.people!.join("dana", "Dana Ito");
    await cadenza.people!.join("dana", "Dana Ito");
    await app.become(here.token);
    await app.settings("clients");
    const signOut = page.getByRole("list", { name: "Browsers" }).getByRole("button", { name: /^Sign out (?!everywhere)/ });
    await expect(signOut).toHaveCount(2);
    // Signing out asks first: it has no Undo.
    await signOut.first().click();
    const one = app.dialog(/^Sign out .*\?$/);
    await expect(one).toContainText("It must sign in again to open your library.");
    await one.getByRole("button", { name: "Cancel" }).click();
    await expect(signOut).toHaveCount(2);
    await signOut.first().click();
    await one.getByRole("button", { name: "Sign out" }).click();
    await expect(signOut).toHaveCount(1);
    await page.getByRole("button", { name: "Sign out everywhere else" }).click();
    const others = app.dialog("Sign out everywhere else?");
    await expect(others).toContainText("Only this browser will stay signed in.");
    await others.getByRole("button", { name: "Sign out" }).click();
    await expect(app.toast("Signed out everywhere else")).toBeVisible();
    await expect(signOut).toHaveCount(0);
    await app.settings("account");
    await page.getByRole("button", { name: /^Security log/ }).click();
    const log = app.dialog("Security log").getByRole("list", { name: "Your security events" });
    await expect(
      log
        .getByRole("listitem")
        .filter({ hasText: /signed in/i })
        .first(),
    ).toBeVisible();
    await expect(
      log
        .getByRole("listitem")
        .filter({ hasText: /signed out/i })
        .first(),
    ).toBeVisible();
  },
  peopleTest,
);

guideCase(
  "au-page",
  "Sign-in page",
  ["publicMode"],
  async ({ page }) => {
    await page.context().clearCookies();
    await page.goto("/");
    // A browser that never used a passkey here starts with the emailed code; the passkey comes second.
    const send = page.getByRole("button", { name: "Email me a sign-in code" });
    const passkey = page.getByRole("button", { name: "Continue with a passkey" });
    await expect(send).toBeVisible();
    await expect(passkey).toBeVisible();
    expect((await send.boundingBox())!.y).toBeLessThan((await passkey.boundingBox())!.y);
    // Sign-up is open here: a new email gets a code too.
    await expect(page.getByText("No code? This email may not have an account here.")).toBeHidden();
    await page.getByRole("textbox", { name: "Email" }).fill("not an address");
    await send.click();
    await expect(page.getByText("Enter an email like you@acme.dev")).toBeVisible();
    // The same reply for an address with no account and for one with an account.
    for (const email of ["nobody@example.com", "mai@acme.dev"]) {
      await page.getByRole("textbox", { name: "Email" }).fill(email);
      await send.click();
      await expect(page.getByRole("status").filter({ hasText: "code" })).toHaveText(`Enter the code we sent to ${email}.`);
      await expect(page.getByRole("alert")).toHaveCount(0);
      await page.getByRole("button", { name: "Use a different email" }).click();
    }
  },
  peopleTest,
);

guideCase(
  "perm-person",
  "Review one person",
  ["settings", "people"],
  async ({ app, page, cadenza }) => {
    const linh = await cadenza.people!.join("linh", "Linh Do");
    await sendCanvas(linh.client, "Pricing page draft");
    await decide(cadenza, "Linh Do", "always");
    await cadenza.owner.client.call("copy-send", { params: { id: app.id("u1") }, body: { to: "@linh" } });
    await app.settings("people");
    await page.getByRole("button", { name: "Linh Do", exact: true }).click();
    const person = app.dialog("Linh Do");
    await expect(person).toContainText("Pricing page draft");
    // What you do here has no Undo; the page says what they may have seen.
    await expect(person).toContainText("They may have seen it already.");
    await person.getByRole("button", { name: "Take back Checkout copy rules" }).click();
    await expect(app.toast("This copy was taken back.")).toBeVisible();
    await expect(person.getByRole("button", { name: "Take back Checkout copy rules" })).toBeHidden();
    const always = person.getByRole("switch", { name: "Always accept" });
    await app.setSwitch(always, false);
    await expect(app.toast("Linh's next share will ask first")).toBeVisible();
    await app.setSwitch(always, true);
    await person.getByRole("button", { name: "Block Linh" }).click();
    await expect(app.toast("Blocked Linh. What they sent you is removed")).toBeVisible();
    const blocked = page.getByRole("listitem").filter({ hasText: "Linh Do" });
    await expect(blocked.getByRole("button", { name: "Unblock" })).toBeVisible();
    await page.goto("/shared");
    await expect(page.getByRole("list", { name: "Shared with you" })).toContainText("Onboarding flow v2");
    await expect(page.getByText(/Pricing page draft/)).toBeHidden();
  },
  peopleTest,
);

guideCase("perm-all", "Review all access you gave", ["settings"], async ({ app, page }) => {
  const revoke = await app.grant("a1", "macbook");
  await app.settings("access");
  await page.getByRole("button", { name: "Review all access you gave" }).click();
  const dialog = app.dialog("Access you gave");
  await expect(dialog.getByRole("heading", { name: /macbook/ })).toBeVisible();
  await dialog.getByRole("button", { name: /^Remove .* from Checkout redesign$/ }).click();
  await expect(app.toast("Removed access to “Checkout redesign”")).toBeVisible();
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
