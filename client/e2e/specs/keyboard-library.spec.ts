import type { Page } from "@playwright/test";
import { expect, peopleTest, test } from "../src/fixtures.ts";
import { expectRing, focused, path, press } from "../src/keyboard.ts";
import { allowClipboard, copiedText } from "../src/clipboard.ts";

// The library, its lists and the jumps between screens, by keyboard only: once a page has loaded, nothing here
// touches the mouse.

const ROWS = ".lib-main [data-keylist] [data-row]";

/** Which row of the library has focus, counted from the top; -1 when none has. */
const rowAt = (page: Page) => page.evaluate((sel) => [...document.querySelectorAll(sel)].indexOf(document.activeElement as Element), ROWS);

/** Focus is on the open menu or on one of its items. */
const inMenu = (page: Page) => page.locator("[role=menu]:focus, [role=menu] :focus");

/** Types a title into search and steps down to the row that has it. */
async function find(page: Page, title: string, id: string): Promise<void> {
  await expect(page.locator(ROWS).first()).toBeVisible();
  await press(page, "/");
  await page.keyboard.type(title);
  await expect(page.locator(ROWS).first()).toHaveAttribute("data-row", id);
  await press(page, "ArrowDown");
  await expect(focused(page)).toHaveAttribute("data-row", id);
}

test("j k, g g, G and ctrl D U move through the library", async ({ app, page }) => {
  await app.gotoLibrary();
  await expect(app.row(/Checkout redesign/)).toBeVisible();
  const last = (await page.locator(ROWS).count()) - 1;
  expect(last).toBeGreaterThan(4);
  // j steps into the list from the page.
  await press(page, "j");
  await expect.poll(() => rowAt(page)).toBe(0);
  await expectRing(page);
  await press(page, "j");
  await expect.poll(() => rowAt(page)).toBe(1);
  await press(page, "k");
  await expect.poll(() => rowAt(page)).toBe(0);
  await press(page, "Shift+G");
  await expect.poll(() => rowAt(page)).toBe(last);
  await press(page, "j");
  await expect.poll(() => rowAt(page)).toBe(last);
  await press(page, "g", "g");
  await expect.poll(() => rowAt(page)).toBe(0);
  await press(page, "Control+d");
  await expect.poll(() => rowAt(page)).toBeGreaterThan(1);
  await press(page, "Control+u");
  await expect.poll(() => rowAt(page)).toBe(0);
  // The simple keys do the same.
  await press(page, "ArrowDown", "ArrowDown", "ArrowUp");
  await expect.poll(() => rowAt(page)).toBe(1);
  await press(page, "End");
  await expect.poll(() => rowAt(page)).toBe(last);
  await press(page, "Home");
  await expect.poll(() => rowAt(page)).toBe(0);
  await press(page, "PageDown");
  await expect.poll(() => rowAt(page)).toBeGreaterThan(1);
  await press(page, "PageUp");
  await expect.poll(() => rowAt(page)).toBe(0);
  await expectRing(page);
});

test("o and enter open the row; u, backspace and esc go back to it", async ({ app, page }) => {
  await app.gotoLibrary();
  await expect(app.row(/Checkout redesign/)).toBeVisible();
  await press(page, "j", "j", "j");
  const id = await focused(page).getAttribute("data-row");
  expect(id).toBeTruthy();
  const title = page.getByRole("heading", { level: 1 }).first();
  for (const [open, back] of [
    ["o", "u"],
    ["Enter", "Backspace"],
    ["o", "Escape"],
  ] as const) {
    await press(page, open);
    await expect.poll(() => path(page)).toBe(`/a/${id}`);
    // What was opened takes focus: the next keys are for it.
    await expect(title).toBeFocused();
    await press(page, back);
    await expect.poll(() => path(page)).toBe("/");
    await expect(focused(page)).toHaveAttribute("data-row", id!);
  }
});

test("s and * star the row, and focus stays on it", async ({ app, page }) => {
  const id = await app.arrive("kb-star-row", { session: "extra", title: "Keyboard star in the list", template: "note" });
  await app.gotoLibrary();
  await find(page, "Keyboard star in the list", id);
  await press(page, "s");
  await expect(app.toast(/^Starred/)).toBeVisible();
  await expect(focused(page)).toHaveAttribute("data-row", id);
  await expectRing(page);
  await press(page, "*");
  await expect(app.toast(/^Unstarred/)).toBeVisible();
  await expect(focused(page)).toHaveAttribute("data-row", id);
  // The keys go on from the row: it opens.
  await press(page, "o");
  await expect.poll(() => path(page)).toBe(`/a/${id}`);
});

test("y copies the row's link, . opens its menu and S its Share", async ({ app, page, context }) => {
  await allowClipboard(context);
  const id = app.id("a5");
  await app.gotoLibrary();
  await find(page, "Refunds by country", id);
  await press(page, "y");
  await expect(app.toast("Link copied")).toBeVisible();
  expect(await copiedText(page)).toBe(`${new URL(page.url()).origin}/a/${id}`);
  await press(page, ".");
  await expect(app.menu).toBeVisible();
  await expect(inMenu(page)).toHaveCount(1);
  // In a menu the keys are the menu's: j is no move in the list behind it.
  await press(page, "j");
  await expect(app.menu).toBeVisible();
  await press(page, "Escape");
  await expect(app.menu).toBeHidden();
  await expect(focused(page)).toHaveCount(1);
  await find(page, "Refunds by country", id);
  await press(page, "Shift+S");
  await expect(app.dialog("Refunds by country, Q4").and(app.share)).toBeVisible();
  // The address asks for Share only until it is open.
  await expect.poll(() => path(page)).toBe(`/a/${id}`);
  // It hears its keys once it has the focus.
  await expect(app.share.locator(":focus")).toHaveCount(1);
  await press(page, "Escape");
  await expect(app.dialog()).toHaveCount(0);
});

test("/ finds, ↓ goes to the results, esc clears then leaves, and f opens the filters", async ({ app, page }) => {
  await app.gotoLibrary();
  await expect(app.row(/Checkout redesign/)).toBeVisible();
  await press(page, "/");
  await expect(app.search).toBeFocused();
  // Typing is typing: s, o, u, g and l are letters here, not keys.
  await page.keyboard.type("Move orders queries to sqlc");
  await expect(app.search).toHaveValue("Move orders queries to sqlc");
  expect(new URL(page.url()).pathname).toBe("/");
  await expect(page.locator(ROWS).first()).toHaveAttribute("data-row", app.id("a6"));
  await press(page, "ArrowDown");
  await expect(focused(page)).toHaveAttribute("data-row", app.id("a6"));
  await press(page, "/");
  await expect(app.search).toBeFocused();
  await press(page, "Escape");
  await expect(app.search).toHaveValue("");
  await press(page, "Escape");
  await expect(app.search).not.toBeFocused();
  await expect(app.row(/Checkout redesign/)).toBeVisible();
  await press(page, "f");
  await expect(app.menu.getByRole("menuitemcheckbox", { name: /^Archived/ })).toBeVisible();
  await expect(inMenu(page)).toHaveCount(1);
  await press(page, "Escape");
  await expect(app.menu).toBeHidden();
  // ctrl K is the same search without a single key.
  await press(page, "Control+k");
  await expect(app.search).toBeFocused();
});

test("g then a letter goes to every screen, with focus on what the next key is for", async ({ app, page }) => {
  await app.groupedBy("client");
  await app.open("a8");
  await press(page, "g", "i");
  await expect.poll(() => path(page)).toBe("/");
  await expect(app.resultLine).toContainText("Needs you");
  await expect(focused(page)).toHaveAttribute("data-row", /.+/);
  await press(page, "g", "l");
  await expect(page.getByRole("status").filter({ hasText: "Needs you" })).toHaveCount(0);
  await expect(app.row(/Release notes 0\.1\.7/)).toBeVisible();
  // The row that had focus keeps it when the rest of the list comes back.
  await expect.poll(() => rowAt(page)).toBeGreaterThan(0);
  await press(page, "g", "r");
  await expect(page.getByRole("region", { name: "Recently viewed" })).toBeVisible();
  await expect(focused(page)).toHaveAccessibleName(/Release notes 0\.1\.7/);
  await press(page, "g", "h");
  await expect.poll(() => path(page)).toBe("/shared");
  await expect(app.heading("Shared with you")).toBeFocused();
  await press(page, "g", "s");
  await expect.poll(() => path(page)).toBe("/settings");
  await expect(focused(page)).toHaveAttribute("href", /^\/settings\//);
  await expectRing(page);
  await press(page, "g", "c");
  await expect.poll(() => path(page)).toBe("/settings/clients");
  await expect(page.getByRole("heading", { level: 1, name: "Devices" })).toBeFocused();
  await press(page, "g", "a");
  await expect.poll(() => path(page)).toBe("/admin");
  await expect(focused(page)).toHaveAttribute("href", /^\/admin\//);
  await press(page, "g", "l");
  await expect.poll(() => path(page)).toBe("/");
  await expect.poll(() => rowAt(page)).toBeGreaterThanOrEqual(0);
  // The comma is Settings too.
  await press(page, ",");
  await expect.poll(() => path(page)).toBe("/settings");
});

test("Recently viewed is a list: j k, g g, G move, o opens and u comes back", async ({ app, page }) => {
  await app.open("a1");
  await app.open("a2");
  await app.open("a3");
  await press(page, "g", "r");
  const recent = page.getByRole("region", { name: "Recently viewed" });
  const row = (name: RegExp) => recent.getByRole("link", { name });
  // Newest first.
  await expect(row(/Pick a job queue/)).toBeFocused();
  await press(page, "j");
  await expect(row(/Checkout tests/)).toBeFocused();
  await expectRing(page);
  await press(page, "Shift+G");
  await expect(row(/Checkout redesign/)).toBeFocused();
  await press(page, "k");
  await expect(row(/Checkout tests/)).toBeFocused();
  await press(page, "g", "g");
  await expect(row(/Pick a job queue/)).toBeFocused();
  await press(page, "ArrowDown");
  await press(page, "o");
  await expect.poll(() => path(page)).toBe(`/a/${app.id("a2")}`);
  await expect(page.getByRole("heading", { level: 1 }).first()).toBeFocused();
  await press(page, "u");
  await expect.poll(() => path(page)).toBe("/");
});

peopleTest("Shared with you is a list: g h lands on it and o opens the row", async ({ app, page }) => {
  await app.gotoLibrary();
  await expect(app.search).toBeVisible();
  await press(page, "g", "h");
  await expect.poll(() => path(page)).toBe("/shared");
  const row = page.getByRole("list", { name: "Shared with you" }).getByRole("link", { name: /Onboarding flow v2/ });
  await expect(row).toBeFocused();
  await expectRing(page);
  await press(page, "j", "k", "Shift+G", "g", "g");
  await expect(focused(page)).toHaveCount(1);
  await press(page, "Home");
  await expect(row).toBeFocused();
  // What was shared opens as its own page, outside the app.
  await press(page, "o");
  await expect.poll(() => path(page)).not.toBe("/shared");
  await expect(page.getByRole("heading", { level: 1, name: "Onboarding flow v2" }).first()).toBeVisible();
});

test(": opens the command bar and ? the list of every key", async ({ app, page }) => {
  await app.gotoLibrary();
  await expect(app.row(/Checkout redesign/)).toBeVisible();
  await press(page, "j");
  await press(page, ":");
  const bar = app.dialog("Commands");
  await expect(bar.getByRole("combobox", { name: "Type a command" })).toBeFocused();
  await expect(bar.getByRole("option").first()).toHaveText(/^Show the keys/);
  // Under a dialog no key reaches the page.
  await page.keyboard.type("g s");
  expect(path(page)).toBe("/");
  await press(page, "Escape");
  await expect(bar).toBeHidden();
  // Focus is back on the row it was on.
  await expect.poll(() => rowAt(page)).toBe(0);
  await press(page, ":");
  await page.keyboard.type("sett");
  await expect(bar.getByRole("option", { name: /^Go to Settings/ })).toHaveAttribute("aria-selected", "true");
  await press(page, "Enter");
  await expect.poll(() => path(page)).toBe("/settings");
  await expect(bar).toBeHidden();
  await press(page, "?");
  const keys = app.dialog("Keys");
  await expect(keys.getByRole("heading", { level: 3 })).toHaveText([
    "Anywhere",
    "Go to",
    "Library and lists",
    "Artifact",
    "When an agent asks",
    "Settings, Devices and Admin",
    "Menus and dialogs",
  ]);
  await expect(keys).toContainText("Next or previous section");
  await press(page, "g", "l");
  expect(path(page)).toBe("/settings");
  await press(page, "Escape");
  await expect(keys).toBeHidden();
});
