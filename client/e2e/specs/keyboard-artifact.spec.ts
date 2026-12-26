import type { Page } from "@playwright/test";
import { expect, test } from "../src/fixtures.ts";
import { expectNothingOpened, expectRing, focused, path, press, scrolled } from "../src/keyboard.ts";
import { exampleData } from "../src/seed.ts";

// An open artifact by keyboard only: scrolling, sections, versions, comments, the star, sharing and the cards where an
// agent asks. After the page has loaded, nothing here clicks.

const title = (page: Page) => page.getByRole("heading", { level: 1 }).first();

/** Where focus is among everything on the page, so two stops with the same words are still two. */
const focusAt = (page: Page) => page.evaluate(() => [...document.querySelectorAll("*")].indexOf(document.activeElement ?? document.body));

/** The focused element sits inside the window, under the header that stays at the top. */
async function expectInView(page: Page): Promise<void> {
  const box = await focused(page).boundingBox();
  const header = await page.locator(".page-h, .back-bar").first().boundingBox();
  expect(box).not.toBeNull();
  expect(box!.y).toBeGreaterThanOrEqual((header?.y ?? 0) + (header?.height ?? 0) - 1);
  expect(box!.y).toBeLessThan(page.viewportSize()!.height);
}

test("j k scroll a line, ctrl D U half a page, G and g g go to the bottom and the top", async ({ app, page }) => {
  await page.setViewportSize({ width: 1280, height: 500 });
  await app.open("a7");
  await expect(title(page)).toBeFocused();
  await press(page, "j");
  await expect.poll(() => scrolled(page)).toBe(64);
  await press(page, "j");
  await expect.poll(() => scrolled(page)).toBe(128);
  await press(page, "k");
  await expect.poll(() => scrolled(page)).toBe(64);
  await press(page, "Control+d");
  await expect.poll(() => scrolled(page)).toBe(64 + 250);
  await press(page, "Control+u");
  await expect.poll(() => scrolled(page)).toBe(64);
  await press(page, "Shift+G");
  await expect
    .poll(() => page.evaluate(() => Math.ceil(window.scrollY + window.innerHeight) >= document.documentElement.scrollHeight))
    .toBe(true);
  expect(await scrolled(page)).toBeGreaterThan(64 + 250);
  await press(page, "g", "g");
  await expect.poll(() => scrolled(page)).toBe(0);
  // Scrolling moves the page, not focus.
  await expect(title(page)).toBeFocused();
  expect(path(page)).toBe(`/a/${app.id("a7")}`);
});

test("] ] and J go to the next section, [ [ and K back, with focus on the heading", async ({ app, page }) => {
  await page.setViewportSize({ width: 1280, height: 500 });
  await app.open("a7");
  await expect(title(page)).toBeFocused();
  const stops: number[] = [];
  for (const keys of [["]", "]"], ["Shift+J"], ["]", "]"], ["Shift+J"]]) {
    const before = await focusAt(page);
    await press(page, ...keys);
    await expect.poll(() => focusAt(page)).toBeGreaterThan(before);
    await expect(focused(page)).toHaveAttribute("data-keystop", "");
    await expectRing(page);
    await expectInView(page);
    stops.push(await focusAt(page));
  }
  expect(await scrolled(page)).toBeGreaterThan(0);
  await press(page, "Shift+K");
  await expect.poll(() => focusAt(page)).toBe(stops[2]);
  await expectInView(page);
  await press(page, "[", "[");
  await expect.poll(() => focusAt(page)).toBe(stops[1]);
  await press(page, "Shift+K", "[", "[");
  await expect(title(page)).toBeFocused();
  // From a section, j still scrolls and g g goes back to the top.
  await press(page, "Shift+J", "Shift+J", "Shift+J");
  const at = await scrolled(page);
  await press(page, "j");
  await expect.poll(() => scrolled(page)).toBe(at + 64);
  await press(page, "g", "g");
  await expect.poll(() => scrolled(page)).toBe(0);
});

test("v goes to the versions; h l and the arrows change the version", async ({ app, page }) => {
  const id = await app.arrive("kb-versions", { session: "extra", title: "Keyboard versions", template: "note" });
  const data = JSON.stringify(await exampleData("note"));
  await app.agent("extra").json(["post", "--artifact", id, "--title", "Keyboard versions, again", "--template", "note", "--data", data]);
  await app.open("kb-versions");
  const tab = (n: number) => page.getByRole("tablist", { name: "Versions" }).getByRole("tab", { name: new RegExp(`^Version ${n}\\b`) });
  await expect(tab(2)).toHaveAttribute("aria-selected", "true");
  await press(page, "h");
  await expect(tab(1)).toHaveAttribute("aria-selected", "true");
  await expect(page.getByRole("status").filter({ hasText: "Version 1 of 2" })).toBeAttached();
  await press(page, "h");
  await expect(tab(1)).toHaveAttribute("aria-selected", "true");
  await press(page, "l");
  await expect(tab(2)).toHaveAttribute("aria-selected", "true");
  await expect(page.getByRole("status").filter({ hasText: "Version 2 of 2" })).toBeAttached();
  await press(page, "v");
  await expect(tab(2)).toBeFocused();
  await expectRing(page);
  await press(page, "ArrowLeft");
  await expect(tab(1)).toBeFocused();
  await expect(tab(1)).toHaveAttribute("aria-selected", "true");
  await press(page, "End");
  await expect(tab(2)).toBeFocused();
  await press(page, "Home");
  await expect(tab(1)).toHaveAttribute("aria-selected", "true");
  // On the tabs the letters still work.
  await press(page, "l");
  await expect(tab(2)).toHaveAttribute("aria-selected", "true");
  expect(path(page)).toBe(`/a/${id}`);
});

test("v says so when there is only one version", async ({ app, page }) => {
  await app.open("a8");
  await press(page, "v");
  await expect(app.toast("There is only one version")).toBeVisible();
  await expect(title(page)).toBeFocused();
});

test("c writes a comment where letters are letters, and s and * star", async ({ app, page }) => {
  const id = await app.arrive("kb-comment", { session: "extra", title: "Keyboard comment", template: "note" });
  await app.open("kb-comment");
  await press(page, "c");
  const dialog = app.dialog("Comment");
  await expect(dialog.getByRole("textbox")).toBeFocused();
  // Every one of these is a key of the page; in the field they are text.
  await page.keyboard.type("js gg G ? : y S u");
  await expect(dialog.getByRole("textbox")).toHaveValue("js gg G ? : y S u");
  expect(path(page)).toBe(`/a/${id}`);
  await press(page, "Control+Enter");
  await expect(app.toast("Comment added")).toBeVisible();
  await expect(dialog).toBeHidden();
  await expect(app.artifact.getByText("js gg G ? : y S u")).toBeVisible();
  await expect(focused(page)).toHaveCount(1);

  await press(page, "s");
  await expect(app.toast(/^Starred/)).toBeVisible();
  await press(page, "*");
  await expect(app.toast(/^Unstarred/)).toBeVisible();
  // c again, then esc: nothing is sent and focus comes back.
  await press(page, "c");
  await expect(dialog.getByRole("textbox")).toBeFocused();
  await press(page, "Escape");
  await expect(dialog).toBeHidden();
  expect(path(page)).toBe(`/a/${id}`);
  await expect(focused(page)).toHaveCount(1);
});

test("S shares, y copies the link, i the id, w says who can read it, x exports and . opens the menu", async ({ app, page, context }) => {
  await context.grantPermissions(["clipboard-read", "clipboard-write"]);
  const copied = () => page.evaluate(() => navigator.clipboard.readText());
  await app.open("a5");
  const id = app.id("a5");
  await press(page, "Shift+S");
  const share = app.dialog("Refunds by country, Q4").and(app.share);
  await expect(share).toBeVisible();
  await expect(share.locator(":focus")).toHaveCount(1);
  // Under a dialog the keys of the page are off.
  await press(page, "g", "l");
  expect(path(page)).toBe(`/a/${id}`);
  await press(page, "Escape");
  await expect(share).toBeHidden();
  expect(path(page)).toBe(`/a/${id}`);
  await expect(focused(page)).toHaveCount(1);

  await press(page, "y");
  await expect(app.toast("Link copied")).toBeVisible();
  expect(await copied()).toBe(`${new URL(page.url()).origin}/a/${id}`);
  await press(page, "i");
  await expect(app.toast(/^Copied/)).toBeVisible();
  expect(await copied()).toContain(id);

  await press(page, "w");
  await expect(app.dialog("Who can read this")).toBeVisible();
  await press(page, "Escape");
  await expect(app.dialog()).toHaveCount(0);
  await press(page, "x");
  await expect(app.dialog("Export as a file")).toBeVisible();
  await press(page, "Escape");
  await expect(app.dialog()).toHaveCount(0);

  await press(page, ".");
  const menu = page.getByRole("menu", { name: "More" });
  await expect(menu).toBeVisible();
  await expect(page.locator("[role=menu]:focus, [role=menu] :focus")).toHaveCount(1);
  await press(page, "ArrowDown", "ArrowDown");
  await expect(menu.getByRole("menuitem").and(page.locator(":focus"))).toHaveCount(1);
  // In the menu a letter is the item's own key.
  await press(page, "w");
  await expect(menu).toBeHidden();
  await expect(app.dialog("Who can read this")).toBeVisible();
  await press(page, "Escape");
  await press(page, ".");
  await expect(menu).toBeVisible();
  await press(page, "Escape");
  await expect(menu).toBeHidden();
  expect(path(page)).toBe(`/a/${id}`);
});

test(": runs what the artifact takes, by name", async ({ app, page, context }) => {
  await context.grantPermissions(["clipboard-read", "clipboard-write"]);
  await app.open("a5");
  await press(page, ":");
  await expect(page.getByRole("combobox", { name: "Type a command" })).toBeFocused();
  await page.keyboard.type("copy link");
  await expect(page.getByRole("option").first()).toHaveText(/^Copy link/);
  await press(page, "Enter");
  await expect(app.toast("Link copied")).toBeVisible();
  await expect(app.dialog()).toHaveCount(0);
  await press(page, ":");
  await page.keyboard.type("who can");
  await press(page, "Enter");
  await expect(app.dialog("Who can read this")).toBeVisible();
  await press(page, "Escape");
  await press(page, ":");
  await page.keyboard.type("library");
  await expect(page.getByRole("option").first()).toHaveText(/^Go to the library/);
  await press(page, "Enter");
  await expect.poll(() => path(page)).toBe("/");
});

test("Ctrl+Z with focus in the sidebar undoes and leaves focus on that row", async ({ app, page }) => {
  await app.open("a1");
  const allow = app.button("Only this session");
  await allow.press("Enter");
  await expect(app.toast(/can read it/)).toBeVisible();
  const row = app.sidebar.locator("[data-row]").first();
  await row.focus();
  await page.keyboard.press("Control+z");
  await expect(allow).toBeVisible();
  await expect(row).toBeFocused();
});

test("g n and g p open the next and the previous artifact; H goes to the sidebar and L hides it", async ({ app, page }) => {
  await app.open("a5");
  const here = `/a/${app.id("a5")}`;
  await expect(app.sidebar.locator("[data-row]").first()).toBeVisible();
  await press(page, "g", "n");
  await expect.poll(() => path(page)).not.toBe(here);
  expect(path(page)).toMatch(/^\/a\//);
  await expect(title(page)).toBeFocused();
  await press(page, "g", "p");
  await expect.poll(() => path(page)).toBe(here);
  await expect(title(page)).toHaveText("Refunds by country, Q4");

  await press(page, "Shift+L");
  await expect(app.sidebar).toBeHidden();
  await press(page, "Shift+H");
  await expect(app.sidebar).toBeVisible();
  const inSidebar = app.sidebar.locator("[data-row]:focus");
  await expect(inSidebar).toHaveCount(1);
  await expectRing(page);
  const first = await inSidebar.getAttribute("data-row");
  // In the sidebar j and k move through the rows and leave the page where it is.
  await press(page, "j");
  await expect(inSidebar).not.toHaveAttribute("data-row", first!);
  expect(await scrolled(page)).toBe(0);
  await press(page, "k");
  await expect(inSidebar).toHaveAttribute("data-row", first!);
  await press(page, "j");
  await expect(inSidebar).not.toHaveAttribute("data-row", first!);
  const next = await inSidebar.getAttribute("data-row");
  // o opens the row and takes focus to what was opened; H goes back to its row.
  await press(page, "o");
  await expect.poll(() => path(page)).toBe(`/a/${next}`);
  await expect(title(page)).toBeFocused();
  await press(page, "Shift+H");
  await expect(inSidebar).toHaveAttribute("data-row", next!);
});

test("r goes to what an agent asks, a approves, ctrl Z takes it back and c asks for changes", async ({ app, page }) => {
  await app.arrive("kb-approve", { session: "extra", title: "Keyboard approve", template: "note", review: true });
  await app.open("kb-approve");
  const card = app.card(/wants your OK/);
  await expect(card.getByRole("button", { name: /^Approve/ })).toHaveAttribute("aria-keyshortcuts", "a");
  await press(page, "r");
  await expect(card.locator(":focus")).toHaveCount(1);
  await expectRing(page);
  await press(page, "a");
  await expect(app.toast("Approved. Sent to Claude Code")).toBeVisible();
  // The card that had focus is gone: the title takes it, so the next key still lands.
  await expect(card).toHaveCount(0);
  await expect(title(page)).toBeFocused();
  await press(page, "Control+z");
  await expect(card.getByRole("button", { name: /^Approve/ })).toBeVisible();

  await press(page, "c");
  const dialog = app.dialog("What should change?");
  await expect(dialog).toBeVisible();
  await expect(dialog.locator(":focus")).toHaveCount(1);
  await press(page, "Escape");
  await expect(dialog).toBeHidden();
  await expect(focused(page)).toHaveCount(1);
  await press(page, "a");
  await expect(app.toast("Approved. Sent to Claude Code")).toBeVisible();
});

test("a goes to the answers, 1 to 9 pick one, the arrows change it and enter sends it", async ({ app, page }) => {
  await app.arrive("kb-ask", {
    session: "s2",
    title: "Keyboard ask",
    template: "note",
    ask: { text: "Which colour for the button?", choices: ["Red", "Green", "Blue"] },
  });
  await app.open("kb-ask");
  const radio = (name: string) => page.getByRole("radio", { name: new RegExp(name) });
  await expect(radio("Red")).toBeVisible();
  // Nothing to approve here: a goes to the answers.
  await press(page, "a");
  await expect(radio("Red")).toBeFocused();
  await expectRing(page);
  await press(page, "2");
  await expect(radio("Green")).toBeFocused();
  await expect(radio("Green")).toBeChecked();
  await press(page, "ArrowDown");
  await expect(radio("Blue")).toBeFocused();
  await expect(radio("Blue")).toBeChecked();
  await press(page, "ArrowUp");
  await expect(radio("Green")).toBeChecked();
  await press(page, "3");
  await expect(radio("Blue")).toBeChecked();
  await press(page, "1");
  await expect(radio("Red")).toBeFocused();
  await press(page, "Enter");
  await expect(app.toast(/^Sent to/)).toBeVisible();
  await expect(app.card(/You answered/)).toContainText("Red");
  // Focus is still somewhere, and the keys of the page still work.
  await expect(focused(page)).toHaveCount(1);
  await press(page, "?");
  await expect(app.dialog("Keys")).toBeVisible();
  await press(page, "Escape");
  await expect(app.dialog()).toHaveCount(0);
});

test("n says no and a says yes to an agent that wants to read it", async ({ app, page }) => {
  const id = await app.arrive("kb-read", { session: "extra", title: "Keyboard read request", template: "note" });
  await app.agent("s3").run(["open", id, "--reason", "I need the dates"]);
  await app.open("kb-read");
  const card = app.card(/wants to read/);
  await expect(card.getByRole("button", { name: "Don't allow", exact: true })).toHaveAttribute("aria-keyshortcuts", "n");
  await press(page, "r");
  await expect(card.locator(":focus")).toHaveCount(1);
  await press(page, "n");
  await expect(card).toHaveCount(0);
  await expect(focused(page)).toHaveCount(1);

  // The no stands: the same agent asking again is told no and no card comes back.
  const again = await app.agent("s3").run(["open", id, "--reason", "I still need the dates"]);
  expect(again.code).toBe(3);
  await page.reload();
  await expect(title(page)).toHaveText("Keyboard read request");
  await expect(card).toHaveCount(0);

  await app.agent("s4").run(["open", id, "--reason", "I need the dates too"]);
  await page.reload();
  // The row in the sidebar says that it asks, too: wait for the card's own button.
  await expect(card.getByRole("button", { name: /^Allow on/ })).toBeVisible();
  await expect(card).toContainText("I need the dates too");
  await press(page, "a");
  await expect(app.toast(/can read it/)).toBeVisible();
  await expect(card).toHaveCount(0);
  await expect(focused(page)).toHaveCount(1);
  // ctrl Z takes the permission back and the request waits again; n then leaves nothing behind.
  await press(page, "Control+z");
  await expect(card.getByRole("button", { name: /^Allow on/ })).toBeVisible();
  await press(page, "n");
  await expect(card).toHaveCount(0);
});

test("your own canvas: e edits, r renames and c does nothing", async ({ app, page }) => {
  await app.open("u1");
  await press(page, "c");
  await expectNothingOpened(page);
  await press(page, "r");
  await expect(app.dialog("Rename")).toBeVisible();
  await expect(app.dialog("Rename").getByRole("textbox")).toBeFocused();
  await press(page, "Escape");
  await expect(app.dialog()).toHaveCount(0);
  await press(page, "d");
  await expect(app.dialog(/^Delete “Checkout copy rules”/)).toBeVisible();
  await press(page, "Escape");
  await expect(app.dialog()).toHaveCount(0);
  await press(page, "e");
  await expect.poll(() => path(page)).toMatch(/edit/);
});
