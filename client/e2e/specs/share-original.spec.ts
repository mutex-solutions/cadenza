// The artifact itself for other people: a link from Share to the door and into the library, and how its views fit.
import type { Page } from "@playwright/test";
import type { App } from "../src/app.ts";
import { makeCanvas, newVersion } from "../src/canvas.ts";
import { expect, peopleTest as test, type Cadenza } from "../src/fixtures.ts";
import { axeProblems } from "../src/ui/axe.ts";
import { allowClipboard, copiedText } from "../src/clipboard.ts";

// Requests must reach page.route, not the service worker.
test.use({ serviceWorkers: "block" });

async function share(app: App, page: Page, { owner }: Cadenza, title: string) {
  await allowClipboard(page.context());
  const id = await makeCanvas(owner.client, title, `# ${title}`);
  await newVersion(owner.client, id);
  await page.goto(`/a/${id}`);
  await app.moreMenu("Share");
  await expect(app.dialog(title).getByRole("radio", { name: "Share" })).toBeChecked();
  return id;
}

test("a link for one person is copied, accepted at its door, and listed with who came by it", async ({ app, page, cadenza }) => {
  const id = await share(app, page, cadenza, "Offer for Lan");
  const sheet = app.dialog("Offer for Lan");
  await expect(sheet).toContainText("2 versions");
  await expect(sheet).toContainText("No passwords or keys found.");
  await sheet.getByRole("button", { name: "Change what they can do and more" }).click();
  const change = app.dialog("Access");
  await change.getByRole("radio", { name: "Can edit" }).click();
  await app.setSwitch(change.getByRole("switch", { name: "Only for one person" }), true);
  await change.getByRole("textbox").fill("Binh");
  await change.getByRole("button", { name: "Done" }).click();
  await sheet.getByRole("button", { name: "Copy link" }).click();
  await expect(sheet.getByRole("button", { name: "Copied" })).toBeVisible();
  const address = await copiedText(page);
  expect(address).toContain("/l/");

  const khoa = await cadenza.people!.join("khoa", "Khoa");
  await app.become(khoa.token);
  await page.goto(address);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("You shared a note with you");
  await expect(page.getByRole("main")).toContainText("You can edit it and view older versions.");
  await expect(page.getByRole("main")).not.toContainText("Offer for Lan");
  await page.getByRole("button", { name: "Accept" }).click();
  await expect(page.getByRole("link", { name: "Open", exact: true })).toHaveAttribute("href", new RegExp(`/a/${id}$`));

  const binh = await cadenza.people!.join("binh", "Binh");
  await app.become(binh.token);
  await page.goto(address);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("This link was already used");

  await app.become(cadenza.owner.token);
  await page.goto(`/a/${id}`);
  await app.moreMenu("Share");
  await sheet.getByRole("button", { name: /^Who can see it/ }).click();
  const who = app.dialog("Who can see it");
  await expect(who.getByRole("button", { name: /^Khoa/ })).toContainText("joined via “Binh”");
  await who.getByRole("button", { name: /^Links/ }).click();
  await app.dialog("Links").getByRole("button", { name: /^Binh/ }).click();
  const one = app.dialog("Binh");
  await expect(one).toContainText("Used");
  await one.getByRole("button", { name: /^Reset link/ }).click();
  await app.dialog("Reset this link?").getByRole("button", { name: "Reset link" }).click();
  await expect(one).toContainText("Active");
  await expect(one.getByRole("textbox", { name: "Link" })).not.toHaveValue(address);
  await one.getByRole("button", { name: /^Delete link/ }).click();
  await app.dialog("Delete this link?").getByRole("button", { name: "Delete link" }).click();
  await expect(app.dialog("Links")).toContainText("No links yet.");
  await khoa.client.call("sharing", { params: { id } });
});

test("another role and Remove count at once for the person, and the note says who is in", async ({ app, page, cadenza }) => {
  const { client: lan } = await cadenza.people!.join("lan", "Lan");
  const id = await share(app, page, cadenza, "Offer with Lan");

  await page.keyboard.press("Escape");
  await expect(page.getByRole("button", { name: "Agents see the title" })).toBeVisible();
  await cadenza.owner.client.call("share-give", { params: { id }, body: { to: "@lan", role: "view" } });
  await lan.call("shared-decide", { params: { id }, body: { decision: "once" } });
  // Without a reload.
  await expect(page.getByRole("button", { name: "Agents see the title" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Shared with 1" })).toBeVisible();
  expect(await axeProblems(page)).toEqual([]);

  const role = () =>
    lan.call("sharing", { params: { id } }).then(
      (s) => s.role,
      (e: { kind?: string }) => e.kind,
    );
  expect(await role()).toBe("view");
  await page.getByRole("button", { name: "Shared with 1" }).click();
  const who = app.dialog("Who can see it");
  await who.getByRole("button", { name: /^Lan/ }).click();
  await app.dialog("Lan").getByRole("radio", { name: "Can edit" }).click();
  await expect.poll(role).toBe("edit");
  await app
    .dialog("Lan")
    .getByRole("button", { name: /^Remove/ })
    .click();
  await app.dialog("Remove Lan?").getByRole("button", { name: "Remove" }).click();
  await expect(who).toBeVisible();
  await expect(who.getByRole("button", { name: /^Lan/ })).toHaveCount(0);
  await expect.poll(role).toBe("not_found");
  await page.keyboard.press("Escape");
  await expect(page.getByRole("button", { name: "Agents see the title" })).toBeVisible();
});

test("a note somebody else wrote in opens with their names, and a page that doesn't show who wrote what needs an update", async ({
  app,
  page,
  cadenza,
}) => {
  const { client: minh } = await cadenza.people!.join("minh", "Minh");
  const id = await share(app, page, cadenza, "Offer with Minh");
  await cadenza.owner.client.call("share-give", { params: { id }, body: { to: "@minh", role: "edit" } });
  await minh.call("shared-decide", { params: { id }, body: { decision: "once" } });
  const { posts } = await minh.call("thread-view", { params: { id } });
  await minh.call("add-reply", { body: { post_id: posts.at(-1)!.id, kind: "note", text: "Eleven days, not ten." } });
  await page.goto(`/a/${id}`);
  await expect(page.getByLabel("Replies on this post")).toContainText("Minh");
  await expect(page.getByText("Eleven days")).toBeVisible();
  // A page from before that doesn't say that it shows names.
  await page.route("**/api/v1/**", (route) => {
    const headers = { ...route.request().headers() };
    delete headers["cadenza-app-shows"];
    return route.fallback({ headers });
  });
  await page.reload();
  await expect(page.getByRole("alert")).toContainText("Reload to open this artifact");
  await expect(page.getByRole("button", { name: "Reload" })).toBeVisible();
  await expect(page.getByText("Eleven days")).toHaveCount(0);
});

/** Nothing on the screen is wider than it, also with text at 200 %, no heading is cut, and axe finds nothing. */
async function fits(page: Page, title: string) {
  expect(await axeProblems(page)).toEqual([]);
  for (const size of ["", "32px"]) {
    await page.evaluate((s) => document.documentElement.style.setProperty("font-size", s, "important"), size);
    const wide = () =>
      page.evaluate(() =>
        [...document.querySelectorAll("[role=dialog], main")].flatMap((el) => {
          const edge = el.getBoundingClientRect().right;
          return Array.from(el.querySelectorAll("*"))
            .filter((x) => !x.closest(".sr-only, svg") && x.getBoundingClientRect().right > edge + 1)
            .map((x) => x.outerHTML.slice(0, 80));
        }),
      );
    // The selected version's tab scrolls into view a frame after the text has grown.
    await expect.poll(wide).toEqual([]);
    const cut = await page
      .locator("[role=dialog] h2")
      .evaluateAll((all) => all.filter((h) => h.scrollHeight > h.clientHeight + 2).map((h) => h.textContent));
    expect(cut.filter((t) => t !== title)).toEqual([]);
  }
  await page.evaluate(() => document.documentElement.style.removeProperty("font-size"));
}

for (const colorScheme of ["light", "dark"] as const)
  test(`each view fits a phone, also with text at 200 %, without accessibility problems, ${colorScheme}`, async ({
    app,
    page,
    cadenza,
  }) => {
    // Every view is checked at two text sizes: a busy machine needs more than the usual time.
    test.slow();
    await page.setViewportSize({ width: 390, height: 844 });
    await page.emulateMedia({ colorScheme, reducedMotion: "reduce" });
    const title = `The offer for the shop in both cities ${colorScheme}`;
    const id = await share(app, page, cadenza, title);
    const call = cadenza.owner.client.call;
    const check = () => fits(page, title);
    await expect(page.getByText("No passwords or keys found.")).toBeVisible();
    // The tabs stay where they were pressed.
    const at = await page.getByRole("radio", { name: "Share" }).boundingBox();
    await page.getByRole("radio", { name: "Publish" }).click();
    expect.soft(await page.getByRole("radio", { name: "Share" }).boundingBox()).toEqual(at);
    await page.getByRole("radio", { name: "Share" }).click();
    await check();
    await page.getByRole("button", { name: "Change what they can do and more" }).click();
    await check();
    await app.dialog("Access").getByRole("button", { name: "Done" }).click();
    const link = await call("share-link-create", {
      params: { id },
      body: { role: "view", name: "Customer", send_id: `press-${colorScheme}` },
    });
    const hoa = await cadenza.people!.join("hoa", "Hoa");
    await hoa.client.call("share-link-accept", { body: { token: link.address! } });
    await call("share-give", { params: { id }, body: { to: "thu.with.a.long.address@example.com", role: "edit" } });
    await page.getByRole("button", { name: /^Who can see it/ }).click();
    await expect(page.getByRole("button", { name: /^Hoa/ })).toBeVisible();
    await check();
    // What everybody may do stands in one column, also the owner's, whose row has no arrow.
    for (const size of ["", "32px"]) {
      await page.evaluate((s) => document.documentElement.style.setProperty("font-size", s, "important"), size);
      const ends = await page.locator(".share-may").evaluateAll((all) => all.map((x) => Math.round(x.getBoundingClientRect().right)));
      expect(ends.length).toBe(3);
      expect(new Set(ends).size).toBe(1);
    }
    // A new view starts at its top, however far the one before was scrolled.
    const top = () => page.locator(".dlg-b").evaluate((b) => b.scrollTop);
    await page.getByRole("button", { name: /^Hoa/ }).scrollIntoViewIfNeeded();
    await page.locator(".dlg-b").evaluate((b) => b.scrollTo(0, 150));
    expect(await top()).toBeGreaterThan(50);
    await page.getByRole("button", { name: /^Hoa/ }).press("Enter");
    await expect(page.getByRole("dialog", { name: "Hoa" })).toBeVisible();
    expect(await top()).toBe(0);
    await page.evaluate(() => document.documentElement.style.removeProperty("font-size"));
    await check();
    await page.getByRole("button", { name: /^Remove/ }).click();
    await check();
    await page.getByRole("button", { name: "Cancel" }).click();
    await page.getByRole("button", { name: "Back" }).click();
    await page.getByRole("button", { name: /^Links/ }).click();
    await check();
    await page.getByRole("button", { name: /^Customer/ }).click();
    await expect(page.getByRole("textbox", { name: "Link" })).toHaveValue(link.address!);
    await check();
    await page.getByRole("button", { name: "Back" }).click();
    await page.getByRole("button", { name: "New link" }).click();
    await check();
    await app.become((await cadenza.people!.join("khoa", "Khoa")).token);
    await page.goto(link.address!);
    await expect(page.getByRole("button", { name: "Accept" })).toBeVisible();
    await check();
  });

test("for one person only one is let in, and a link moved in another tab is copied where it is now", async ({ app, page, cadenza }) => {
  const id = await share(app, page, cadenza, "Offer for one");
  const { client } = cadenza.owner;
  await cadenza.people!.join("mai", "Mai");
  const sheet = app.dialog("Offer for one");
  const change = async (one: boolean) => {
    await sheet.getByRole("button", { name: "Change what they can do and more" }).click();
    await app.setSwitch(app.dialog("Access").getByRole("switch", { name: "Only for one person" }), one);
    await app.dialog("Access").getByRole("button", { name: "Done" }).click();
  };
  await change(true);
  await sheet.getByRole("combobox").fill("@mai");
  await sheet.getByRole("button", { name: "Send", exact: true }).click();
  await expect(sheet).toContainText("Invited @mai. Press Change to invite someone else.");
  await sheet.getByRole("combobox").fill("@alex");
  await expect(sheet.getByRole("button", { name: "Send", exact: true })).toBeDisabled();
  await expect(sheet.getByRole("button", { name: "Copy link" })).toBeDisabled();
  const now = await client.call("sharing", { params: { id } });
  expect([now.people.length, now.links.length]).toEqual([1, 0]);

  await change(false);
  await sheet.getByRole("button", { name: "Copy link" }).click();
  await expect(sheet.getByRole("button", { name: "Copied" })).toBeVisible();
  const old = await copiedText(page);
  const [link] = (await client.call("sharing", { params: { id } })).links;
  const { address } = await client.call("share-link-renew", { params: { id: link!.id }, body: { address: old } });
  await sheet.getByRole("button", { name: "Copied" }).click();
  await expect.poll(() => copiedText(page)).toBe(address);
  await sheet.getByRole("button", { name: /^Who can see it/ }).click();
  await app
    .dialog("Who can see it")
    .getByRole("button", { name: /^Links/ })
    .click();
  await app.dialog("Links").getByRole("button", { name: /^Link/ }).first().click();
  const shown = page.getByRole("textbox", { name: "Link" });
  await expect(shown).toHaveValue(address!);
  const again = await client.call("share-link-renew", { params: { id: link!.id }, body: { address: address! } });
  await expect(shown).toHaveValue(again.address!);
});

test("on a phone the sheet stands where it will stay while it loads", async ({ app, page, cadenza }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.emulateMedia({ reducedMotion: "reduce" });
  const id = await makeCanvas(cadenza.owner.client, "Slow offer", "# Slow offer");
  let go!: () => void;
  const until = new Promise<void>((done) => (go = done));
  await page.route("**/artifacts/*/sharing", async (route) => (await until, route.continue()));
  await page.goto(`/a/${id}`);
  await app.moreMenu("Share");
  const sheet = app.dialog("Slow offer");
  await expect(sheet).toContainText("Loading…");
  const close = await sheet.getByRole("button", { name: "Close" }).boundingBox();
  go();
  await expect(sheet).toContainText("No passwords or keys found");
  expect(await sheet.getByRole("button", { name: "Close" }).boundingBox()).toEqual(close);
});

test("the people count in a note opens people, not agent settings", async ({ app, page, cadenza }) => {
  const id = await share(app, page, cadenza, "Dates");
  await page.keyboard.press("Escape");
  const mai = await cadenza.people!.join("mai", "Mai");
  await cadenza.owner.client.call("share-give", { params: { id }, body: { to: "@mai", role: "view" } });
  await mai.client.call("shared-decide", { params: { id }, body: { decision: "once" } });
  await page.goto(`/a/${id}/edit`);
  await page.getByRole("button", { name: /Shared with 1/ }).click();
  await expect(page.getByRole("dialog")).toHaveAccessibleName("Who can see it");
  await expect(page.getByRole("list", { name: "People" })).toContainText("Mai");
});

test("Send a copy makes a private link to the chosen version", async ({ app, page, cadenza }) => {
  await share(app, page, cadenza, "Dates");
  await page.getByRole("radio", { name: "Send a copy" }).click();
  await app.setSwitch(page.getByRole("switch", { name: "Only for one person" }), true);
  await page.getByRole("button", { name: "Copy link" }).click();
  await expect(page.getByRole("button", { name: "Copied" })).toBeVisible();
  const link = await copiedText(page);
  expect(new URL(link).pathname).toMatch(/^\/s\//);
  const mai = await cadenza.people!.join("mai", "Mai");
  await app.become(mai.token);
  await page.goto(link);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Accept this copy?");
});

test("sharing headings keep short words whole at double text size", async ({ app, page, cadenza }) => {
  const id = await share(app, page, cadenza, "Offer");
  const call = cadenza.owner.client.call;
  await cadenza.people!.join("lee", "Lee");
  await call("share-give", { params: { id }, body: { to: "@lee", role: "view" } });
  await call("share-link-create", { params: { id }, body: { role: "view", name: "Customer", send_id: "customer-offer" } });
  await page.setViewportSize({ width: 390, height: 844 });
  await page.evaluate(() => document.documentElement.style.setProperty("font-size", "32px", "important"));
  await page.evaluate(() => document.fonts.ready);
  const lines = (name: string) =>
    app
      .dialog(name)
      .getByRole("heading", { name, exact: true })
      .evaluate((h) => Math.round(h.getBoundingClientRect().height / parseFloat(getComputedStyle(h).lineHeight)));
  const press = (name: string | RegExp) => page.getByRole("button", { name }).click();
  await press(/^Who can see it/);
  await press(/^Lee/);
  await press(/^Revoke/);
  expect.soft(await lines("Revoke invitation?")).toBeLessThanOrEqual(2);
  await press("Cancel");
  await press("Back");
  await press(/^Links/);
  await press(/^Customer/);
  expect(await lines("Customer")).toBe(1);
});

test("an open link or invitation takes an artifact out of Only you, sign and filter together, until it is taken back", async ({
  app,
  page,
  cadenza,
}) => {
  const { call } = cadenza.owner.client;
  const id = await makeCanvas(cadenza.owner.client, "Letter to nobody", "Mine");
  await call("artifact-access-set", { params: { id }, body: { rule: "owner", hidden: true } });
  await cadenza.people!.join("thu", "Thu");
  const row = app.row(/^Letter to nobody/);
  const says = async (who: string, only: boolean) => {
    await app.gotoLibrary();
    await expect(row.locator(".see")).toHaveAttribute("title", `Who can see it: ${who}`);
    await app.pickFilter(/^Only you/);
    await page.keyboard.press("Escape");
    await expect(app.resultLine).toContainText("Only you");
    await expect(row).toHaveCount(only ? 1 : 0);
    await app.resultLine.getByRole("button", { name: "Clear" }).click();
    await expect(row).toBeVisible();
  };
  await says("you", true);
  const link = await call("share-link-create", { params: { id }, body: { role: "view", send_id: "only-you-link" } });
  await says("you, 1 open link", false);
  await call("share-link-delete", { params: { id: link.id } });
  const given = await call("share-give", { params: { id }, body: { to: "@thu", role: "view" } });
  await says("you, 1 invited", false);
  await call("share-person-set", { params: { id, person: given.with.person!.id }, body: { removed: true } });
  await says("you", true);
});
