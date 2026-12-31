// Somebody else's artifact, opened to you as itself: the invitation, its rows, its page, leaving it, and when it closed.
import type { Client } from "@cadenza/app-transport";
import type { Locator, Page } from "@playwright/test";
import { Machine } from "../src/agent.ts";
import { makeCanvas, newVersion } from "../src/canvas.ts";
import { expect, peopleTest as test } from "../src/fixtures.ts";
import { tabKey } from "../src/keyboard.ts";
import { exampleData } from "../src/seed.ts";
import { axeProblems } from "../src/ui/axe.ts";

// Requests must reach page.route, not the service worker.
test.use({ serviceWorkers: "block" });

/** Writes a note and opens it to the account the browser is signed in to. */
async function give(from: Client, title: string, role: "view" | "edit"): Promise<string> {
  const id = await makeCanvas(from, title, `# ${title}\n\nTen days, two bags.`);
  await from.call("share-give", { params: { id }, body: { to: "@yuki", role } });
  return id;
}

test("you accept a note, read it as it is now, and leave it", async ({ app, page, cadenza }) => {
  const { client: ben } = await cadenza.people!.join("ben", "Ben");
  const trip = await give(ben, "Trip", "edit");

  await page.goto("/shared");
  const request = page.getByRole("listitem").filter({ hasText: "Ben wants to share a note with you" });
  await expect(request).toContainText("You can edit it and view older versions.");
  await expect(request).not.toContainText("Trip");
  await request.getByRole("button", { name: "Always accept" }).click();
  const row = page.getByRole("list", { name: "Shared with you" }).getByRole("listitem").filter({ hasText: "Trip" });
  await expect(row).toContainText("From Ben · can edit");
  await expect(page.getByText(/^Copy from Mai Tran\s· version/)).toBeVisible();

  await page.goto("/");
  await expect(app.row("Trip")).toContainText(/Ben.*Can edit/);
  await app.row("Trip").click();
  await expect(page).toHaveURL(new RegExp(`/a/${trip}$`));
  const line = page.getByRole("button", { name: "Ben's · you can edit" });
  await expect(line).toHaveText("Ben's · you can edit");
  await expect(page.getByText("Ten days, two bags.")).toBeVisible();
  await newVersion(ben, trip);
  await expect(
    page
      .getByRole("tab", { name: /2/ })
      .or(page.getByRole("button", { name: /[Vv]ersion 2/ }))
      .first(),
  ).toBeVisible();

  await line.press("Enter");
  await expect(app.dialog("Who can see it").getByRole("listitem")).toHaveCount(2);
  expect(await axeProblems(page)).toEqual([]);
  await page.keyboard.press("Escape");
  await expect(line).toBeFocused();

  await page.setViewportSize({ width: 390, height: 844 });
  await page.addStyleTag({ content: "html{font-size:200%!important}" });
  await app.moreMenu(/^Leave/);
  await app.dialog("Leave?").getByRole("button", { name: "Leave" }).click();
  await expect(page.getByText("You left “Trip”")).toBeVisible();
  await expect(app.row("Trip")).toHaveCount(0);
  await page.goto(`/a/${trip}`);
  await expect(page.getByRole("alert")).toContainText("No longer available");
});

test("a note that is closed while you read it goes from the screen, and says whose it was", async ({ page, cadenza }) => {
  const { client: cleo } = await cadenza.people!.join("cleo", "Cleo");
  const first = await give(cleo, "Budget", "view");
  await cadenza.owner.client.call("shared-decide", { params: { id: first }, body: { decision: "always" } });
  await page.goto(`/a/${first}`);
  await expect(page.getByRole("button", { name: "Cleo's · you can view" })).toBeVisible();
  await cleo.call("artifact-delete", { params: { id: first } });
  await expect(page.getByRole("alert")).toContainText("Cleo");
  await expect(page.getByText("Ten days, two bags.")).toHaveCount(0);
});

test("leaving on one device closes it on another that has it open", async ({ page, cadenza }) => {
  const { client: ben } = await cadenza.people!.join("ben", "Ben");
  const you = cadenza.owner.client;
  const trip = await give(ben, "Trip", "edit");
  await you.call("shared-decide", { params: { id: trip }, body: { decision: "once" } });
  await page.goto(`/a/${trip}`);
  await expect(page.getByRole("button", { name: "Ben's · you can edit" })).toBeVisible();
  await you.call("shared-leave", { params: { id: trip } });
  await expect(page.getByRole("alert")).toContainText("It was deleted, or Ben stopped sharing it with you.");
  await expect(page.getByText("Ten days, two bags.")).toHaveCount(0);
});

test("the writing address of a note you can only view opens it to read", async ({ page, cadenza }) => {
  const { client: ben } = await cadenza.people!.join("ben", "Ben");
  const trip = await give(ben, "Trip", "view");
  await cadenza.owner.client.call("shared-decide", { params: { id: trip }, body: { decision: "once" } });
  await page.goto(`/a/${trip}/edit`);
  await expect(page).toHaveURL(new RegExp(`/a/${trip}$`));
  await expect(page.getByRole("button", { name: "Ben's · you can view" })).toBeVisible();
  await expect(page.getByRole("textbox", { name: "Note text" })).toHaveCount(0);
});

test("the writing address of a note you can edit opens the editor", async ({ page, cadenza }) => {
  const { client: ben } = await cadenza.people!.join("ben", "Ben");
  const trip = await give(ben, "Trip", "edit");
  await cadenza.owner.client.call("shared-decide", { params: { id: trip }, body: { decision: "once" } });
  await page.goto(`/a/${trip}/edit`);
  await expect(page.getByRole("textbox", { name: "Note text" })).toBeVisible();
  await expect(page.getByText("Ben's · you can edit")).toBeVisible();
  await expect(page).toHaveURL(new RegExp(`/a/${trip}/edit$`));
});

test("in the library a copy says that it is one and whose", async ({ app, page }) => {
  await page.goto("/");
  await expect(app.row("Onboarding flow v2")).toContainText(/Mai Tran.*Copy/);
});

test("you hear who can open what you shared, and its row says how many", async ({ app, page, cadenza }) => {
  const { client: khoa } = await cadenza.people!.join("khoa", "Khoa");
  const you = cadenza.owner.client;
  const offer = await makeCanvas(you, "Offer", "# Offer\n\nTen days.");
  // What happened before the page listens is no news.
  await Promise.all([page.waitForResponse("**/api/v1/events/stream*"), page.goto("/")]);
  await expect(app.row("Offer")).toBeVisible();
  await you.call("share-give", { params: { id: offer }, body: { to: "@khoa", role: "view" } });
  await khoa.call("shared-decide", { params: { id: offer }, body: { decision: "once" } });
  await expect(page.getByText("Khoa joined “Offer”")).toBeVisible();
  await expect(app.row("Offer")).toContainText("1 person");
  await page.getByRole("button", { name: "Open", exact: true }).click();
  await expect(page).toHaveURL(new RegExp(`/a/${offer}$`));
});

/** The parts of the page whose text is wider than the place it has, and those taller than `lines` lines. */
const badlySet = (page: Page, selector: string, lines: number) =>
  page.locator(selector).evaluateAll(
    (els, most) =>
      els
        .map((el) => {
          const height = parseFloat(getComputedStyle(el).lineHeight) || parseFloat(getComputedStyle(el).fontSize) * 1.5;
          return {
            text: el.textContent,
            // Words in a line have no width of their own to be wider than; Firefox reports their text there.
            wide: getComputedStyle(el).display !== "inline" && el.scrollWidth > el.clientWidth + 1,
            lines: Math.round(el.getBoundingClientRect().height / height),
          };
        })
        .filter((x) => x.wide || x.lines > most),
    lines,
  );

test("a long name keeps what you may do in sight, beside a question and with text at 200 %", async ({ page, cadenza }) => {
  const name = "Nguyễn Hoàng Thị Phương Uyên Trần Lê Đặng Quỳnh Như";
  const { client: ben, token } = await cadenza.people!.join("ben", name);
  const box = await Machine.pair(cadenza.server.url, { client: ben, token }, "ben-laptop", cadenza.server.dir);
  const data = JSON.stringify(await exampleData("incident"));
  const claude = { agent: "claude-code", id: "long-name", repo: "shop" };
  const { thread } = await box.json<{ thread: string }>(claude, [
    "post",
    "--new",
    "--title",
    "Outage",
    "--template",
    "incident",
    "--data",
    data,
  ]);
  await box.json(claude, ["ask", "Retry them?", "--choice", "Yes", "--choice", "No", "--why", "Two failed", "--artifact", thread]);
  await ben.call("share-give", { params: { id: thread }, body: { to: "@yuki", role: "edit" } });
  await cadenza.owner.client.call("shared-decide", { params: { id: thread }, body: { decision: "once" } });
  await page.goto(`/a/${thread}`);
  const line = page.getByRole("button", { name: `${name}'s · you can edit` });
  await expect(line).toBeVisible();
  const row = page.locator(".compact .lrow", { hasText: "Outage" }).first();
  await expect(row.locator(".from > span")).toBeVisible();
  await expect(row.locator(".wait")).toContainText(/asks a question/i);
  await expect(row.locator(".see")).toHaveAttribute("title", /You can edit it/);
  expect(await badlySet(page, ".compact .from > span", 3)).toEqual([]);
  for (const width of [1280, 390]) {
    await page.setViewportSize({ width, height: 800 });
    await page.addStyleTag({ content: "html{font-size:200%!important}" });
    await expect(line).toBeVisible();
    expect(await badlySet(page, ".cz-member-line span, .compact .from > span", 9)).toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0);
  }
});

/** Where these words of an element are drawn: on how many lines, and up to which right edge. */
const drawn = (el: Locator, words: string) =>
  el.evaluate((e, w) => {
    const walk = document.createTreeWalker(e, NodeFilter.SHOW_TEXT);
    for (let n = walk.nextNode(); n; n = walk.nextNode()) {
      const at = (n.nodeValue ?? "").replaceAll("\u00a0", " ").indexOf(w);
      if (at < 0) continue;
      const range = document.createRange();
      range.setStart(n, at);
      range.setEnd(n, at + w.length);
      const rects = Array.from(range.getClientRects());
      return { lines: new Set(rects.map((r) => Math.round(r.top))).size, right: Math.max(...rects.map((r) => r.right)) };
    }
    return { lines: 0, right: 0 };
  }, words);

for (const size of [16, 32]) {
  test(`beside a long name what you may do stays in sight, at ${size} px text`, async ({ app, page, cadenza }) => {
    const { client } = await cadenza.people!.join(`phuong${size}`, "Nguyễn Thị Minh Khai Phương");
    const id = await give(client, `Trip ${size}`, "view");
    await cadenza.owner.client.call("shared-decide", { params: { id }, body: { decision: "always" } });
    await page.setViewportSize({ width: 390, height: 844 });
    const whole = async (el: Locator, words: string) => {
      await expect(el).toBeVisible();
      await page.evaluate((px) => document.documentElement.style.setProperty("font-size", `${px}px`, "important"), size);
      const { lines, right } = await drawn(el, words);
      expect(lines).toBe(1);
      expect(right).toBeLessThanOrEqual(390);
    };
    await page.goto("/shared");
    await whole(page.getByRole("listitem").filter({ hasText: `Trip ${size}` }), "can view");
    await page.goto("/");
    // The whole name comes first: the words beside the sign give way to it, and the sign says them.
    const given = app.row(`Trip ${size}`);
    await expect(given.locator(".from")).toHaveText("Nguyễn Thị Minh Khai Phương");
    await expect(given.locator(".see")).toHaveAttribute("title", /^You can view it/);
    await expect(given.locator(".see svg")).toBeInViewport({ ratio: 1 });
    await page.goto(`/a/${id}`);
    const line = page.getByRole("button", { name: /· you can view$/ });
    await whole(line, "you can view");
    await line.click();
    const rows = app.dialog("Who can see it").getByRole("listitem");
    await expect(rows).toHaveCount(2);
    await expect(rows.last()).toContainText("You");
    const owner = await drawn(rows.first(), "Owner");
    const you = await drawn(rows.last(), "Can view");
    expect(Math.abs(owner.right - you.right)).toBeLessThan(2);
  });
}

test("a server that doesn't name sharing shows none of it", async ({ app, page, cadenza }) => {
  const { client: dan } = await cadenza.people!.join("dan", "Dan");
  await give(dan, "Plan", "view");
  await app.serverWithout("share");
  await page.goto("/shared");
  await expect(page.getByText(/^From Mai Tran\s· version/)).toBeVisible();
  await expect(page.getByText(/Dan/)).toHaveCount(0);
  await page.goto("/");
  await expect(app.row("Onboarding flow v2")).toBeVisible();
  await expect(app.row("Plan")).toHaveCount(0);
});

test("a reader allows their agent, the owner sees the open, and switching off closes it", async ({ app, page, cadenza, browserName }) => {
  const { client: ben } = await cadenza.people!.join("ben", "Ben");
  const id = await give(ben, "Trip", "view");
  const { server, owner } = cadenza;
  await owner.client.call("shared-decide", { params: { id }, body: { decision: "always" } });
  const laptop = await Machine.pair(server.url, owner, "laptop", server.dir);
  const session = { agent: "codex", id: "reading", repo: "trips" };
  const version = page.waitForResponse("**/api/v1/version");
  await page.goto(`/a/${id}`);
  expect(await (await version).json()).toMatchObject({ features: expect.arrayContaining(["share", "member-agents"]) });
  const line = page.getByRole("button", { name: "Ben's · you can view" });
  await expect(line).toBeVisible();
  expect((await laptop.run(session, ["list"])).stdout).toContain("Trip");
  expect((await laptop.run(session, ["open", id, "--reason", "Check the packing list"])).code).toBe(2);
  const allow = page.getByRole("button", { name: "Allow on laptop" });
  await expect(allow).toBeVisible();
  await page.setViewportSize({ width: 390, height: 844 });
  const actions = app.card(/wants to read/).getByRole("button", { name: /Only this session|mute this session|Mute laptop/ });
  await expect(actions).toHaveCount(3);
  expect.soft(await actions.first().evaluate((el) => el.parentElement!.textContent)).not.toContain("·");
  for (const button of await actions.all()) expect.soft(await button.evaluate((el) => el.clientHeight)).toBeGreaterThanOrEqual(44);
  // At twice the text size the sidebar must still leave room for the request.
  await page.setViewportSize({ width: 768, height: 960 });
  await page.evaluate(() => document.documentElement.style.setProperty("font-size", "32px", "important"));
  expect.soft(await app.card(/wants to read/).evaluate((el) => el.clientWidth)).toBeGreaterThanOrEqual(320);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.emulateMedia({ reducedMotion: "reduce" });
  await allow.click();
  await expect(allow).toHaveCount(0);
  const confirmation = app.toast(/can read it/);
  await expect(confirmation).toBeVisible();
  // The first visit to the list needs a script. Neither message may cover the other.
  await page.context().setOffline(true);
  try {
    await line.press("Enter");
    // Firefox has kept the script, so there the list opens without a connection and nothing has to be said.
    if (browserName === "firefox") await expect(app.dialog("Who can see it")).toBeVisible();
    else {
      const away = app.toast(/Cadenza keeps trying/);
      await expect(away).toBeVisible();
      expect
        .soft(await away.evaluate((el) => el.getBoundingClientRect().bottom))
        .toBeLessThan(await confirmation.evaluate((el) => el.getBoundingClientRect().top));
    }
  } finally {
    await page.context().setOffline(false);
  }
  const open = () => laptop.run(session, ["open", id]);
  expect((await open()).stdout).toContain("Ten days, two bags.");
  const { lines } = await ben.call("trace", { params: { id } });
  expect(lines).toContainEqual(
    expect.objectContaining({ action: "opened", by_kind: "agent", person: expect.objectContaining({ handle: "yuki" }) }),
  );
  const toggle = page.getByRole("switch", { name: "Your agents can open this" });
  await expect(toggle).toBeChecked({ timeout: 15_000 });
  await app.dialog("Who can see it").getByRole("button", { name: "Close" }).press(tabKey(page));
  // Firefox stops at a part that scrolls before what is in it.
  if (browserName === "firefox") await page.keyboard.press(tabKey(page));
  await expect(toggle).toBeFocused();
  expect
    .soft(await toggle.evaluate((el) => parseFloat(getComputedStyle(el).borderRadius)))
    .toBeGreaterThanOrEqual(await toggle.evaluate((el) => el.clientHeight / 2));
  expect
    .soft(await page.getByText("Your agents can open this", { exact: true }).evaluate((el) => el.getBoundingClientRect().width))
    .toBeGreaterThanOrEqual(180);
  await page.route("**/shared-artifacts/*/agents", (route) => route.abort(), { times: 1 });
  await toggle.click();
  const error = app.dialog("Who can see it").getByRole("alert");
  await expect(error).toBeVisible();
  expect
    .soft(await error.evaluate((el) => el.getBoundingClientRect().top - el.previousElementSibling!.getBoundingClientRect().bottom))
    .toBeGreaterThanOrEqual(8);
  await toggle.click();
  await expect(toggle).not.toBeChecked();
  expect((await open()).code).not.toBe(0);
});

test("a missed sharing read recovers the member's switch and pending request without a reload", async ({ page, cadenza }) => {
  const { client: ben } = await cadenza.people!.join("ben", "Ben");
  const id = await give(ben, "Trip", "view");
  const { server, owner } = cadenza;
  const laptop = await Machine.pair(server.url, owner, "laptop", server.dir);
  await page.goto("/shared");
  const invitation = page.getByRole("listitem").filter({ hasText: "Ben wants to share a note with you" });
  await invitation.getByRole("button", { name: "Always accept" }).click();
  const path = `/api/v1/artifacts/${id}/sharing`;
  await page.route(`**${path}`, (route) => route.fulfill({ status: 503, contentType: "text/html", body: "Unavailable" }), { times: 1 });
  const missed = page.waitForResponse((r) => r.url().endsWith(path) && r.status() === 503);
  await page.getByRole("list", { name: "Shared with you" }).getByText("Trip", { exact: true }).click();
  await missed;
  const session = { agent: "codex", id: "reading", repo: "trips" };
  expect((await laptop.run(session, ["open", id, "--reason", "Check the packing list"])).code).toBe(2);
  await expect(page.getByRole("button", { name: "Allow on laptop" })).toBeVisible();
  await page.getByRole("button", { name: "Ben's · you can view" }).click();
  await expect(page.getByRole("switch", { name: "Your agents can open this" })).toBeChecked();
});

test("the owner count bypasses Publish and Leave keeps the title in its body", async ({ app, page, cadenza }) => {
  const mai = await cadenza.people!.join("mai2", "Mai");
  const title = "Dates and prices for delivery to all countries during the last month of the year";
  const id = await makeCanvas(cadenza.owner.client, title, "Monday");
  await page.goto(`/a/${id}`);
  await app.moreMenu("Share");
  await page.getByRole("radio", { name: "Publish" }).click();
  await page.keyboard.press("Escape");
  await cadenza.owner.client.call("share-give", { params: { id }, body: { to: "@mai2", role: "view" } });
  await mai.client.call("shared-decide", { params: { id }, body: { decision: "once" } });
  await page.getByRole("button", { name: "Shared with 1" }).click();
  // The loading dialog has the same title. Escape belongs to the sheet that replaces it.
  await expect(page.getByRole("dialog").getByRole("button", { name: "Back", exact: true })).toBeFocused();
  await expect.soft(page.getByRole("dialog")).toHaveAccessibleName("Who can see it");
  await page.keyboard.press("Escape");
  // One press on Publish makes it public, so Share never opens on that tab by itself.
  await app.moreMenu("Share");
  await expect(page.getByRole("radio", { name: "Share" })).toBeChecked();
  await expect(page.getByRole("radio", { name: "Publish" })).not.toBeChecked();
  await app.become(mai.token);
  await page.goto(`/a/${id}`);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.addStyleTag({ content: "html{font-size:200%!important}" });
  await page.locator(".cz-member-line").click();
  await page.getByRole("button", { name: "Leave", exact: true }).click();
  const dialog = page.getByRole("dialog");
  await expect(dialog).toHaveAccessibleName("Leave?");
  await expect(dialog).toContainText(title);
  await dialog.getByRole("button", { name: "Leave" }).click({ trial: true });
});
