// Text at 200 % on a phone-size screen: nothing runs past the right edge and no word is cut.
import type { Locator, Page } from "@playwright/test";
import { openPost, postAsking } from "../src/ask.ts";
import { canvasText, makeCanvas, writeCanvas } from "../src/canvas.ts";
import { expect, peopleTest, test } from "../src/fixtures.ts";
import { sessionCookie } from "../src/owner.ts";
import { sendCanvas } from "../src/seed-people.ts";
import { signUp } from "../src/signup.ts";
import { axeProblems } from "../src/ui/axe.ts";
import { allowClipboard } from "../src/clipboard.ts";

const WIDTH = 390;
const phone = { viewport: { width: WIDTH, height: 844 } };
test.use(phone);
peopleTest.use(phone);

/** As a browser with a text size of 32 px instead of 16 px draws the page; asked again after each new page. */
async function doubleText(page: Page) {
  await page.evaluate(() => document.documentElement.style.setProperty("font-size", "32px", "important"));
  await page.evaluate(() => document.fonts.ready.then(() => true));
}

/**
 * What reaches past the right edge of the screen or of the open dialog, is cut by its own box without an ellipsis, or
 * is a settings row's text squeezed to a few letters a line or a list squeezed to no height.
 */
const cut = (page: Page) =>
  page.evaluate(() => {
    const found = new Set<string>();
    if (getComputedStyle(document.documentElement).fontSize !== "32px") found.add("the text is not doubled");
    const root = document.querySelector('[role="dialog"], dialog[open]') ?? document.body;
    const edge = root === document.body ? document.documentElement.clientWidth : root.getBoundingClientRect().right;
    if (document.documentElement.scrollWidth > innerWidth) found.add(`the page is ${document.documentElement.scrollWidth} px wide`);
    for (const el of [root, ...Array.from(root.querySelectorAll("*"))]) {
      if (el.closest("svg, option, .sr-only, .cz-body") || !el.checkVisibility({ opacityProperty: true, visibilityProperty: true }))
        continue;
      const box = el.getBoundingClientRect();
      const style = getComputedStyle(el);
      const what = `${el.tagName.toLowerCase()}.${el.getAttribute("class") ?? ""} "${(el.textContent ?? "").trim().slice(0, 30)}"`;
      if (box.width > 1 && box.right > edge + 1) found.add(`${what} ends at ${Math.round(box.right)}`);
      const scrolls = style.overflowX === "auto" || style.overflowX === "scroll";
      if (el.matches(".set-tx:not(:has(+ .set-value))") && box.width < 128) found.add(`${what} is ${Math.round(box.width)} px wide`);
      if (el.matches(".set-cells, .cell-g") && el.scrollHeight > el.clientHeight + 1) found.add(`${what} is ${el.clientHeight} px high`);
      const typed = el.matches("input, textarea, select");
      if (
        el.scrollWidth > el.clientWidth + 1 &&
        el.clientWidth > 1 &&
        !typed &&
        style.overflowX !== "visible" &&
        style.textOverflow !== "ellipsis"
      )
        found.add(`${what} ${scrolls ? "scrolls sideways" : "is cut"}: ${el.scrollWidth} in ${el.clientWidth}`);
    }
    return [...found];
  });

/** The page behind one title, once it has loaded. */
async function fits(page: Page) {
  await expect(page.getByRole("heading", { level: 1 }).last()).toBeVisible();
  await expect(page.getByText("Loading…")).toHaveCount(0);
  await expect(page.getByText(/^There's no page at /)).toHaveCount(0);
  await doubleText(page);
  expect.soft(await cut(page)).toEqual([]);
}

peopleTest("the @name after signing up fits at 200 % text, with every button in reach", async ({ page, cadenza }) => {
  const shows = async (button: string) => {
    const at = page.getByRole("button", { name: button, exact: true });
    await at.scrollIntoViewIfNeeded();
    await expect(at).toBeInViewport({ ratio: 0.95 });
  };
  await signUp(page, cadenza.people!.sink, "nguyen.thi.phuong.thao@acme.dev");
  await expect(page.getByRole("heading", { level: 1, name: "Your @name" })).toBeVisible();
  await fits(page);
  // The field is too narrow for it, and Continue makes the whole name live.
  await expect(page.getByText("@nguyen.thi.phuong.thao", { exact: true })).toBeVisible();
  await shows("Continue");
  await shows("Not now");
  await page.getByRole("textbox", { name: "@name" }).fill("mai");
  await page.getByRole("button", { name: "Continue" }).click();
  await expect(page.getByRole("button", { name: /^@mai\./ })).toHaveCount(2);
  await fits(page);
  await shows("Continue");
  await shows("Not now");
});

peopleTest("the line before a first send fits at 200 % text, also while the @name is changed", async ({ app, page, cadenza }) => {
  const { client, token } = await cadenza.people!.arrive("nguyen.thi.phuong.thao@acme.dev");
  const id = await makeCanvas(client, "Quarter plan", "# Quarter plan");
  await app.become(token);
  await page.goto(`/a/${id}`);
  await app.moreMenu("Share");
  const dialog = app.share;
  await expect(dialog.getByText("They will see you as @nguyen.thi.phuong.thao")).toBeVisible();
  await doubleText(page);
  expect.soft(await cut(page)).toEqual([]);
  await dialog.getByRole("button", { name: "Change your @name" }).click();
  await dialog.getByRole("textbox", { name: "They will see you as" }).fill("Thảo");
  await dialog.getByRole("combobox", { name: "Email or @name" }).fill("@alex");
  await dialog.getByRole("button", { name: "Send", exact: true }).click();
  await expect(dialog.getByRole("button", { name: "@thao" })).toBeVisible();
  expect.soft(await cut(page)).toEqual([]);
});

peopleTest(
  "a long @name fits at 200 % text for an admin, in both logs and in its owner's Change dialog",
  async ({ app, page, cadenza }) => {
    const long = "nguyen.thi.hoang.minh.phuong";
    const { client, token } = await cadenza.people!.join(long, "Minh Phuong");
    await sendCanvas(client, "Hello there");
    await page.goto("/admin/users");
    await page
      .getByRole("list", { name: "Users" })
      .getByRole("button", { name: new RegExp(`^${long}`) })
      .click();
    const take = page.getByRole("button", { name: `Remove the name @${long}` });
    await expect(take).toBeVisible();
    await doubleText(page);
    expect.soft(await cut(page)).toEqual([]);
    await take.click();
    await expect(app.dialog(/^Remove the name @/).getByRole("button", { name: "Remove @name" })).toBeVisible();
    expect.soft(await cut(page)).toEqual([]);
    await page.keyboard.press("Escape");

    await page.route("**/api/v1/admin/log", (r) =>
      r.fulfill({ json: { items: [{ at: Date.now(), actor: "yuki", action: "handle-remove", target: `@${long}` }] } }),
    );
    await page.route("**/api/v1/auth/log", (r) =>
      r.fulfill({ json: { entries: [{ id: "1", at: Date.now(), kind: "handle_removed", detail: `@${long}` }] } }),
    );
    await page.goto("/admin/log");
    const said = page.getByText("Removed a @name");
    await expect(said).toBeVisible();
    await fits(page);
    // Read whole, not ended by an ellipsis.
    expect(await said.evaluate((el) => el.scrollWidth <= el.clientWidth + 1)).toBe(true);

    await app.become(token);
    await app.settings("people");
    await page.getByRole("button", { name: "Change your @name" }).click();
    await expect(app.dialog("Change your @name")).toContainText(`@${long} stays yours for 90 days.`);
    await doubleText(page);
    expect.soft(await cut(page)).toEqual([]);
  },
);

peopleTest("a person's page keeps its lists and its switch at 200 % text", async ({ app, page, cadenza }) => {
  await cadenza.owner.client.call("copy-send", { params: { id: app.id("u1") }, body: { to: "@mai" } });
  await app.settings("people");
  await page.locator(".set-open").first().click();
  await expect(
    app
      .dialog()
      .getByRole("button", { name: /^Take back/ })
      .first(),
  ).toBeVisible();
  await doubleText(page);
  expect.soft(await cut(page)).toEqual([]);
});

test("an agent's request keeps both answers on the card at 200 % text", async ({ page }) => {
  const request = { id: "r1", artifact_id: "t_1", title: "Plan", session_id: "s", machine_id: "m", agent: "Codex" };
  await page.route("**/api/v1/publish-requests", (r) =>
    r.fulfill({ json: { requests: [{ ...request, dest: "host", host: "Mutex", status: "open", created_at: Date.now() }] } }),
  );
  await page.goto("/shared");
  await expect(page.getByRole("button", { name: "Allow publishing" })).toBeVisible();
  await doubleText(page);
  expect.soft(await cut(page)).toEqual([]);
});

test("a long title leaves room for what Share is for at 200 % text", async ({ app, page, cadenza }) => {
  const title = "Kế hoạch triển lãm ảnh mùa xuân tại Thành phố Hồ Chí Minh, danh sách tác phẩm và lịch gặp nghệ sĩ";
  await page.goto(`/a/${await makeCanvas(cadenza.owner.client, title, `# ${title}`)}`);
  await app.moreMenu("Share");
  await doubleText(page);
  const body = await app.share.locator(".dlg-b").boundingBox();
  expect(body?.height).toBeGreaterThan(400);
});

test("the library fits at 200 % text", async ({ app, page }) => {
  await app.gotoLibrary();
  await expect(app.row(/Checkout tests/).first()).toBeVisible();
  await doubleText(page);
  expect.soft(await cut(page)).toEqual([]);
});

test("Share fits at 200 % text", async ({ app, page }) => {
  await app.open("u1");
  await app.moreMenu("Share");
  await expect(app.share.getByText("Send a copy")).toBeVisible();
  await doubleText(page);
  expect.soft(await cut(page)).toEqual([]);
});

test("the trace fits at 200 % text", async ({ app, page }) => {
  await app.open("u1");
  await app.moreMenu(/^Trace/);
  await expect(
    app
      .dialog(/^Trace of/)
      .getByRole("listitem")
      .first(),
  ).toBeVisible();
  await doubleText(page);
  expect.soft(await cut(page)).toEqual([]);
});

for (const section of [
  "appearance",
  "keyboard",
  "notes",
  "sync",
  "web-sources",
  "clients",
  "access",
  "sharing",
  "pictures",
  "notifications",
  "server",
])
  test(`Settings, ${section} fits at 200 % text`, async ({ app, page }) => {
    await app.settings(section);
    await fits(page);
  });
for (const colorScheme of ["light", "dark"] as const)
  test(`the licences open from About, read well with a screen reader and fit at 200 % text, ${colorScheme}`, async ({ app, page }) => {
    await page.emulateMedia({ colorScheme });
    await app.settings("server");
    await page.getByRole("link", { name: /^Open-source licences/ }).click();
    await expect(page.getByRole("heading", { level: 1, name: "Open-source licences" })).toBeVisible();
    await expect(page.getByText("Permission is hereby granted, free of charge").first()).toBeVisible();
    await expect(page.locator("html")).toHaveAttribute("data-mode", colorScheme);
    expect.soft(await axeProblems(page)).toEqual([]);
    await fits(page);
  });
test.describe(() => {
  // The service worker would answer in the route's place.
  test.use({ serviceWorkers: "block" });
  test("the message that the server is away keeps its words together at 200 % text", async ({ app, page }) => {
    await app.settings("server");
    const row = page.getByRole("link", { name: /^Open-source licences/ });
    await expect(row).toBeVisible();
    await page.context().setOffline(true);
    await row.click();
    const away = page.getByRole("status").filter({ hasText: "Cadenza keeps trying" });
    await expect(away).toBeVisible();
    const beside = async () => {
      const [words, reload] = await Promise.all([away.locator("span").boundingBox(), away.getByRole("button").boundingBox()]);
      return { words: words!.width, below: reload!.y >= words!.y + words!.height };
    };
    expect((await beside()).below).toBe(false);
    await doubleText(page);
    const big = await beside();
    expect(big.below).toBe(true);
    expect(big.words).toBeGreaterThan(260);
  });
});
for (const section of ["people", "account"])
  peopleTest(`Settings, ${section} fits at 200 % text`, async ({ app, page }) => {
    await app.settings(section);
    await fits(page);
  });

test("a CLI's sessions and settings fit at 200 % text", async ({ app, page }) => {
  await app.settings("clients");
  await page
    .getByRole("region", { name: "CLIs" })
    .getByRole("button", { name: /^macbook/ })
    .click();
  await expect(
    app
      .dialog("macbook")
      .getByRole("button", { name: /^Revoke / })
      .first(),
  ).toBeVisible();
  await doubleText(page);
  expect.soft(await cut(page)).toEqual([]);
});

peopleTest("Company SSO fits at 200 % text", async ({ app, page }) => {
  await page.goto("/admin/signin");
  await page.getByRole("button", { name: /Company SSO/ }).click();
  await expect(app.dialog("Company SSO")).toBeVisible();
  await doubleText(page);
  expect.soft(await cut(page)).toEqual([]);
});

for (const section of ["users", "invites", "signin", "reports", "log", "server"])
  peopleTest(`Admin, ${section} fits at 200 % text`, async ({ page }) => {
    await page.goto(`/admin/${section}`);
    await fits(page);
  });

test("the page a canvas is written on fits at 200 % text", async ({ page }) => {
  await page.goto("/new");
  await expect(canvasText(page)).toBeVisible();
  await doubleText(page);
  expect.soft(await cut(page)).toEqual([]);
  await writeCanvas(page, "A title\n\nSome words to look at\n\n- [ ] and a thing to do");
  await doubleText(page);
  expect.soft(await cut(page)).toEqual([]);
});

peopleTest("Shared with you and a share request fit at 200 % text", async ({ app, page }) => {
  await page.goto("/shared");
  await expect(page.getByRole("list", { name: "Shared with you" }).getByRole("listitem").first()).toBeVisible();
  await doubleText(page);
  expect.soft(await cut(page)).toEqual([]);
  await app.gotoLibrary();
  await expect(app.button("Accept once")).toBeVisible();
  await doubleText(page);
  expect.soft(await cut(page)).toEqual([]);
});

test("both answers to an agent's publish request fit at 200 % text", async ({ page }) => {
  const ask = {
    id: "p1",
    artifact_id: "a",
    title: "Checkout",
    session_id: "s",
    machine_id: "m",
    agent: "codex",
    dest: "host",
    host: "Home",
  };
  await page.route("**/api/v1/publish-requests", (route) =>
    route.fulfill({ json: { requests: [{ ...ask, status: "open", created_at: Date.now() }] } }),
  );
  await page.goto("/shared");
  await expect(page.getByRole("button", { name: "Allow publishing" })).toBeVisible();
  await doubleText(page);
  expect.soft(await cut(page)).toEqual([]);
});

peopleTest("a sender's long name without spaces fits at 200 % text", async ({ page }) => {
  const name = "W".repeat(40);
  await page.route("**/api/v1/shared?*", async (route) => {
    const response = await route.fetch();
    const json = (await response.json()) as { items: { state: string; from: { name: string } }[] };
    for (const item of json.items) item.from.name = name;
    await route.fulfill({ response, json });
  });
  await page.goto("/shared");
  await expect(page.getByText(`From ${name}`).first()).toBeVisible();
  await doubleText(page);
  expect.soft(await cut(page)).toEqual([]);
});

/** The words of an element that a line break cuts in two. */
const brokenWords = (el: Locator) =>
  el.evaluate((root) => {
    const broken: string[] = [];
    const walk = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
    for (let node = walk.nextNode(); node; node = walk.nextNode())
      for (const word of (node.textContent ?? "").matchAll(/[\p{L}\p{N}]+/gu)) {
        const range = document.createRange();
        range.setStart(node, word.index);
        range.setEnd(node, word.index + word[0].length);
        if (new Set([...range.getClientRects()].map((r) => Math.round(r.top))).size > 1) broken.push(word[0]);
      }
    return broken;
  });

test("Agent access fits at 200 % text, and names the whole machine", async ({ app, page }) => {
  await app.open("u1");
  await app.moreMenu("Agent access");
  const dialog = app.dialog("Agent access");
  await dialog.getByRole("radio", { name: /Agents on one CLI/ }).click();
  const machine = dialog.getByLabel("Machine");
  await expect(machine).toBeVisible();
  await doubleText(page);
  expect.soft(await cut(page)).toEqual([]);
  const box = (await dialog.boundingBox())!;
  expect(box.x + box.width).toBeLessThanOrEqual(WIDTH);
  // The name and the arrow beside it.
  expect((await machine.boundingBox())!.width).toBeGreaterThan(230);
  expect(await machine.evaluate((el) => getComputedStyle(el).backgroundImage)).toContain("svg");
});

test("a link shows where it goes at 200 % text, also once it is copied", async ({ app, page, context }) => {
  await allowClipboard(context);
  await app.open("u1");
  await app.moreMenu("Share");
  await app.share.getByRole("radio", { name: "Publish" }).click();
  await app.share.getByRole("button", { name: /^Public pages/ }).click();
  await app.share.getByRole("button", { name: /^Page on / }).click();
  const row = app.share.locator(".cz-linkrow");
  await expect(row).toBeVisible();
  await doubleText(page);
  const link = row.getByRole("textbox");
  const width = async () => Math.round((await link.boundingBox())!.width);
  const before = await width();
  // "127.0.0.1" in this size.
  expect(before).toBeGreaterThan(9 * 15);
  await row.getByRole("button").click();
  await expect(row.getByRole("button")).toHaveText("Copied");
  expect(await width()).toBe(before);
});

test("on a phone the answer stays beside its check and Change goes below both, even with a tablet sidebar", async ({ app, page }) => {
  await openPost(
    page,
    await postAsking(app, [{ key: "q", text: "How should checkout work?", choices: ["Guest checkout", "Account only"] }]),
  );
  await page.getByRole("radio", { name: /Guest checkout/ }).click();
  await page.getByRole("button", { name: "Send", exact: true }).click();
  const card = app.card(/You answered/);
  const change = card.getByRole("button", { name: "Change", exact: true });
  await expect(change).toBeVisible();
  for (const large of [false, true]) {
    if (large) await doubleText(page);
    const answer = (await card.locator(".cz-answered-text").boundingBox())!;
    const check = (await card.locator(".cz-ans-ck").boundingBox())!;
    const action = (await change.boundingBox())!;
    expect.soft(check.y).toBeGreaterThanOrEqual(answer.y);
    expect.soft(action.y).toBeGreaterThanOrEqual(answer.y + answer.height);
    expect.soft(action.x + action.width).toBeLessThanOrEqual(WIDTH);
  }
  // A sidebar measured in rem must still leave room for the answer when text doubles.
  await page.setViewportSize({ width: 768, height: 1024 });
  await expect(page.locator(".sidebar")).toBeVisible();
  expect(await brokenWords(card.locator(".cz-answered-text"))).toEqual([]);
  expect(await page.locator(".side-h").evaluate((bar) => bar.scrollWidth - bar.clientWidth)).toBeLessThanOrEqual(1);
});

test("no word is broken in Notifications and in the choices of a question at 200 % text", async ({ app, page }) => {
  await app.settings("notifications");
  await expect(page.getByRole("switch").first()).toBeVisible();
  await doubleText(page);
  expect.soft(await brokenWords(page.getByRole("heading", { level: 1 }))).toEqual([]);
  for (const text of await page.locator(".set-cell > .set-tx").all()) expect.soft(await brokenWords(text)).toEqual([]);
  await openPost(page, await postAsking(app, [{ key: "q", text: "Which queue?", choices: ["River (Postgres)", "Asynq (Redis)"] }]));
  const choices = page.locator(".cz-ask .cz-choice-text");
  await expect(choices.first()).toBeVisible();
  await doubleText(page);
  for (const choice of await choices.all()) expect.soft(await brokenWords(choice)).toEqual([]);
});

for (const big of [false, true])
  test(`what is new covers neither the title nor its count at ${big ? 200 : 100} % text`, async ({ app, page }) => {
    await app.gotoLibrary();
    await expect(app.row(/Checkout tests/).first()).toBeVisible();
    await app.arrive(`pill-${big}`, { session: "extra", title: `Arrived ${big}`, template: "experiment" });
    await expect(app.newArtifacts).toBeVisible({ timeout: 15_000 });
    if (big) await doubleText(page);
    const pill = (await app.newArtifacts.boundingBox())!;
    const title = (await page.locator("h1 .lt-n").boundingBox())!;
    const apart = pill.x >= title.x + title.width || pill.y >= title.y + title.height;
    expect(apart, JSON.stringify({ pill, title })).toBe(true);
    expect(pill.x).toBeGreaterThanOrEqual(0);
    expect(pill.x + pill.width).toBeLessThanOrEqual(WIDTH);
    expect(pill.y + pill.height).toBeLessThanOrEqual(844);
    // One line in its pill.
    expect(await app.newArtifacts.evaluate((el) => el.scrollHeight - el.clientHeight)).toBeLessThanOrEqual(0);
  });

test("all text of an artifact grows, and stays as it was at the usual size", async ({ app, page }) => {
  await app.open("a1");
  const label = page.locator(".cz-metric-label").first();
  await expect(label).toBeVisible();
  const size = () => label.evaluate((el) => getComputedStyle(el).fontSize);
  expect(await size()).toBe("12px");
  await doubleText(page);
  expect(await size()).toBe("24px");
  await page.setViewportSize({ width: 1280, height: 800 });
  await page.reload();
  await expect(label).toBeVisible();
  expect(await size()).toBe("12px");
});

test.describe("on a wide screen", () => {
  test.use({ viewport: { width: 1440, height: 900 } });

  test("a sidebar row keeps its whole time after a long line", async ({ app }) => {
    await app.open("a1");
    const rows = app.sidebar.locator(".lrow .meta:has(> .when)");
    await expect(rows.first()).toBeVisible();
    // Every row says something long, as "Codex on a computer with a long name wants to read it" does.
    const cutTimes = await rows.evaluateAll((all) =>
      all.flatMap((meta) => {
        const said = meta.querySelector(":scope > :is(.flag, .verdict, .acc) > span, :scope > :is(.flag, .verdict, .acc)")!;
        said.append(" and every agent on a computer with a long name");
        const when = meta.querySelector(".when")!.getBoundingClientRect();
        return when.width > 0 && when.right <= meta.getBoundingClientRect().right + 0.5 ? [] : [meta.textContent];
      }),
    );
    expect(cutTimes).toEqual([]);
    const icons = await rows.locator("svg").evaluateAll((all) => all.map((icon) => Math.round(icon.getBoundingClientRect().width)));
    expect(icons.length).toBeGreaterThan(0);
    expect(icons.filter((px) => px < 12)).toEqual([]);
  });

  test("Send's error in a long Share dialog comes into view", async ({ app, page }) => {
    await page.route("**/api/v1/artifacts/*/send", (r) =>
      r.fulfill({ status: 404, json: { error: { kind: "not_found", message: "nobody here is called @nobody", fix: "check the @name" } } }),
    );
    await app.open("u1");
    await app.moreMenu("Share");
    const dialog = app.share;
    // Taller than this seed makes it, as with a long note and several sources.
    await dialog.getByRole("textbox", { name: "They will see you as" }).fill("yuki");
    await expect(dialog.getByLabel("Email or @name")).toBeVisible();
    await dialog.locator(".share-view > .dlg-hint").evaluate((el) => (el.style.paddingBottom = "20rem"));
    const to = dialog.getByLabel("Email or @name");
    const alert = dialog.getByRole("alert");
    /** Leaves the field as the last thing in sight, so what comes under it is not. */
    const fieldLast = () =>
      dialog.locator(".dlg-b").evaluate((body) => {
        const field = body.querySelector("[aria-label='Email or @name']")!;
        body.scrollTop += field.getBoundingClientRect().bottom - body.getBoundingClientRect().bottom + 4;
      });
    await to.fill("@nobody");
    await to.press("Enter");
    await fieldLast();
    await to.press("Enter");
    await expect(alert).toHaveText(/Not sent to @nobody/);
    await expect(alert).toBeInViewport({ ratio: 0.95 });
    await expect(dialog.getByRole("list", { name: "People added" })).toContainText("Nobody here is called @nobody");
    // Pressed again, the same answer comes into view again.
    await fieldLast();
    await expect(alert).not.toBeInViewport({ ratio: 1 });
    await to.press("Enter");
    await expect(alert).toBeInViewport({ ratio: 0.95 });
  });
});

peopleTest("Invites on a server without email fits at 200 % text", async ({ page }) => {
  await page.route("**/api/v1/auth/settings", async (route) => {
    const response = await route.fetch();
    await route.fulfill({ response, json: { ...((await response.json()) as object), mail_ready: false } });
  });
  await page.goto("/admin/invites");
  await expect(page.getByText("CADENZA_SMTP_FROM=")).toBeVisible();
  await fits(page);
});

peopleTest("Admin's Server rows keep their labels at 200 % text", async ({ page }) => {
  await page.goto("/admin/server");
  const label = page.getByText("Version", { exact: true });
  await expect(label).toBeVisible();
  await doubleText(page);
  const box = await label.evaluate((el) => ({ cut: el.scrollWidth > el.clientWidth, lines: el.getBoundingClientRect().height / 32 }));
  expect(box.cut).toBe(false);
  expect(box.lines).toBeLessThan(2);
});

test("the question bar keeps its arrows beside the count at 200 % text, and scrolls away", async ({ app, page }) => {
  const yesNo = (text: string, at: string) => ({ text, choices: ["Yes", "No"], at });
  const post = await postAsking(app, [yesNo("Ship on Monday?", "what_happened"), yesNo("Keep the old logs?", "fix")]);
  await openPost(page, post);
  const bar = page.locator(".cz-qbar");
  await expect(bar).toBeVisible();
  // What the buttons do is said once, not under every question.
  await expect(page.getByRole("button", { name: "Skip" })).toHaveCount(2);
  const hint = page.locator("p.cz-hint").filter({ hasText: "Skip" });
  await expect(hint).toHaveCount(1);
  await page.evaluate(() => document.fonts.ready);
  expect
    .soft(await hint.evaluate((el) => Math.round(el.clientHeight / parseFloat(getComputedStyle(el).lineHeight))))
    .toBeLessThanOrEqual(3);
  const bottom = () => bar.evaluate((el) => el.getBoundingClientRect().bottom);
  const toEnd = () => page.evaluate(() => scrollTo(0, document.documentElement.scrollHeight));
  await toEnd();
  expect(await bottom()).toBeGreaterThan(0);
  await doubleText(page);
  const middles = await bar.getByRole("button").evaluateAll((all) =>
    all.map((el) => {
      const b = el.getBoundingClientRect();
      return Math.round(b.top + b.height / 2);
    }),
  );
  expect.soft(middles).toHaveLength(3);
  expect.soft(new Set(middles).size).toBe(1);
  expect.soft(await cut(page)).toEqual([]);
  await toEnd();
  expect(await bottom()).toBeLessThan(0);
});

test("a note's tools are one row that scrolls sideways when the browser's text is 32 px", async ({ playwright, cadenza }) => {
  const { client, token } = cadenza.owner;
  const url = cadenza.server.url;
  const id = await makeCanvas(client, "Shop before the holidays", "Count the stock.");
  // The browser's own setting: unlike a size set in the page, it also moves the widths the styles ask for.
  const browser = await playwright.chromium.launch({ args: ["--blink-settings=defaultFontSize=32"] });
  try {
    const context = await browser.newContext({ ...phone, hasTouch: true, isMobile: true });
    await context.addCookies([{ name: sessionCookie, value: token, url }]);
    const page = await context.newPage();
    await page.goto(`${url}/a/${id}`);
    await page.getByRole("button", { name: "Edit", exact: true }).first().click();
    const tools = page.getByRole("toolbar", { name: "Insert" });
    await expect(tools).toBeVisible();
    expect(await page.evaluate(() => getComputedStyle(document.documentElement).fontSize)).toBe("32px");
    const rows = await tools
      .getByRole("button")
      .evaluateAll((all) => new Set(all.map((b) => Math.round(b.getBoundingClientRect().top))).size);
    expect(rows).toBe(1);
    // The last one is reached, and only the row moves for it.
    const find = tools.getByRole("button", { name: "Find" });
    await find.focus();
    await expect(find).toBeInViewport({ ratio: 0.99 });
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(WIDTH);
  } finally {
    await browser.close();
  }
});
