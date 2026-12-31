// A reply can land between pressing a button in Share and lifting the finger.
import type { Locator, Page } from "@playwright/test";
import { expect, test } from "../src/fixtures.ts";
import { tabKey } from "../src/keyboard.ts";

test.use({ viewport: { width: 390, height: 844 }, serviceWorkers: "block" });

for (const width of [390, 320])
  for (const path of ["can", "handle", "abort"])
    for (const pane of ["Send a copy", "Publish"]) {
      test(`${pane} keeps a press across the ${path} reply at ${width}px`, async ({ app, page }) => {
        await page.setViewportSize({ width, height: 844 });
        await page.emulateMedia({ colorScheme: path === "can" ? "light" : "dark" });
        await app.open("u1");
        const sheet = app.share;
        const publish = sheet.getByRole("radio", { name: "Publish" });
        const pages = sheet.getByRole("button", { name: /^Public pages/ });
        const second = pane === "Publish";
        if (second) {
          await app.moreMenu("Share");
          await expect(sheet.getByRole("switch", { name: "Only for one person" })).toBeVisible();
          await expect(sheet.locator(".seen-as")).toBeVisible();
        }
        const reply = path === "abort" ? await hold(page, "can", "abort") : await hold(page, path);
        if (second) await publish.click();
        else await app.moreMenu("Share");
        await reply.asked;
        if (width === 320) await page.evaluate(() => document.documentElement.style.setProperty("font-size", "32px", "important"));
        const target = second ? pages : publish;
        const lift = await press(target);
        reply.release();
        const added =
          path === "abort"
            ? sheet.getByRole("button", { name: "Try again" })
            : path === "handle"
              ? sheet.locator(".seen-as")
              : second
                ? sheet.getByRole("combobox", { name: /Tell people/ })
                : sheet.getByRole("switch", { name: "Only for one person" });
        await expect(added).toBeVisible();
        await lift();
        await expect(second ? sheet.getByRole("button", { name: /^Page on / }) : pages).toBeVisible();
      });
    }

test("an interrupted list offers Try again", async ({ app, page }) => {
  await app.open("u1");
  await page.route("**/share-hosts", (route) => route.abort(), { times: 1 });
  await app.moreMenu("Share");
  await expect(app.share.getByRole("alert")).toBeVisible();
  const retry = app.share.getByRole("button", { name: "Try again" });
  expect(await retry.isVisible()).toBe(true);
  await retry.press("Enter");
  await expect(app.share.getByRole("radio", { name: "Send a copy" })).toBeChecked();
  expect(await app.share.evaluate((d) => d.contains(document.activeElement))).toBe(true);
});

async function hold(page: Page, path: string, response: "old" | "abort" | "normal" = "normal") {
  let release!: () => void;
  const gate = new Promise<void>((done) => (release = done));
  const url = `**/share-hosts/*/${path}`;
  const asked = page.waitForRequest(url);
  await page.route(
    url,
    async (route) => {
      await gate;
      if (response === "abort") await route.abort();
      else if (response === "old") await route.fulfill({ json: { tell: false, set_pages: false, copy_links: false } });
      else await route.continue();
    },
    { times: 1 },
  );
  return { asked, release };
}

async function press(target: Locator) {
  const page = target.page();
  await target.scrollIntoViewIfNeeded();
  await page.evaluate(() => document.fonts.ready.then(() => true));
  const buttons = await page.locator(".share-dlg button:visible:enabled").elementHandles();
  const positions = () => Promise.all(buttons.map((button) => button.boundingBox()));
  const still = await positions();
  const before = (await target.boundingBox())!;
  await page.mouse.move(before.x + before.width / 2, before.y + before.height / 2);
  await page.mouse.down();
  return async () => {
    await page.evaluate(() => new Promise<void>((resolve) => requestAnimationFrame(() => requestAnimationFrame(() => resolve()))));
    const after = await target.boundingBox();
    const now = await positions();
    await page.mouse.up();
    expect(after).toEqual(before);
    expect(now).toEqual(still);
  };
}

test("the page keeps Change and Unpublish in place when Reset link arrives", async ({ app, page }) => {
  await app.open("u1");
  await app.moreMenu("Share");
  await app.share.getByRole("radio", { name: "Publish" }).click();
  await app.share.getByRole("button", { name: /^Public pages/ }).click();
  const reply = await hold(page, "can");
  await app.share.getByRole("button", { name: /^Page on / }).click();
  await reply.asked;
  const change = app.share.getByRole("button", { name: "Change", exact: true });
  const lift = await press(app.share.getByRole("button", { name: /^Unpublish/ }));
  const before = await change.boundingBox();
  reply.release();
  await expect(app.share.getByRole("button", { name: "Reset link" })).toBeVisible();
  expect(await change.boundingBox()).toEqual(before);
  await lift();
  await expect(app.dialog("Unpublish this page?")).toBeVisible();
});

for (const pane of ["Send a copy", "Publish"])
  test(`${pane} can ask again after an interrupted destination read`, async ({ app, page }) => {
    await app.open("u1");
    if (pane === "Publish") {
      await app.moreMenu("Share");
      await expect(app.share.getByRole("switch", { name: "Only for one person" })).toBeVisible();
    }
    await page.route("**/share-hosts/*/can", (route) => route.abort(), { times: 1 });
    if (pane === "Publish") await app.share.getByRole("radio", { name: pane }).click();
    else await app.moreMenu("Share");
    await expect(app.share.getByRole("alert")).toBeVisible();
    await app.share.getByRole("button", { name: "Try again" }).press("Enter");
    await expect(app.share.getByRole("radio", { name: pane })).toBeChecked();
    await expect(
      pane === "Publish"
        ? app.share.getByRole("combobox", { name: /Tell people/ })
        : app.share.getByRole("switch", { name: "Only for one person" }),
    ).toBeVisible();
    expect(await app.share.evaluate((d) => d.contains(document.activeElement))).toBe(true);
  });

test("the older Links sheet keeps the people field under the pointer when the sender arrives", async ({ app, page }) => {
  await app.serverWithout("several-links", "share");
  await app.open("u1");
  const reply = await hold(page, "handle");
  await app.moreMenu("Share");
  await reply.asked;
  await expect(app.share.getByRole("heading", { name: "Links" })).toBeVisible();
  const people = app.share.getByRole("combobox", { name: "Email or @name" });
  const lift = await press(people);
  reply.release();
  await expect(app.share.locator(".seen-as")).toBeVisible();
  await lift();
  await expect(people).toBeFocused();
});

test("an interrupted sender read can be tried again without losing the draft", async ({ app, page }) => {
  await app.open("u1");
  await page.route("**/share-hosts/*/handle", (route) => route.abort(), { times: 1 });
  await app.moreMenu("Share");
  const people = app.share.getByRole("combobox", { name: "Email or @name" });
  await people.fill("@mai");
  const retry = app.share.getByRole("button", { name: "Try again" });
  await expect(retry).toBeVisible();
  await retry.press("Enter");
  await expect(app.share.getByRole("textbox", { name: "They will see you as" })).toBeVisible();
  await expect(people).toHaveValue("@mai");
  expect(await app.share.evaluate((d) => d.contains(document.activeElement))).toBe(true);
});

for (const view of ["Page", "Change"])
  for (const answer of ["old", "abort"] as const)
    test(`the ${view} controls stay still on ${answer}`, async ({ app, page }) => {
      await app.open("u1");
      await app.moreMenu("Share");
      await app.share.getByRole("radio", { name: "Publish" }).click();
      await app.share.getByRole("button", { name: /^Public pages/ }).click();
      const row = app.share.getByRole("button", { name: /^Page on / });
      if (view === "Change") {
        await row.click();
        await expect(app.share.getByRole("button", { name: "Reset link" })).toBeVisible();
      }
      const reply = await hold(page, "can", answer);
      if (view === "Page") await row.click();
      else await app.share.getByRole("button", { name: "Change", exact: true }).click();
      await reply.asked;
      const dialog = view === "Page" ? app.share : app.dialog("Change");
      const target =
        view === "Page" ? dialog.getByRole("button", { name: /^Unpublish/ }) : dialog.getByRole("switch", { name: "Keep up to date" });
      const lift = await press(target);
      reply.release();
      await expect(
        answer === "old" ? dialog.getByText(/^This server can't expire/) : dialog.getByRole("button", { name: "Try again" }),
      ).toBeVisible();
      await lift();
      if (view === "Page") await expect(app.dialog("Unpublish this page?")).toBeVisible();
    });

for (const replyKind of ["old", "abort", "normal"] as const)
  test(`an email typed while Via is waiting stays put on ${replyKind}`, async ({ app, page }) => {
    await app.serverWithout("share");
    await app.open("u1");
    const reply = await hold(page, "can", replyKind);
    await app.moreMenu("Share");
    await reply.asked;
    const people = app.share.getByRole("combobox", { name: "Email or @name" });
    await people.fill("reader@example.test");
    const sender = app.share.getByRole("textbox", { name: "They will see you as" });
    const lift = await press(sender);
    reply.release();
    if (replyKind === "normal") await expect(app.share.getByRole("button", { name: "Send", exact: true })).toBeEnabled();
    else
      await expect(
        replyKind === "old" ? app.share.getByText(/is an older server: anyone/) : app.share.getByRole("button", { name: "Try again" }),
      ).toBeVisible();
    await lift();
    await expect(people).toHaveValue("reader@example.test");
    await expect(sender).toBeFocused();
  });

test("destination and sender retries have distinct names", async ({ app, page }) => {
  await app.open("u1");
  await page.route("**/share-hosts/*/can", (route) => route.abort());
  await page.route("**/share-hosts/*/handle", (route) => route.abort());
  await app.moreMenu("Share");
  const retries = app.share.getByRole("button", { name: /Try again/ });
  await expect(retries).toHaveCount(2);
  await expect(retries.first()).toHaveAccessibleName(/Try again.*Via/);
  await expect(retries.last()).toHaveAccessibleName(/Try again.*Your @name/);
});

test("Change keeps keyboard focus across an older answer and a round trip", async ({ app, page }) => {
  await app.open("u1");
  await app.moreMenu("Share");
  await expect(app.share.getByRole("switch", { name: "Only for one person" })).toBeVisible();
  const reply = await hold(page, "can", "old");
  await app.share.getByRole("radio", { name: "Publish" }).click();
  await reply.asked;
  const change = app.share.getByRole("button", { name: "Change the end and more" });
  await change.focus();
  const before = await change.boundingBox();
  const answered = page.waitForResponse("**/share-hosts/*/can");
  reply.release();
  await answered;
  await page.evaluate(() => new Promise<void>((resolve) => requestAnimationFrame(() => requestAnimationFrame(() => resolve()))));
  await expect(change).toBeFocused();
  expect(await change.boundingBox()).toEqual(before);
  await page.keyboard.press("Enter");
  await expect(app.dialog("Change").getByRole("switch", { name: "Keep up to date" })).toBeVisible();
  expect(await app.dialog("Change").evaluate((d) => d.contains(document.activeElement))).toBe(true);
  await page.keyboard.press("Escape");
  await expect(change).toBeFocused();
  await page.keyboard.press(tabKey(page));
  await expect(app.share.getByRole("button", { name: "Copy link", exact: true })).toBeFocused();
});

for (const pane of ["Send a copy", "Publish"])
  test(`${pane} leaves no empty screen on an older destination`, async ({ app, page }) => {
    await page.setViewportSize({ width: 320, height: 844 });
    await app.open("u1");
    const sheet = app.share;
    const publishing = pane === "Publish";
    if (publishing) {
      await app.moreMenu("Share");
      await expect(sheet.getByRole("switch", { name: "Only for one person" })).toBeVisible();
    }
    await page.route("**/share-hosts/*/handle", (route) => route.fulfill({ json: { handle: "reader", server: "example.test" } }));
    const reply = await hold(page, "can", "old");
    if (publishing) await sheet.getByRole("radio", { name: pane }).click();
    else await app.moreMenu("Share");
    await reply.asked;
    await page.evaluate(() => document.documentElement.style.setProperty("font-size", "32px", "important"));
    const row = publishing ? sheet.locator(".cell-g").filter({ hasText: "Change" }) : sheet.getByLabel("Via").locator("..");
    const button = sheet.getByRole("button", { name: publishing ? "Copy link" : "Send", exact: true });
    const answered = page.waitForResponse("**/share-hosts/*/can");
    reply.release();
    await answered;
    await page.mouse.move(0, 0);
    await expect
      .poll(async () => {
        const before = (await row.boundingBox())!;
        return Math.round((await button.boundingBox())!.y - before.y - before.height);
      })
      .toBeLessThanOrEqual(32);
  });

test("Public pages stays under a press when the destination cannot tell people", async ({ app, page }) => {
  await app.open("u1");
  await app.moreMenu("Share");
  await expect(app.share.getByRole("switch", { name: "Only for one person" })).toBeVisible();
  const reply = await hold(page, "can", "old");
  await app.share.getByRole("radio", { name: "Publish" }).click();
  await reply.asked;
  const lift = await press(app.share.getByRole("button", { name: /^Public pages/ }));
  const answered = page.waitForResponse("**/share-hosts/*/can");
  reply.release();
  await answered;
  await lift();
  await expect(app.share.getByRole("button", { name: /^Page on / })).toBeVisible();
});
